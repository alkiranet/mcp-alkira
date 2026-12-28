package handlers

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net"
	"reflect"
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
	partialRead
}

// maxRoutesRead is the most routes one tool call reads from the route list.
const maxRoutesRead = 10000

// partialRead marks an answer built from only some of the matching routes.
type partialRead struct {
	Partial    bool   `json:"partial,omitempty"`
	RoutesRead int    `json:"routesRead,omitempty"`
	Note       string `json:"note,omitempty"`
}

// newPartialRead marks a read of read routes out of total. narrow tells the caller how
// to read the rest with the tool's own inputs when the read stops at maxRoutesRead.
func newPartialRead(read, total int, narrow string) partialRead {
	if read >= total {
		return partialRead{}
	}
	reason := "The route service returned no further routes; send the call again."
	if read >= maxRoutesRead {
		reason = fmt.Sprintf("One call reads at most %d routes. %s", maxRoutesRead, narrow)
	}
	return partialRead{
		Partial:    true,
		RoutesRead: read,
		Note:       fmt.Sprintf("Partial answer: %d of %d routes read. %s", read, total, reason),
	}
}

const (
	narrowAllRoutes    = "Narrow the query with segmentName, connectorType or cxp to read the rest."
	narrowRouteSummary = "route_get_summary has no filters; use route_get_all with segmentName, connectorType or cxp for a smaller set."
)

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
	OutputFormat            string `json:"outputFormat,omitempty"`
	PrefixRange             string `json:"prefixRange,omitempty"`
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

// getRoutesEnhanced retrieves routes with enhanced filtering and output formatting
func getRoutesEnhanced(client *ak.AlkiraClient, query ak.RouteQueryParams, params EnhancedRouteQueryParams) (interface{}, error) {
	// Get routes with API-level filtering
	routes, err := client.GetRoutes(query)
	if err != nil {
		return nil, err
	}

	// Apply only the remaining client-side filtering that can't be done by API
	filteredRoutes := applyRemainingFiltering(routes.Data, params)
	routes.Data = filteredRoutes

	// Format output based on outputFormat parameter
	switch strings.ToLower(params.OutputFormat) {
	case "summary":
		return generateRouteSummary(routes.Data, "connectorType", false, false), nil
	case "table":
		return formatAsTable(routes.Data), nil
	case "csv":
		return formatAsCSV(routes.Data), nil
	default:
		return routes, nil
	}
}

func RouteGet(client *ak.AlkiraClient) func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		routeType := request.GetString("type", "received")
		if routeType != "received" && routeType != "advertised" && routeType != "overlap" {
			return mcp.NewToolResultError("type must be 'received', 'advertised', or 'overlap'"), nil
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
				SegmentName:          request.GetString("segmentName", ""),
				SegmentNames:         request.GetString("segmentNames", ""),
				CXP:                  request.GetString("cxp", ""),
				ConnectorID:          request.GetString("connectorId", ""),
				Offset:               offset,
				Limit:                limit,
				Search:               request.GetString("search", ""),
				PrefixType:           request.GetString("prefixType", ""),
				RouteType:            request.GetString("routeType", ""),
				SegmentID:            request.GetString("segmentId", ""),
				OverlapType:          strings.TrimSpace(request.GetString("overlapType", "")),
				SourceCXP:            request.GetString("sourceCXP", ""),
				EntityInstance:       request.GetString("entityInstance", ""),
				EntityType:           request.GetString("entityType", ""),
				Group:                request.GetString("group", ""),
				SegmentResourceShare: request.GetString("segmentResourceShare", ""),
				RouteRecvType:        request.GetString("routeRecvType", ""),
				Prefix:               request.GetString("prefix", ""),
				LPMPrefix:            request.GetString("lpmPrefix", ""),
			},
			// Enhanced parameters
			OutputFormat:            request.GetString("outputFormat", "json"),
			PrefixRange:             request.GetString("prefixRange", ""),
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

		// Get routes with enhanced filtering
		routes, err := getRoutesEnhanced(client, query, params)
		if err != nil {
			// Provide helpful error messages for common issues
			if strings.Contains(err.Error(), "404") {
				return mcp.NewToolResultError("Tenant network not found. Verify tenantNetworkId is correct"), nil
			}
			if strings.Contains(err.Error(), "segment") && routeType == "advertised" {
				return mcp.NewToolResultError("For advertised routes, specify either segmentName or cxp parameter"), nil
			}
			return mcp.NewToolResultError("Route query failed: " + err.Error()), nil
		}

		// Return response as JSON
		routesJSON, err := json.Marshal(routes)
		if err != nil {
			return mcp.NewToolResultError("Failed to marshal routes response: " + err.Error()), nil
		}
		return mcp.NewToolResultText(string(routesJSON)), nil
	}
}

func RouteGetCount(client *ak.AlkiraClient) func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if routeType := request.GetString("type", "received"); routeType != "received" {
			return mcp.NewToolResultError("route_get_count counts received routes only; for advertised routes use route_get_all with type 'advertised'"), nil
		}
		recvType, ok := routeCountRecvType(request.GetString("routeRecvType", ""))
		if !ok {
			return mcp.NewToolResultError("routeRecvType must be 'received', 'ALL_OVERLAP' or 'HIGH_CHURN'"), nil
		}

		params := ak.RouteCountQueryParams{
			Type:                 "received",
			SegmentName:          request.GetString("segmentName", ""),
			SegmentNames:         request.GetString("segmentNames", ""),
			CXP:                  request.GetString("cxp", ""),
			ConnectorID:          request.GetString("connectorId", ""),
			SegmentID:            request.GetString("segmentId", ""),
			RouteRecvType:        recvType,
			OverlapType:          strings.TrimSpace(request.GetString("overlapType", "")),
			SourceCXP:            request.GetString("sourceCXP", ""),
			EntityInstance:       request.GetString("entityInstance", ""),
			EntityType:           request.GetString("entityType", ""),
			Group:                request.GetString("group", ""),
			SegmentResourceShare: request.GetString("segmentResourceShare", ""),
			Search:               request.GetString("search", ""),
			Prefix:               request.GetString("prefix", ""),
			LPMPrefix:            request.GetString("lpmPrefix", ""),
			PrefixType:           request.GetString("prefixType", ""),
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

		// Return response as JSON
		routeCountJSON, err := json.Marshal(routeCount)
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

	// Push connector type filtering to API using EntityType
	if params.ConnectorTypes != "" {
		// Take the first connector type for API filtering
		connectorTypes := strings.Split(params.ConnectorTypes, ",")
		if len(connectorTypes) > 0 {
			optimized.EntityType = strings.TrimSpace(connectorTypes[0])
		}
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

// applyRemainingFiltering applies only the filtering that cannot be done by the API
func applyRemainingFiltering(routes []ak.RouteUIResult, params EnhancedRouteQueryParams) []ak.RouteUIResult {
	filtered := routes

	// Handle multiple connector types (API can only handle one)
	if params.ConnectorTypes != "" {
		connectorTypes := strings.Split(params.ConnectorTypes, ",")
		if len(connectorTypes) > 1 {
			// API already filtered by first type, now filter by the remaining types
			filtered = filterByConnectorTypes(filtered, connectorTypes)
		}
	}

	// Filter by prefix range (custom logic that API doesn't support)
	if params.PrefixRange != "" {
		filtered = filterByPrefixRange(filtered, params.PrefixRange)
	}

	return filtered
}

func filterByConnectorTypes(routes []ak.RouteUIResult, connectorTypes []string) []ak.RouteUIResult {
	var filtered []ak.RouteUIResult
	for _, route := range routes {
		for _, connector := range route.Connectors {
			for _, targetType := range connectorTypes {
				if strings.EqualFold(strings.TrimSpace(targetType), connector.Connector.ConnectorType) {
					filtered = append(filtered, route)
					goto nextRoute
				}
			}
		}
	nextRoute:
	}
	return filtered
}

func filterByPrefixRange(routes []ak.RouteUIResult, prefixRange string) []ak.RouteUIResult {
	_, targetNet, err := net.ParseCIDR(prefixRange)
	if err != nil {
		return routes // Invalid CIDR, return all
	}

	var filtered []ak.RouteUIResult
	for _, route := range routes {
		if prefixInRange(route.Prefix, targetNet) {
			filtered = append(filtered, route)
		}
	}
	return filtered
}

func prefixInRange(prefix string, targetNet *net.IPNet) bool {
	if prefix == "0.0.0.0/0" {
		return false // Skip default routes
	}

	ip, _, err := net.ParseCIDR(prefix)
	if err != nil {
		// Try parsing as IP
		ip = net.ParseIP(prefix)
		if ip == nil {
			return false
		}
	}

	return targetNet.Contains(ip)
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
		routeType := request.GetString("type", "received")
		groupBy := request.GetString("groupBy", "connectorType")
		includeDetails := request.GetBool("includeDetails", false)
		includePrefixAnalysis := request.GetBool("includePrefixAnalysis", false)

		routes, err := readRoutes(ctx, client, ak.RouteQueryParams{Type: routeType}, 100)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		// Generate summary
		summary := summarizeRead(routes, groupBy, includeDetails, includePrefixAnalysis, narrowRouteSummary)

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
		routeType := request.GetString("type", "received")
		outputFormat := request.GetString("outputFormat", "json")
		batchSize, err := pagingNumber(request, "batchSize")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		if batchSize == 0 {
			batchSize = 50
		}
		batchSize = min(batchSize, 100)

		// Get all routes with pagination
		routes, err := readRoutes(ctx, client, ak.RouteQueryParams{
			Type:        routeType,
			SegmentName: request.GetString("segmentName", ""),
			EntityType:  request.GetString("connectorType", ""),
			CXP:         request.GetString("cxp", ""),
		}, batchSize)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		read, total := len(routes.Data), routes.Pagination.Hits

		// Format output
		switch strings.ToLower(outputFormat) {
		case "summary":
			summary := summarizeRead(routes, "connectorType", false, true, narrowAllRoutes)
			summaryJSON, err := json.Marshal(summary)
			if err != nil {
				return mcp.NewToolResultError("Failed to marshal summary: " + err.Error()), nil
			}
			return mcp.NewToolResultText(string(summaryJSON)), nil
		case "count":
			count := struct {
				TotalRoutes int `json:"totalRoutes"`
				partialRead
			}{total, newPartialRead(read, total, narrowAllRoutes)}
			countJSON, _ := json.Marshal(count)
			return mcp.NewToolResultText(string(countJSON)), nil
		default:
			routes.Pagination = ak.PaginationData{Offset: 0, Limit: read, Hits: total}
			result := struct {
				ak.RoutesUIResponse
				partialRead
			}{*routes, newPartialRead(read, total, narrowAllRoutes)}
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

// readRoutes reads the route list page by page, up to maxRoutesRead routes. In the
// result, Pagination.Hits is the number of matching routes, which is more than
// len(Data) when the read is partial. A cancelled ctx ends the read before the next
// request; the request in flight finishes, as client-go takes no context for it.
func readRoutes(ctx context.Context, client *ak.AlkiraClient, query ak.RouteQueryParams, pageSize int) (*ak.RoutesUIResponse, error) {
	all := &ak.RoutesUIResponse{Data: []ak.RouteUIResult{}}
	var previous []ak.RouteUIResult

	for len(all.Data) < maxRoutesRead {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		// The offset follows the rows received, which can differ from the limit sent.
		query.Offset, query.Limit = len(all.Data), min(pageSize, maxRoutesRead-len(all.Data))

		response, err := client.GetRoutes(query)
		if err != nil {
			return nil, err
		}
		all.Pagination.Hits = response.Pagination.Hits
		all.LatestRouteTimestamp = response.LatestRouteTimestamp

		page := response.Data
		// A repeated page means the offset has no effect, so no further page is new.
		if len(page) == 0 || reflect.DeepEqual(page, previous) {
			break
		}
		all.Data = append(all.Data, page...)
		// An offset at the end of the list is refused if the list shrinks, so stop at the total.
		if hits := all.Pagination.Hits; len(page) < query.Limit || hits > 0 && len(all.Data) >= hits {
			break
		}
		previous = page
	}

	all.Data = all.Data[:min(len(all.Data), maxRoutesRead)]
	all.Pagination.Hits = max(all.Pagination.Hits, len(all.Data))
	return all, nil
}

// summarizeRead summarizes the routes of a readRoutes result.
func summarizeRead(routes *ak.RoutesUIResponse, groupBy string, includeDetails, includePrefixAnalysis bool, narrow string) *RouteSummaryResponse {
	summary := generateRouteSummary(routes.Data, groupBy, includeDetails, includePrefixAnalysis)
	summary.TotalRoutes = routes.Pagination.Hits
	summary.partialRead = newPartialRead(len(routes.Data), routes.Pagination.Hits, narrow)
	return summary
}
