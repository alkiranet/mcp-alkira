package handlers

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	ak "github.com/alkiranet/client-go/tenant"
	"github.com/mark3labs/mcp-go/mcp"
)

// Route summary structures for enhanced analysis
type RouteSummaryByConnectorType struct {
	ConnectorType    string                 `json:"connectorType"`
	Count            int                    `json:"count"`
	UniqueConnectors int                    `json:"uniqueConnectors"`
	Segments         []string               `json:"segments"`
	CXPs             []string               `json:"cxps"`
	PrefixRanges     map[string]int         `json:"prefixRanges,omitempty"`
	Details          []RouteConnectorDetail `json:"details,omitempty"`
}

type RouteConnectorDetail struct {
	ConnectorName string   `json:"connectorName"`
	ConnectorID   int      `json:"connectorId"`
	SegmentName   string   `json:"segmentName"`
	CXP           string   `json:"cxp"`
	Prefixes      []string `json:"prefixes"`
	RouteCount    int      `json:"routeCount"`
}

type RouteSummaryResponse struct {
	TotalRoutes      int                           `json:"totalRoutes"`
	GroupBy          string                        `json:"groupBy"`
	GeneratedAt      time.Time                     `json:"generatedAt"`
	SummaryByType    []RouteSummaryByConnectorType `json:"summaryByType,omitempty"`
	SummaryBySegment map[string]int                `json:"summaryBySegment,omitempty"`
	SummaryByCXP     map[string]int                `json:"summaryByCXP,omitempty"`
	PrefixAnalysis   *PrefixAnalysis               `json:"prefixAnalysis,omitempty"`
	Pagination       *ak.PaginationData            `json:"pagination,omitempty"`
	partialRead
}

var (
	routeListTypes = []string{"received", "advertised", "overlap"}
	prefixTypes    = []string{"LOCAL", "SHARED"}
	routeTypes     = []string{"ORIGINAL", "TRANSLATED", "NAT_PRE_TRANSLATED", "OVERLAP"}
	overlapTypes   = []string{"ALL_OVERLAP", "OVERLAP", "STATIC_OVERLAP", "OVERLAP_INVALIDATED",
		"REMOTE_CXP_OVERLAP_INVALIDATED", "SEGSHARE_OVERLAP", "SEGIPBLOCK_OVERLAP", "TRANSLATED_OVERLAP",
		"NAT_PRE_TRANSLATED_OVERLAP", "IFA_SNAT_OVERLAP", "GLOBALCIDR_OVERLAP"}
)

// enumArg returns the argument spelled as in options, or def when it is absent or blank.
// route-collector-server ignores or matches nothing for a value it does not know, so
// any other value is refused.
func enumArg(request mcp.CallToolRequest, name, def string, options ...string) (string, error) {
	v := strings.TrimSpace(request.GetString(name, ""))
	if v == "" {
		return def, nil
	}
	for _, option := range options {
		if strings.EqualFold(v, option) {
			return option, nil
		}
	}
	return "", fmt.Errorf("%s must be one of %s, got %q", name, strings.Join(options, ", "), v)
}

// checkAdvertised mirrors route-collector-server, which lists advertised routes of one
// segment on one CXP only.
func checkAdvertised(routeType, segmentName, cxp string) error {
	if routeType == "advertised" && (segmentName == "" || cxp == "") {
		return fmt.Errorf("advertised routes need both segmentName and cxp")
	}
	return nil
}

// overlapAsReceived turns type "overlap", which the route list answers empty, into the
// received routes that overlap.
func overlapAsReceived(query *ak.RouteQueryParams) {
	if query.Type == "overlap" {
		query.Type = "received"
		applyRouteListState(query, "OVERLAP")
	}
}

// maxRoutesRead is the most routes one tool call reads from the route list.
const maxRoutesRead = 10000

// partialRead marks an answer built from only some of the matching routes.
type partialRead struct {
	Partial    bool   `json:"partial,omitempty"`
	RoutesRead int    `json:"routesRead,omitempty"`
	Note       string `json:"note,omitempty"`
}

// Why readRoutes ends before the reported total.
const (
	stoppedShort    = "The route service returned no further routes; send the call again."
	stoppedRefused  = "The route service refused the next page. It cannot page past the number of routes before filtering, and under suppressed or search it lists a route once per matching connector."
	stoppedRepeated = "The route service returned the same page twice, so no further page can be read. It does that for a route with 200 or more matching connectors under suppressed or search, or when it ignores the offset."
)

// newPartialRead marks a read of read routes out of total. stopped is the reason from
// readRoutes. narrow tells the caller how to read the rest with the tool's own inputs
// when the read stops at maxRoutesRead.
func newPartialRead(read, total int, stopped, narrow string) partialRead {
	if read >= total {
		return partialRead{}
	}
	reason := stopped
	switch {
	case read >= maxRoutesRead:
		reason = fmt.Sprintf("One call reads at most %d routes. %s", maxRoutesRead, narrow)
	case reason == "":
		reason = stoppedShort
	}
	return partialRead{
		Partial:    true,
		RoutesRead: read,
		Note:       fmt.Sprintf("Partial answer: %d of %d routes read. %s", read, total, reason),
	}
}

const (
	narrowAllRoutes    = "Narrow the query with segmentName, connectorType or cxp to read the rest."
	narrowRoutePage    = "Narrow the query with segmentName, entityType or cxp to read the rest."
	narrowRouteSummary = "Narrow the query with segmentName or cxp to read the rest, or use route_get_all with connectorType."
)

// withNote adds note to the answer.
func (p partialRead) withNote(note string) partialRead {
	p.Note = strings.TrimSpace(p.Note + " " + note)
	return p
}

// unmatchedTypeNote tells the caller that no route matched a connector type, and how type
// names are spelled. Other filters can be the cause, so the note does not fault the name.
// It is empty without types.
func unmatchedTypeNote(types ...string) string {
	if len(types) == 0 || types[0] == "" {
		return ""
	}
	return fmt.Sprintf("No route matched connector type %s with the other filters given. Connector types are spelled like AWS_VPC, AZURE_VNET, IP_SEC, SAAS or REMOTE_ACCESS.",
		strings.Join(types, ", "))
}

// lpmPrefixArg returns lpmPrefix. route-collector-server parses it as an IP address and
// matches no route for anything else.
func lpmPrefixArg(request mcp.CallToolRequest) (string, error) {
	v := strings.TrimSpace(request.GetString("lpmPrefix", ""))
	if v != "" && net.ParseIP(v) == nil {
		return "", fmt.Errorf("lpmPrefix must be an IP address such as 10.1.2.3, got %q", v)
	}
	return v, nil
}

// maxConnectorTypes bounds connectorTypes, as each type is a read of its own. It is
// above the number of connector types that exist.
const maxConnectorTypes = 50

// connectorTypeArg returns a single connector type argument in the upper case that
// route-collector-server matches exactly. The service takes no list there.
func connectorTypeArg(request mcp.CallToolRequest, name string) (string, error) {
	v := strings.ToUpper(strings.TrimSpace(request.GetString(name, "")))
	if strings.Contains(v, ",") {
		return "", fmt.Errorf("%s takes one connector type, got %q; use route_get with connectorTypes for a list", name, v)
	}
	return v, nil
}

type PrefixAnalysis struct {
	TotalPrefixes    int            `json:"totalPrefixes"`
	DefaultRoutes    int            `json:"defaultRoutes"`
	HostRoutes       int            `json:"hostRoutes"`
	PrivateRanges    map[string]int `json:"privateRanges"`
	PublicRanges     int            `json:"publicRanges"`
	TranslatedRoutes int            `json:"translatedRoutes"`
	SharedRoutes     int            `json:"sharedRoutes"`
}

// Enhanced query parameters
type EnhancedRouteQueryParams struct {
	ak.RouteQueryParams
	ConnectorTypes          string `json:"connectorTypes,omitempty"`
	IncludeSharedRoutes     bool   `json:"includeSharedRoutes"`
	IncludeTranslatedRoutes bool   `json:"includeTranslatedRoutes"`
	RouteStatus             string `json:"routeStatus,omitempty"`
}

// Pagination helper for large result sets
type PaginationHelper struct {
	TotalRoutes     int                   `json:"totalRoutes"`
	BatchSize       int                   `json:"batchSize"`
	TotalBatches    int                   `json:"totalBatches"`
	ProcessedRoutes int                   `json:"processedRoutes"`
	Routes          []ak.RouteUIResult    `json:"routes,omitempty"`
	Summary         *RouteSummaryResponse `json:"summary,omitempty"`
}

// filteredPageSize is the page size of a read that is filtered here. A raw route is up to
// a few KB and mcp-alkira-hosted caps a response body at 1 MiB.
const filteredPageSize = 100

// getRoutePage returns one page of the routes that match query and the filters the
// route list cannot apply: a list of connector types and a prefix range. With such a
// filter it reads every page first, so that the page and Pagination.Hits cover the
// matches of the whole list.
func getRoutePage(ctx context.Context, client *ak.AlkiraClient, query ak.RouteQueryParams, connectorTypes []string, prefixRange netip.Prefix) (*ak.RoutesUIResponse, partialRead, error) {
	var routes *ak.RoutesUIResponse
	var partial partialRead
	var short, unmatched []string
	var err error

	local := len(connectorTypes) > 0 || prefixRange.IsValid()
	switch {
	case len(connectorTypes) > 0:
		routes, partial, short, unmatched, err = readByConnectorType(ctx, client, query, connectorTypes)
	case local:
		var stopped string
		if routes, stopped, err = readRoutes(ctx, client, query, filteredPageSize, maxRoutesRead); err == nil {
			partial = newPartialRead(len(routes.Data), routes.Pagination.Hits, stopped, narrowRoutePage)
		}
	default:
		routes, err = getRouteList(client, query)
	}
	if err != nil {
		return nil, partialRead{}, err
	}
	if len(connectorTypes) == 0 && routes.Pagination.Hits == 0 {
		unmatched = []string{query.EntityType}
	}

	if local {
		if partial.Partial {
			if len(short) > 0 {
				partial = partial.withNote("Connector types not read in full: " + strings.Join(short, ", ") + ".")
			}
			partial = partial.withNote("hits counts the matches among the routes read.")
		}
		matches := filterByPrefixRange(routes.Data, prefixRange)
		start := min(query.Offset, len(matches))
		routes.Data = matches[start:min(start+query.Limit, len(matches))]
		routes.Pagination = ak.PaginationData{Offset: query.Offset, Limit: query.Limit, Hits: len(matches)}
	}
	if hits := routes.Pagination.Hits; query.Offset > 0 && query.Offset >= hits {
		routes.Pagination.Offset = query.Offset
		partial = partial.withNote(fmt.Sprintf("offset %d is past the end of the %d matching routes.", query.Offset, hits))
	}
	if routes.Data == nil {
		routes.Data = []ak.RouteUIResult{}
	}
	return routes, partial.withNote(unmatchedTypeNote(unmatched...)), nil
}

// getRouteList reads one page of the route list. route-collector-server refuses an offset
// past its unfiltered list and answers an empty page to one past the matches only, so a
// refused offset past the matches is answered as an empty page too.
func getRouteList(client *ak.AlkiraClient, query ak.RouteQueryParams) (*ak.RoutesUIResponse, error) {
	routes, err := client.GetRoutes(query)
	if err == nil || query.Offset == 0 || !isBadRequest(err) {
		return routes, err
	}
	probe := query
	probe.Offset, probe.Limit = 0, 1
	first, probeErr := client.GetRoutes(probe)
	if probeErr != nil || query.Offset < first.Pagination.Hits {
		return nil, err
	}
	first.Data = nil
	first.Pagination.Offset, first.Pagination.Limit = query.Offset, query.Limit
	return first, nil
}

// badRequestText matches the error of GetRoutes for a 400. GetRoutes keeps only the text
// of the HTTP error, so there is no status to inspect.
var badRequestText = regexp.MustCompile(`^failed to get routes: client-get\([^)]*\): 400 `)

// isBadRequest reports whether the route service answered 400.
func isBadRequest(err error) bool {
	return badRequestText.MatchString(err.Error())
}

// readByConnectorType reads the union of the single-type answers, each route once with its
// listed connectors. route-collector-server filters one type, and its later filters apply
// to the connectors left by it, so a list is read one type at a time. The types share
// maxRoutesRead. short names the types not read in full, unmatched those with no route.
func readByConnectorType(ctx context.Context, client *ak.AlkiraClient, query ak.RouteQueryParams, types []string) (
	union *ak.RoutesUIResponse, partial partialRead, short, unmatched []string, err error) {
	union = &ak.RoutesUIResponse{Data: []ak.RouteUIResult{}}
	index := map[string]int{}
	seen := map[string]bool{}
	read, total := 0, 0
	stopped := ""

	for _, connectorType := range types {
		query.EntityType = connectorType
		rows, reason, err := readRoutes(ctx, client, query, filteredPageSize, maxRoutesRead-read)
		if err != nil {
			return nil, partialRead{}, nil, nil, err
		}
		if reason != "" {
			stopped = reason
		}
		read += len(rows.Data)
		total += rows.Pagination.Hits
		if len(rows.Data) < rows.Pagination.Hits {
			short = append(short, connectorType)
		}
		if rows.Pagination.Hits == 0 {
			unmatched = append(unmatched, connectorType)
		}
		union.LatestRouteTimestamp = max(union.LatestRouteTimestamp, rows.LatestRouteTimestamp)

		for _, row := range rows.Data {
			connectors := row.Connectors
			row.Connectors = nil
			key, err := json.Marshal(row)
			if err != nil {
				return nil, partialRead{}, nil, nil, err
			}
			i, ok := index[string(key)]
			if !ok {
				i = len(union.Data)
				index[string(key)] = i
				union.Data = append(union.Data, row)
			}
			for _, connector := range connectors {
				id, err := json.Marshal(connector)
				if err != nil {
					return nil, partialRead{}, nil, nil, err
				}
				if k := string(key) + string(id); !seen[k] {
					seen[k] = true
					union.Data[i].Connectors = append(union.Data[i].Connectors, connector)
				}
			}
		}
	}

	union.Pagination.Hits = len(union.Data)
	return union, newPartialRead(read, total, stopped, narrowRoutePage), short, unmatched, nil
}

// formatRoutePage renders a page in outputFormat. Every format carries the page totals:
// table and csv as a second content item, so that the first holds the table alone.
func formatRoutePage(routes *ak.RoutesUIResponse, partial partialRead, outputFormat string) (*mcp.CallToolResult, error) {
	read, hits := len(routes.Data), routes.Pagination.Hits
	var body any
	switch outputFormat {
	case "summary":
		summary := generateRouteSummary(routes.Data, "connectorType", false, false)
		summary.TotalRoutes = hits
		summary.Pagination = &routes.Pagination
		summary.partialRead = partial
		if read < hits {
			found, routesRead := "", read
			if partial.Partial {
				found, routesRead = " found in the routes read", partial.RoutesRead
			}
			note := fmt.Sprintf("The breakdown covers this page only, %d of %d matching routes%s.", read, hits, found)
			summary.partialRead = partialRead{Partial: true, RoutesRead: routesRead, Note: note}.withNote(partial.Note)
		}
		body = summary
	case "table":
		body = formatAsTable(routes.Data)
	case "csv":
		body = formatAsCSV(routes.Data)
	default:
		body = struct {
			*ak.RoutesUIResponse
			partialRead
		}{routes, partial}
	}

	text, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	result := mcp.NewToolResultText(string(text))
	if outputFormat == "table" || outputFormat == "csv" {
		totals := fmt.Sprintf("This page holds %d of %d matching routes (offset %d, limit %d).",
			read, hits, routes.Pagination.Offset, routes.Pagination.Limit)
		result.Content = append(result.Content, mcp.NewTextContent(strings.TrimSpace(totals+" "+partial.Note)))
	}
	return result, nil
}

func RouteGet(client *ak.AlkiraClient) func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		routeType, err := enumArg(request, "type", "received", routeListTypes...)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		outputFormat, err := enumArg(request, "outputFormat", "json", "json", "table", "csv", "summary")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		prefixType, err := enumArg(request, "prefixType", "", prefixTypes...)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		prefixKind, err := enumArg(request, "routeType", "", routeTypes...)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		overlapType, err := enumArg(request, "overlapType", "", overlapTypes...)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		prefixRange, err := parsePrefixRange(request.GetString("prefixRange", ""))
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		segmentName, cxp := request.GetString("segmentName", ""), request.GetString("cxp", "")
		if err := checkAdvertised(routeType, segmentName, cxp); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		entityType, err := connectorTypeArg(request, "entityType")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		connectorID, segmentID := request.GetString("connectorId", ""), request.GetString("segmentId", "")
		lpmPrefix, err := lpmPrefixArg(request)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		// route-collector-server builds no advertised routes when the query has a segmentId.
		if segmentID != "" && routeType == "advertised" {
			return mcp.NewToolResultError("advertised routes take segmentName, not segmentId"), nil
		}
		// route-collector-server validates segmentId and applies it to the connector filter only.
		if segmentID != "" && connectorID == "" {
			return mcp.NewToolResultError("segmentId filters only together with connectorId; use segmentName to filter by segment"), nil
		}
		// The connector LPM match of route-collector-server takes one segment and matches nothing without it.
		if connectorID != "" && lpmPrefix != "" && segmentName == "" && segmentID == "" {
			return mcp.NewToolResultError("lpmPrefix with connectorId needs segmentName"), nil
		}

		offset, err := pagingNumber(request, "offset")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		// Auto-optimize limit for better performance
		limit, err := pagingNumber(request, "limit")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		if limit == 0 || limit > 1000 {
			limit = 100 // Optimal default
		}

		// Build enhanced query parameters from request
		params := EnhancedRouteQueryParams{
			RouteQueryParams: ak.RouteQueryParams{
				Type:                 routeType,
				SegmentName:          segmentName,
				SegmentNames:         request.GetString("segmentNames", ""),
				CXP:                  cxp,
				ConnectorID:          connectorID,
				Offset:               offset,
				Limit:                limit,
				Search:               request.GetString("search", ""),
				PrefixType:           prefixType,
				RouteType:            prefixKind,
				SegmentID:            segmentID,
				OverlapType:          overlapType,
				SourceCXP:            request.GetString("sourceCXP", ""),
				EntityInstance:       request.GetString("entityInstance", ""),
				EntityType:           entityType,
				Group:                request.GetString("group", ""),
				SegmentResourceShare: request.GetString("segmentResourceShare", ""),
				RouteRecvType:        request.GetString("routeRecvType", ""),
				Prefix:               request.GetString("prefix", ""),
				LPMPrefix:            lpmPrefix,
			},
			// Enhanced parameters
			ConnectorTypes:          request.GetString("connectorTypes", ""),
			IncludeSharedRoutes:     request.GetBool("includeSharedRoutes", true),
			IncludeTranslatedRoutes: request.GetBool("includeTranslatedRoutes", true),
			RouteStatus:             request.GetString("routeStatus", ""),
		}

		// Push as many filters as possible to the API level
		query, err := optimizeRouteQueryParams(params)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		// With one connector type in the query, the API does all the type filtering.
		connectorTypes := splitConnectorTypes(params.ConnectorTypes)
		if len(connectorTypes) > maxConnectorTypes {
			return mcp.NewToolResultError(fmt.Sprintf("connectorTypes takes at most %d types, got %d", maxConnectorTypes, len(connectorTypes))), nil
		}
		if query.EntityType != "" && len(connectorTypes) > 0 {
			if !slices.Contains(connectorTypes, query.EntityType) {
				return mcp.NewToolResultError(fmt.Sprintf("entityType %s is not in connectorTypes %s; send one of the two",
					query.EntityType, strings.Join(connectorTypes, ","))), nil
			}
			connectorTypes = nil
		}

		routes, partial, err := getRoutePage(ctx, client, query, connectorTypes, prefixRange)
		if err != nil {
			// Provide helpful error messages for common issues
			if strings.Contains(err.Error(), "404") {
				return mcp.NewToolResultError("Tenant network not found. Verify tenantNetworkId is correct"), nil
			}
			return mcp.NewToolResultError("Route query failed: " + err.Error()), nil
		}

		result, err := formatRoutePage(routes, partial, outputFormat)
		if err != nil {
			return mcp.NewToolResultError("Failed to marshal routes response: " + err.Error()), nil
		}
		return result, nil
	}
}

func RouteGetCount(client *ak.AlkiraClient) func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if routeType := request.GetString("type", "received"); routeType != "received" {
			return mcp.NewToolResultError("route_get_count counts received routes only; for advertised routes use route_get_all with type 'advertised', segmentName and cxp"), nil
		}
		recvType, ok := routeCountRecvType(request.GetString("routeRecvType", ""))
		if !ok {
			return mcp.NewToolResultError("routeRecvType must be 'received', 'ALL_OVERLAP' or 'HIGH_CHURN'"), nil
		}

		overlapType, err := enumArg(request, "overlapType", "", overlapTypes...)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		prefixType, err := enumArg(request, "prefixType", "", prefixTypes...)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		entityType, err := connectorTypeArg(request, "entityType")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		lpmPrefix, err := lpmPrefixArg(request)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		params := ak.RouteCountQueryParams{
			Type:                 "received",
			SegmentName:          request.GetString("segmentName", ""),
			SegmentNames:         request.GetString("segmentNames", ""),
			CXP:                  request.GetString("cxp", ""),
			ConnectorID:          request.GetString("connectorId", ""),
			SegmentID:            request.GetString("segmentId", ""),
			RouteRecvType:        recvType,
			OverlapType:          overlapType,
			SourceCXP:            request.GetString("sourceCXP", ""),
			EntityInstance:       request.GetString("entityInstance", ""),
			EntityType:           entityType,
			Group:                request.GetString("group", ""),
			SegmentResourceShare: request.GetString("segmentResourceShare", ""),
			Search:               request.GetString("search", ""),
			Prefix:               request.GetString("prefix", ""),
			LPMPrefix:            lpmPrefix,
			PrefixType:           prefixType,
		}
		if params.ConnectorID != "" && params.LPMPrefix != "" && params.SegmentName == "" && params.SegmentNames == "" {
			return mcp.NewToolResultError("lpmPrefix with connectorId needs segmentName"), nil
		}
		// Off the cached path route-collector-server applies routeRecvType only for
		// HIGH_CHURN, so an ALL_OVERLAP count there needs the overlapType filter instead.
		if recvType == "ALL_OVERLAP" && params.OverlapType == "" && routeCountUncached(params) {
			params.OverlapType = "ALL_OVERLAP"
		}

		routeCount, err := client.GetRouteCount(params)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		// The response carries only the count.
		if routeCount.TenantNetworkID == 0 {
			routeCount.TenantNetworkID, _ = strconv.Atoi(client.TenantNetworkId)
		}

		note := ""
		if routeCount.Count == 0 {
			note = unmatchedTypeNote(entityType)
		}
		// Return response as JSON
		routeCountJSON, err := json.Marshal(struct {
			*ak.RouteCountUIResult
			Note string `json:"note,omitempty"`
		}{routeCount, note})
		if err != nil {
			return mcp.NewToolResultError("Failed to marshal route count response: " + err.Error()), nil
		}
		return mcp.NewToolResultText(string(routeCountJSON)), nil
	}
}

// routeCountRecvType maps a requested routeRecvType to a value route-collector-server
// counts: "received" (all), "ALL_OVERLAP" or "HIGH_CHURN". It answers any other value with
// a zero count and no error, so those are refused here. "OVERLAP" is accepted for
// ALL_OVERLAP, the name the tool documented before.
func routeCountRecvType(v string) (string, bool) {
	switch strings.ToUpper(strings.TrimSpace(v)) {
	case "", "RECEIVED":
		return "received", true
	case "ALL_OVERLAP", "OVERLAP":
		return "ALL_OVERLAP", true
	case "HIGH_CHURN":
		return "HIGH_CHURN", true
	}
	return "", false
}

// routeCountUncached reports whether route-collector-server counts this query by
// filtering its route list instead of reading its precomputed counts (its uncachedQueryType).
func routeCountUncached(p ak.RouteCountQueryParams) bool {
	return p.Search != "" || p.Prefix != "" || p.LPMPrefix != "" || p.PrefixType != "" ||
		p.OverlapType != "" || p.SourceCXP != "" || p.EntityInstance != "" || p.EntityType != "" ||
		p.Group != "" || p.SegmentResourceShare != ""
}

// optimizeRouteQueryParams pushes as many filters as possible to the API level
func optimizeRouteQueryParams(params EnhancedRouteQueryParams) (ak.RouteQueryParams, error) {
	optimized := params.RouteQueryParams

	optimized.RouteRecvType = ""
	if !applyRouteListState(&optimized, params.RouteRecvType) {
		return ak.RouteQueryParams{}, fmt.Errorf("routeRecvType must be 'HIGH_CHURN' or 'OVERLAP', got %q; filter by a single overlap type with overlapType", params.RouteRecvType)
	}

	// The API filters one connector type; a list is filtered after the read.
	if types := splitConnectorTypes(params.ConnectorTypes); len(types) == 1 && optimized.EntityType == "" {
		optimized.EntityType = types[0]
	}

	// Push shared route filtering to API using PrefixType
	if !params.IncludeSharedRoutes {
		optimized.PrefixType = "LOCAL"
	}

	// Push translated route filtering to API using RouteType
	if !params.IncludeTranslatedRoutes {
		optimized.RouteType = "ORIGINAL"
	}

	switch strings.ToLower(strings.TrimSpace(params.RouteStatus)) {
	case "":
	case "suppressed":
		applyRouteListState(&optimized, "HIGH_CHURN")
	case "overlap":
		applyRouteListState(&optimized, "OVERLAP")
	default:
		return ak.RouteQueryParams{}, fmt.Errorf("routeStatus must be 'suppressed' or 'overlap', got %q", params.RouteStatus)
	}

	// Advertised rows carry ORIGINAL or a translated type, so no overlap filter matches one.
	if optimized.Type == "advertised" && (optimized.OverlapType != "" || optimized.RouteType == "OVERLAP") {
		return ak.RouteQueryParams{}, fmt.Errorf("overlap filters apply to received routes only")
	}
	overlapAsReceived(&optimized)

	// The route list keeps only routes whose type is ORIGINAL for routeType=ORIGINAL, and an
	// overlapping route's type is its overlap type, so the two filters always match nothing.
	if optimized.OverlapType != "" && strings.EqualFold(optimized.RouteType, "ORIGINAL") {
		return ak.RouteQueryParams{}, fmt.Errorf("an overlap filter cannot combine with routeType=ORIGINAL or includeTranslatedRoutes=false: overlapping routes are never original routes")
	}

	return optimized, nil
}

// applyRouteListState adds the route list filter for a route state and reports whether
// the route list can filter by it. route-collector-server's route list filters
// suppressed routes on routeRecvType=HIGH_CHURN and overlapping routes on overlapType
// (ALL_OVERLAP or one overlap type); it ignores every other routeRecvType and returns
// all routes, so other states are refused. A specific overlapType already set is a
// subset of ALL_OVERLAP and is kept.
func applyRouteListState(q *ak.RouteQueryParams, state string) bool {
	switch strings.ToUpper(strings.TrimSpace(state)) {
	case "":
	case "HIGH_CHURN":
		q.RouteRecvType = "HIGH_CHURN"
	case "OVERLAP", "ALL_OVERLAP":
		if q.OverlapType == "" {
			q.OverlapType = "ALL_OVERLAP"
		}
	default:
		return false
	}
	return true
}

// splitConnectorTypes returns the names in a comma-separated connector type list, in the
// upper case that route-collector-server reports and matches exactly.
func splitConnectorTypes(list string) []string {
	var types []string
	for _, t := range strings.Split(list, ",") {
		if t = strings.ToUpper(strings.TrimSpace(t)); t != "" && !slices.Contains(types, t) {
			types = append(types, t)
		}
	}
	return types
}

// parsePrefixRange parses the prefixRange argument; blank is the zero Prefix.
func parsePrefixRange(value string) (netip.Prefix, error) {
	if value = strings.TrimSpace(value); value == "" {
		return netip.Prefix{}, nil
	}
	within, err := netip.ParsePrefix(value)
	if err != nil {
		return netip.Prefix{}, fmt.Errorf("prefixRange must be a CIDR such as 10.0.0.0/8 or 2001:db8::/32, got %q", value)
	}
	return within, nil
}

func filterByPrefixRange(routes []ak.RouteUIResult, within netip.Prefix) []ak.RouteUIResult {
	if !within.IsValid() {
		return routes
	}
	var filtered []ak.RouteUIResult
	for _, route := range routes {
		if prefixInRange(route.Prefix, within) {
			filtered = append(filtered, route)
		}
	}
	return filtered
}

// prefixInRange reports whether every address of prefix is in within. A default route
// is therefore in the /0 range of its address family only.
func prefixInRange(prefix string, within netip.Prefix) bool {
	p, err := netip.ParsePrefix(prefix)
	if err != nil {
		addr, err := netip.ParseAddr(prefix)
		if err != nil {
			return false
		}
		p = netip.PrefixFrom(addr, addr.BitLen())
	}
	return p.Bits() >= within.Bits() && within.Contains(p.Addr())
}

// Output formatting methods
func formatAsTable(routes []ak.RouteUIResult) string {
	if len(routes) == 0 {
		return "No routes found."
	}

	var result strings.Builder
	result.WriteString("| Prefix | Segment | Connector Name | Connector Type | CXP | Route Type |\n")
	result.WriteString("|--------|---------|----------------|----------------|-----|------------|\n")

	for _, route := range routes {
		for _, connector := range route.Connectors {
			result.WriteString(fmt.Sprintf("| %s | %s | %s | %s | %s | %s |\n",
				route.Prefix,
				route.SegmentName,
				connector.Connector.ConnectorName,
				connector.Connector.ConnectorType,
				connector.Connector.ConnectorCXPName,
				route.RouteType))
		}
	}

	return result.String()
}

func formatAsCSV(routes []ak.RouteUIResult) string {
	var result strings.Builder
	w := csv.NewWriter(&result)

	// Write header
	w.Write([]string{"Prefix", "Segment", "ConnectorName", "ConnectorType", "ConnectorID", "CXP", "RouteType", "PrefixType", "ResourceShare"})

	// Write data
	for _, route := range routes {
		for _, connector := range route.Connectors {
			w.Write([]string{
				route.Prefix,
				route.SegmentName,
				connector.Connector.ConnectorName,
				connector.Connector.ConnectorType,
				strconv.Itoa(connector.Connector.ConnectorID),
				connector.Connector.ConnectorCXPName,
				route.RouteType,
				connector.PrefixType,
				connector.ResourceShareName,
			})
		}
	}

	w.Flush()
	return result.String()
}

// Route summary generation
func generateRouteSummary(routes []ak.RouteUIResult, groupBy string, includeDetails bool, includePrefixAnalysis bool) *RouteSummaryResponse {
	summary := &RouteSummaryResponse{
		TotalRoutes: len(routes),
		GroupBy:     groupBy,
		GeneratedAt: time.Now(),
	}

	switch groupBy {
	case "connectorType":
		summary.SummaryByType = summarizeByConnectorType(routes, includeDetails)
	case "segment":
		summary.SummaryBySegment = summarizeBySegment(routes)
	case "cxp":
		summary.SummaryByCXP = summarizeByCXP(routes)
	}

	if includePrefixAnalysis {
		summary.PrefixAnalysis = analyzePrefixes(routes)
	}

	return summary
}

func summarizeByConnectorType(routes []ak.RouteUIResult, includeDetails bool) []RouteSummaryByConnectorType {
	typeMap := make(map[string]*RouteSummaryByConnectorType)
	connectorMap := make(map[string]map[string]bool) // connectorType -> connectorName -> exists

	for _, route := range routes {
		for _, connector := range route.Connectors {
			connType := connector.Connector.ConnectorType

			if typeMap[connType] == nil {
				typeMap[connType] = &RouteSummaryByConnectorType{
					ConnectorType: connType,
					Segments:      make([]string, 0),
					CXPs:          make([]string, 0),
				}
				connectorMap[connType] = make(map[string]bool)
			}

			typeMap[connType].Count++

			// Track unique connectors
			connectorMap[connType][connector.Connector.ConnectorName] = true

			// Track segments
			if !contains(typeMap[connType].Segments, route.SegmentName) {
				typeMap[connType].Segments = append(typeMap[connType].Segments, route.SegmentName)
			}

			// Track CXPs
			if !contains(typeMap[connType].CXPs, connector.Connector.ConnectorCXPName) {
				typeMap[connType].CXPs = append(typeMap[connType].CXPs, connector.Connector.ConnectorCXPName)
			}

			if includeDetails {
				if typeMap[connType].Details == nil {
					typeMap[connType].Details = make([]RouteConnectorDetail, 0)
				}
				// Add connector detail (simplified for now)
				detail := RouteConnectorDetail{
					ConnectorName: connector.Connector.ConnectorName,
					ConnectorID:   connector.Connector.ConnectorID,
					SegmentName:   route.SegmentName,
					CXP:           connector.Connector.ConnectorCXPName,
					Prefixes:      []string{route.Prefix},
					RouteCount:    1,
				}
				typeMap[connType].Details = append(typeMap[connType].Details, detail)
			}
		}
	}

	// Set unique connector counts
	for connType, summary := range typeMap {
		summary.UniqueConnectors = len(connectorMap[connType])
	}

	// Convert map to slice and sort
	var result []RouteSummaryByConnectorType
	for _, summary := range typeMap {
		result = append(result, *summary)
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].Count > result[j].Count
	})

	return result
}

func summarizeBySegment(routes []ak.RouteUIResult) map[string]int {
	segmentCount := make(map[string]int)
	for _, route := range routes {
		segmentCount[route.SegmentName]++
	}
	return segmentCount
}

func summarizeByCXP(routes []ak.RouteUIResult) map[string]int {
	cxpCount := make(map[string]int)
	for _, route := range routes {
		for _, connector := range route.Connectors {
			cxpCount[connector.Connector.ConnectorCXPName]++
		}
	}
	return cxpCount
}

func analyzePrefixes(routes []ak.RouteUIResult) *PrefixAnalysis {
	analysis := &PrefixAnalysis{
		PrivateRanges: make(map[string]int),
	}

	for _, route := range routes {
		analysis.TotalPrefixes++

		if route.Prefix == "0.0.0.0/0" {
			analysis.DefaultRoutes++
			continue
		}

		if strings.HasSuffix(route.Prefix, "/32") {
			analysis.HostRoutes++
		}

		if route.RouteType == "TRANSLATED" {
			analysis.TranslatedRoutes++
		}

		for _, connector := range route.Connectors {
			if connector.PrefixType == "SHARED" || connector.ResourceShareName != "" {
				analysis.SharedRoutes++
				break
			}
		}

		// Analyze IP ranges
		ip, _, err := net.ParseCIDR(route.Prefix)
		if err != nil {
			ip = net.ParseIP(route.Prefix)
		}

		if ip != nil {
			if ip.IsPrivate() {
				if ip.To4() != nil {
					firstOctet := ip.To4()[0]
					switch {
					case firstOctet == 10:
						analysis.PrivateRanges["10.x.x.x"]++
					case firstOctet == 172:
						analysis.PrivateRanges["172.16-31.x.x"]++
					case firstOctet == 192:
						analysis.PrivateRanges["192.168.x.x"]++
					}
				}
			} else {
				analysis.PublicRanges++
			}
		}
	}

	return analysis
}

func contains(slice []string, item string) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}

// GetRouteSummary handler
func RouteSummaryGet(client *ak.AlkiraClient) func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		// Extract parameters
		routeType, err := enumArg(request, "type", "received", routeListTypes...)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		groupBy, err := enumArg(request, "groupBy", "connectorType", "connectorType", "segment", "cxp")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		query := ak.RouteQueryParams{
			Type:        routeType,
			SegmentName: request.GetString("segmentName", ""),
			CXP:         request.GetString("cxp", ""),
		}
		if err := checkAdvertised(query.Type, query.SegmentName, query.CXP); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		overlapAsReceived(&query)
		includeDetails := request.GetBool("includeDetails", false)
		includePrefixAnalysis := request.GetBool("includePrefixAnalysis", false)

		routes, stopped, err := readRoutes(ctx, client, query, filteredPageSize, maxRoutesRead)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		// Generate summary
		summary := summarizeRead(routes, groupBy, includeDetails, includePrefixAnalysis, stopped, narrowRouteSummary)

		summaryJSON, err := json.Marshal(summary)
		if err != nil {
			return mcp.NewToolResultError("Failed to marshal summary: " + err.Error()), nil
		}

		return mcp.NewToolResultText(string(summaryJSON)), nil
	}
}

// GetAllRoutes handler with automatic pagination
func AllRouteGet(client *ak.AlkiraClient) func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		// Extract parameters
		routeType, err := enumArg(request, "type", "received", routeListTypes...)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		outputFormat, err := enumArg(request, "outputFormat", "json", "json", "summary", "count")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		batchSize, err := pagingNumber(request, "batchSize")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		if batchSize == 0 {
			batchSize = 50
		}
		batchSize = min(batchSize, 100)
		connectorType, err := connectorTypeArg(request, "connectorType")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		query := ak.RouteQueryParams{
			Type:        routeType,
			SegmentName: request.GetString("segmentName", ""),
			EntityType:  connectorType,
			CXP:         request.GetString("cxp", ""),
		}
		if err := checkAdvertised(query.Type, query.SegmentName, query.CXP); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		overlapAsReceived(&query)

		// Get all routes with pagination
		routes, stopped, err := readRoutes(ctx, client, query, batchSize, maxRoutesRead)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		read, total := len(routes.Data), routes.Pagination.Hits
		note := ""
		if total == 0 {
			note = unmatchedTypeNote(connectorType)
		}

		// Format output
		switch outputFormat {
		case "summary":
			summary := summarizeRead(routes, "connectorType", false, true, stopped, narrowAllRoutes)
			summary.partialRead = summary.withNote(note)
			summaryJSON, err := json.Marshal(summary)
			if err != nil {
				return mcp.NewToolResultError("Failed to marshal summary: " + err.Error()), nil
			}
			return mcp.NewToolResultText(string(summaryJSON)), nil
		case "count":
			count := struct {
				TotalRoutes int `json:"totalRoutes"`
				partialRead
			}{total, newPartialRead(read, total, stopped, narrowAllRoutes).withNote(note)}
			countJSON, _ := json.Marshal(count)
			return mcp.NewToolResultText(string(countJSON)), nil
		default:
			routes.Pagination = ak.PaginationData{Offset: 0, Limit: read, Hits: total}
			result := struct {
				ak.RoutesUIResponse
				partialRead
			}{*routes, newPartialRead(read, total, stopped, narrowAllRoutes).withNote(note)}
			routesJSON, err := json.Marshal(result)
			if err != nil {
				return mcp.NewToolResultError("Failed to marshal routes: " + err.Error()), nil
			}
			return mcp.NewToolResultText(string(routesJSON)), nil
		}
	}
}

// GetRoutesByConnectorType functionality merged into getRoutes with connectorTypes parameter

// Helper functions for pagination

// readRoutes reads the route list page by page, up to maxRead routes. In the
// result, Pagination.Hits is the number of matching routes, which is more than
// len(Data) when the read is partial, and stopped is then the reason if the route service
// ended the read. A cancelled ctx ends the read before the next
// request; the request in flight finishes, as client-go takes no context for it.
func readRoutes(ctx context.Context, client *ak.AlkiraClient, query ak.RouteQueryParams, pageSize, maxRead int) (all *ak.RoutesUIResponse, stopped string, err error) {
	all = &ak.RoutesUIResponse{Data: []ak.RouteUIResult{}}
	var previous []ak.RouteUIResult

	for {
		if err := ctx.Err(); err != nil {
			return nil, "", err
		}
		// The offset follows the rows received, which can differ from the limit sent.
		// With maxRead spent, one row is still asked for, so that Hits is known.
		query.Offset, query.Limit = len(all.Data), max(1, min(pageSize, maxRead-len(all.Data)))

		response, err := client.GetRoutes(query)
		if err != nil {
			// route-collector-server refuses an offset past its unfiltered list, and hits
			// exceeds that list when a route is listed once per matching connector.
			if query.Offset > 0 && query.Offset < all.Pagination.Hits && isBadRequest(err) {
				stopped = stoppedRefused
				break
			}
			return nil, "", err
		}
		all.Pagination.Hits = response.Pagination.Hits
		all.LatestRouteTimestamp = response.LatestRouteTimestamp

		page := response.Data
		// A repeated page means the offset has no effect, so no further page is new.
		if len(page) == 0 {
			break
		}
		if reflect.DeepEqual(page, previous) {
			stopped = stoppedRepeated
			break
		}
		all.Data = append(all.Data, page...)
		// An offset at the end of the list is refused if the list shrinks, so stop at the total.
		if hits := all.Pagination.Hits; len(page) < query.Limit || hits > 0 && len(all.Data) >= hits || len(all.Data) >= maxRead {
			break
		}
		previous = page
	}

	all.Data = all.Data[:min(len(all.Data), maxRead)]
	all.Pagination.Hits = max(all.Pagination.Hits, len(all.Data))
	return all, stopped, nil
}

// summarizeRead summarizes the routes of a readRoutes result.
func summarizeRead(routes *ak.RoutesUIResponse, groupBy string, includeDetails, includePrefixAnalysis bool, stopped, narrow string) *RouteSummaryResponse {
	summary := generateRouteSummary(routes.Data, groupBy, includeDetails, includePrefixAnalysis)
	summary.TotalRoutes = routes.Pagination.Hits
	summary.partialRead = newPartialRead(len(routes.Data), routes.Pagination.Hits, stopped, narrow)
	return summary
}
