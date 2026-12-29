package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	ak "github.com/alkiranet/client-go/tenant"
	"github.com/hashicorp/go-retryablehttp"
	"github.com/mark3labs/mcp-go/mcp"
)

// route builds a route with one connector per connector type.
func route(prefix string, connectorTypes ...string) ak.RouteUIResult {
	r := ak.RouteUIResult{Prefix: prefix, SegmentName: "corp"}
	for i, typ := range connectorTypes {
		var c ak.RouteUIConnector
		c.Connector.ConnectorName = typ + "-" + strconv.Itoa(i)
		c.Connector.ConnectorType = typ
		c.Connector.ConnectorCXPName = "US-WEST"
		r.Connectors = append(r.Connectors, c)
	}
	return r
}

// filterService answers /routes and /route-count over a fixed list as
// route-collector-server does: search emits a route once per connector whose type it
// matches; entityType, group, segmentResourceShare and sourceCXP drop the other
// connectors; HIGH_CHURN emits a route once per suppressed connector; an offset past the
// unfiltered list is a 400.
type filterService struct {
	routes []ak.RouteUIResult
	// maxBody, when set, cuts longer response bodies, as the hosted server does.
	maxBody int
	// status, when set, answers every request with an offset above 0.
	status int
	// read is the latestRouteTimestamp of an answer, by entityType.
	read map[string]int64

	mu      sync.Mutex
	queries []url.Values
}

func (s *filterService) client(t *testing.T) *ak.AlkiraClient {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		s.mu.Lock()
		s.queries = append(s.queries, q)
		s.mu.Unlock()
		offset, _ := strconv.Atoi(q.Get("offset"))
		if offset > 0 && s.status != 0 {
			w.WriteHeader(s.status)
			return
		}
		if offset > len(s.routes) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		rows := s.routes
		if term := strings.ToLower(q.Get("search")); term != "" {
			rows = nil
			for _, rt := range s.routes {
				for _, c := range rt.Connectors {
					if strings.Contains(strings.ToLower(c.Connector.ConnectorType), term) {
						rows = append(rows, rt)
					}
				}
			}
		}
		var matches []ak.RouteUIResult
		for _, rt := range rows {
			rt.Connectors = slices.DeleteFunc(slices.Clone(rt.Connectors), func(c ak.RouteUIConnector) bool {
				return q.Get("entityType") != "" && c.Connector.ConnectorType != q.Get("entityType") ||
					q.Get("group") != "" && c.Connector.ConnectorGroup != q.Get("group") ||
					q.Get("segmentResourceShare") != "" && c.ResourceShareName != q.Get("segmentResourceShare") ||
					q.Get("sourceCXP") != "" && c.Connector.ConnectorCXPName != q.Get("sourceCXP")
			})
			if len(rt.Connectors) == 0 {
				continue
			}
			if q.Get("routeRecvType") != "HIGH_CHURN" {
				matches = append(matches, rt)
				continue
			}
			for _, c := range rt.Connectors {
				if c.RouteSuppressed {
					matches = append(matches, rt)
				}
			}
		}
		if strings.HasSuffix(r.URL.Path, "/route-count") {
			_ = json.NewEncoder(w).Encode(ak.RouteCountUIResult{Count: len(matches)})
			return
		}
		limit := len(matches)
		if v := q.Get("limit"); v != "" {
			limit, _ = strconv.Atoi(v)
		}
		offset = min(offset, len(matches))
		end := min(offset+limit, len(matches))
		body, _ := json.Marshal(ak.RoutesUIResponse{Data: matches[offset:end], Pagination: ak.PaginationData{Offset: offset, Limit: limit, Hits: len(matches)}, LatestRouteTimestamp: s.read[q.Get("entityType")]})
		if s.maxBody > 0 {
			body = body[:min(len(body), s.maxBody)]
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	httpClient := retryablehttp.NewClient()
	httpClient.RetryMax, httpClient.Logger = 0, nil
	return &ak.AlkiraClient{Client: httpClient, URI: srv.URL + "/api", TenantNetworkId: "7", Authorization: "api-key test"}
}

func (s *filterService) requests() []url.Values {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.queries)
}

// routeTexts calls a route tool and returns the text of every content item.
func routeTexts(t *testing.T, h routeHandler, s *filterService, args string) ([]string, bool) {
	t.Helper()
	var req mcp.CallToolRequest
	var decoded map[string]any
	if err := json.Unmarshal([]byte(args), &decoded); err != nil {
		t.Fatal(err)
	}
	req.Params.Arguments = decoded
	res, err := h(s.client(t))(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	var texts []string
	for _, c := range res.Content {
		texts = append(texts, c.(mcp.TextContent).Text)
	}
	return texts, res.IsError
}

// routePage returns the decoded json answer of a successful route tool call.
func routePage(t *testing.T, h routeHandler, s *filterService, args string) routeAnswer {
	t.Helper()
	texts, isErr := routeTexts(t, h, s, args)
	if isErr {
		t.Fatalf("%s: tool error: %s", args, texts[0])
	}
	return decodeRouteAnswer(t, texts[0])
}

func prefixes(routes []ak.RouteUIResult) string {
	var out []string
	for _, r := range routes {
		out = append(out, r.Prefix)
	}
	return strings.Join(out, " ")
}

func TestRouteGet_ConnectorTypes(t *testing.T) {
	routes := []ak.RouteUIResult{
		route("10.0.0.0/24", "AWS_VPC"),
		route("10.0.1.0/24", "IP_SEC"),
		route("10.0.2.0/24", "SAAS", "IP_SEC"),
		route("10.0.3.0/24", "SAAS"),
	}
	for _, tc := range []struct{ args, want string }{
		{`{"connectorTypes":"AWS_VPC,IP_SEC"}`, "10.0.0.0/24 10.0.1.0/24 10.0.2.0/24"},
		// Routes come in the order of the listed types.
		{`{"connectorTypes":"IP_SEC, AWS_VPC"}`, "10.0.1.0/24 10.0.2.0/24 10.0.0.0/24"},
		{`{"connectorTypes":"aws_vpc,ip_sec"}`, "10.0.0.0/24 10.0.1.0/24 10.0.2.0/24"},
		{`{"connectorTypes":"IP_SEC"}`, "10.0.1.0/24 10.0.2.0/24"},
		{`{"connectorTypes":"IP_SEC,SAAS","entityType":"ip_sec"}`, "10.0.1.0/24 10.0.2.0/24"},
		{`{"connectorTypes":","}`, "10.0.0.0/24 10.0.1.0/24 10.0.2.0/24 10.0.3.0/24"},
	} {
		a := routePage(t, RouteGet, &filterService{routes: routes}, tc.args)
		if got := prefixes(a.Data); got != tc.want || a.Pagination.Hits != len(a.Data) {
			t.Errorf("%s: %q hits=%d, want %q", tc.args, got, a.Pagination.Hits, tc.want)
		}
	}

	a := routePage(t, RouteGet, &filterService{routes: routes}, `{"connectorTypes":"AWS_VPC,IP_SEC"}`)
	if len(a.Data) != 3 || len(a.Data[2].Connectors) != 1 || a.Data[2].Connectors[0].Connector.ConnectorType != "IP_SEC" {
		t.Errorf("route connectors = %+v, want the listed types only", a.Data)
	}
}

// Union pages and totals cover the whole list, not the page the route service returns.
func TestRouteGet_ConnectorTypesPaging(t *testing.T) {
	var routes []ak.RouteUIResult
	for i := range 2500 {
		routes = append(routes, route(fmt.Sprintf("10.%d.%d.0/24", i/256, i%256), []string{"AWS_VPC", "IP_SEC", "SAAS"}[i%3]))
	}
	a := routePage(t, RouteGet, &filterService{routes: routes}, `{"connectorTypes":"AWS_VPC,IP_SEC","offset":1600,"limit":100}`)
	if a.Pagination.Hits != 1667 || len(a.Data) != 67 || a.Pagination.Offset != 1600 || a.Pagination.Limit != 100 || a.Partial {
		t.Errorf("rows=%d pagination=%+v partial=%v, want the last 67 of 1667", len(a.Data), a.Pagination, a.Partial)
	}
}

func TestRouteGet_PrefixRange(t *testing.T) {
	for _, tc := range []struct {
		prefix, within string
		want           bool
	}{
		{"10.1.0.0/16", "10.0.0.0/8", true},
		{"10.0.0.0/16", "10.0.0.0/16", true},
		{"10.0.0.0/8", "10.0.0.0/16", false},
		{"11.0.0.0/24", "10.0.0.0/8", false},
		{"10.1.2.3", "10.0.0.0/8", true},
		{"0.0.0.0/0", "10.0.0.0/8", false},
		{"0.0.0.0/0", "0.0.0.0/0", true},
		{"10.0.0.0/8", "0.0.0.0/0", true},
		{"2001:db8:1::/48", "0.0.0.0/0", false},
		{"2001:db8:1::/48", "2001:db8::/32", true},
		{"2001:db8::/32", "2001:db8:1::/48", false},
		{"2001:db9::/48", "2001:db8::/32", false},
		{"::/0", "2001:db8::/32", false},
		{"::/0", "::/0", true},
		{"10.0.0.0/8", "::/0", false},
	} {
		s := &filterService{routes: []ak.RouteUIResult{route(tc.prefix, "IP_SEC")}}
		a := routePage(t, RouteGet, s, fmt.Sprintf(`{"prefixRange":%q}`, tc.within))
		if got := len(a.Data) == 1; got != tc.want || a.Pagination.Hits != len(a.Data) {
			t.Errorf("%s in %s: %v hits=%d, want %v", tc.prefix, tc.within, got, a.Pagination.Hits, tc.want)
		}
	}
}

func TestRouteGet_PrefixRangeCoversAllPages(t *testing.T) {
	routes := make([]ak.RouteUIResult, 0, 10050)
	for i := range 10050 {
		routes = append(routes, route(fmt.Sprintf("10.%d.%d.0/24", i/256, i%256), "IP_SEC"))
	}
	routes[100] = route("192.168.1.0/24", "IP_SEC")
	routes[10049] = route("192.168.2.0/24", "IP_SEC")

	a := routePage(t, RouteGet, &filterService{routes: routes[:250]}, `{"prefixRange":"192.168.0.0/16"}`)
	if prefixes(a.Data) != "192.168.1.0/24" || a.Pagination.Hits != 1 || a.Partial {
		t.Errorf("%q hits=%d partial=%v, want the match on row 101", prefixes(a.Data), a.Pagination.Hits, a.Partial)
	}

	a = routePage(t, RouteGet, &filterService{routes: routes}, `{"prefixRange":"192.168.0.0/16"}`)
	if a.Pagination.Hits != 1 || !a.Partial || a.RoutesRead != 10000 || !strings.Contains(a.Note, "10000 of 10050") {
		t.Errorf("hits=%d partial=%v routesRead=%d note=%q, want a partial answer", a.Pagination.Hits, a.Partial, a.RoutesRead, a.Note)
	}
}

func TestRouteTools_ValuesRefused(t *testing.T) {
	for _, tc := range []struct {
		h          routeHandler
		args, want string
	}{
		{RouteGet, `{"prefixRange":"10.0.0.0"}`, "prefixRange must be a CIDR"},
		{RouteGet, `{"prefixRange":"10.0.0.0/33"}`, "prefixRange must be a CIDR"},
		{RouteGet, `{"type":"recieved"}`, "type must be one of received, advertised, overlap"},
		{RouteGet, `{"overlapType":"STATIC"}`, "overlapType must be one of ALL_OVERLAP, OVERLAP, STATIC_OVERLAP"},
		{RouteGet, `{"prefixType":"EXTERNAL"}`, "prefixType must be one of LOCAL, SHARED"},
		{RouteGet, `{"routeType":"NAT"}`, "routeType must be one of ORIGINAL"},
		{RouteGet, `{"outputFormat":"xml"}`, "outputFormat must be one of json, table, csv, summary"},
		{RouteGetCount, `{"overlapType":"STATIC"}`, "overlapType must be one of ALL_OVERLAP"},
		{RouteGetCount, `{"prefixType":"EXTERNAL"}`, "prefixType must be one of LOCAL, SHARED"},
		{AllRouteGet, `{"type":"recieved"}`, "type must be one of received, advertised, overlap"},
		{AllRouteGet, `{"outputFormat":"csv"}`, "outputFormat must be one of json, summary, count"},
		{RouteSummaryGet, `{"type":"recieved"}`, "type must be one of received, advertised, overlap"},
		{RouteSummaryGet, `{"groupBy":"connectorName"}`, "groupBy must be one of connectorType, segment, cxp"},
		{RouteSummaryGet, `{"groupBy":"prefixRange"}`, "groupBy must be one of connectorType, segment, cxp"},
	} {
		s := &filterService{}
		texts, isErr := routeTexts(t, tc.h, s, tc.args)
		if !isErr || !strings.Contains(texts[0], tc.want) || len(s.requests()) != 0 {
			t.Errorf("%s: isError=%v requests=%d text=%.150q, want %q", tc.args, isErr, len(s.requests()), texts[0], tc.want)
		}
	}
}

func TestRouteTools_ValuesSentAsTheServiceSpellsThem(t *testing.T) {
	s := &filterService{}
	routePage(t, RouteGet, s, `{"type":"Received","prefixType":"local","overlapType":" static_overlap ","routeType":"translated"}`)
	q := s.requests()[0]
	if q.Get("type") != "received" || q.Get("prefixType") != "LOCAL" || q.Get("overlapType") != "STATIC_OVERLAP" || q.Get("routeType") != "TRANSLATED" {
		t.Errorf("query = %v", q)
	}
}

var routeListTools = []struct {
	name string
	h    routeHandler
}{{"route_get", RouteGet}, {"route_get_all", AllRouteGet}, {"route_get_summary", RouteSummaryGet}}

func TestRouteTools_Advertised(t *testing.T) {
	for _, tool := range routeListTools {
		for _, args := range []string{
			`{"type":"advertised"}`,
			`{"type":"advertised","segmentName":"corp"}`,
			`{"type":"advertised","cxp":"US-WEST"}`,
		} {
			s := &filterService{}
			texts, isErr := routeTexts(t, tool.h, s, args)
			if !isErr || !strings.Contains(texts[0], "both segmentName and cxp") || len(s.requests()) != 0 {
				t.Errorf("%s %s: isError=%v requests=%d text=%.150q", tool.name, args, isErr, len(s.requests()), texts[0])
			}
		}
		s := &filterService{}
		routePage(t, tool.h, s, `{"type":"advertised","segmentName":"corp","cxp":"US-WEST"}`)
		if q := s.requests()[0]; q.Get("type") != "advertised" || q.Get("segmentName") != "corp" || q.Get("cxp") != "US-WEST" {
			t.Errorf("%s: query = %v", tool.name, q)
		}
	}
}

func TestRouteTools_TypeOverlap(t *testing.T) {
	for _, tool := range routeListTools {
		s := &filterService{}
		routePage(t, tool.h, s, `{"type":"overlap"}`)
		if q := s.requests()[0]; q.Get("type") != "received" || q.Get("overlapType") != "ALL_OVERLAP" {
			t.Errorf("%s: query = %v, want the received routes that overlap", tool.name, q)
		}
	}
	s := &filterService{}
	routePage(t, RouteGet, s, `{"type":"overlap","overlapType":"SEGSHARE_OVERLAP"}`)
	if q := s.requests()[0]; q.Get("overlapType") != "SEGSHARE_OVERLAP" {
		t.Errorf("query = %v, want the given overlapType", q)
	}
}

func TestRouteSummary_GroupBy(t *testing.T) {
	for groupBy, want := range map[string]string{
		"connectorType": `"summaryByType":[{"connectorType":"IP_SEC"`,
		"segment":       `"summaryBySegment":{"corp":1}`,
		"cxp":           `"summaryByCXP":{"US-WEST":1}`,
		"CXP":           `"summaryByCXP":{"US-WEST":1}`,
	} {
		s := &filterService{routes: []ak.RouteUIResult{route("10.0.0.0/24", "IP_SEC")}}
		texts, isErr := routeTexts(t, RouteSummaryGet, s, fmt.Sprintf(`{"groupBy":%q}`, groupBy))
		if isErr || !strings.Contains(texts[0], want) {
			t.Errorf("groupBy %s: isError=%v text=%s", groupBy, isErr, texts[0])
		}
	}
}

func TestRouteGet_FormatsKeepTotals(t *testing.T) {
	var routes []ak.RouteUIResult
	for i := range 250 {
		routes = append(routes, route(fmt.Sprintf("10.0.%d.0/24", i), "IP_SEC"))
	}
	for _, format := range []string{"table", "csv"} {
		texts, isErr := routeTexts(t, RouteGet, &filterService{routes: routes}, fmt.Sprintf(`{"outputFormat":%q,"offset":200}`, format))
		want := "50 of 250 matching routes (offset 200, limit 100)"
		if isErr || len(texts) != 2 || !strings.Contains(texts[1], want) || !strings.Contains(texts[0], "10.0.200.0/24") {
			t.Errorf("%s: isError=%v items=%q, want the page and %q", format, isErr, texts[min(1, len(texts)-1):], want)
		}
	}

	a := routePage(t, RouteGet, &filterService{routes: routes}, `{"outputFormat":"summary"}`)
	if a.TotalRoutes != 250 || a.Pagination.Hits != 250 || a.Pagination.Limit != 100 || !a.Partial || a.RoutesRead != 100 {
		t.Errorf("summary of one page: %+v", a)
	}
	a = routePage(t, RouteGet, &filterService{routes: routes[:3]}, `{"outputFormat":"summary"}`)
	if a.TotalRoutes != 3 || a.Partial {
		t.Errorf("summary of the whole list: %+v", a)
	}
}

// The hosted server cuts an inner response body at 1 MiB, and raw routes take up to
// 3.6 KB each, so a filtered read has to ask for small pages whatever limit the caller sends.
func TestRouteGet_FilteredReadFitsHostedBodyCap(t *testing.T) {
	var routes []ak.RouteUIResult
	for i := range 1500 {
		r := route(fmt.Sprintf("10.%d.%d.0/24", i/256, i%256), []string{"AWS_VPC", "IP_SEC"}[i%2])
		r.OverlappedRSMetadata = strings.Repeat("x", 3600)
		routes = append(routes, r)
	}
	for _, args := range []string{
		`{"prefixRange":"10.0.0.0/8","limit":1000,"outputFormat":"summary"}`,
		`{"connectorTypes":"AWS_VPC,IP_SEC","limit":5}`,
	} {
		s := &filterService{routes: routes, maxBody: 1 << 20}
		if a := routePage(t, RouteGet, s, args); a.Pagination.Hits != 1500 {
			t.Errorf("%s: hits=%d, want 1500", args, a.Pagination.Hits)
		}
		for _, q := range s.requests() {
			if limit, _ := strconv.Atoi(q.Get("limit")); limit > 100 {
				t.Errorf("%s: page size %d, want at most 100", args, limit)
				break
			}
		}
	}
}

// connectorsByPrefix returns the connector types of each route, and fails on a repeated route.
func connectorsByPrefix(t *testing.T, routes []ak.RouteUIResult, into map[string][]string, unique bool) {
	t.Helper()
	seen := map[string]bool{}
	for _, r := range routes {
		if unique && seen[r.Prefix] {
			t.Errorf("route %s is listed twice", r.Prefix)
		}
		seen[r.Prefix] = true
		for _, c := range r.Connectors {
			if !slices.Contains(into[r.Prefix], c.Connector.ConnectorType) {
				into[r.Prefix] = append(into[r.Prefix], c.Connector.ConnectorType)
				slices.Sort(into[r.Prefix])
			}
		}
	}
}

// A list answers the union of the single-type answers under every filter that the route
// service applies after entityType.
func TestRouteGet_ConnectorTypesEqualTheUnion(t *testing.T) {
	routes := []ak.RouteUIResult{
		route("10.0.0.0/24", "IP_SEC"),
		route("10.0.1.0/24", "AWS_VPC"),
		route("10.0.2.0/24", "AWS_VPC", "IP_SEC"),
		route("10.0.3.0/24", "SAAS", "IP_SEC"),
	}
	for _, r := range routes {
		for i := range r.Connectors {
			c := &r.Connectors[i]
			if r.Prefix != "10.0.3.0/24" || c.Connector.ConnectorType == "SAAS" {
				c.RouteSuppressed, c.Connector.ConnectorGroup, c.ResourceShareName = true, "g1", "s1"
			} else {
				c.Connector.ConnectorCXPName = "EU-CENTRAL"
			}
		}
	}
	for _, filter := range []string{
		`"routeStatus":"suppressed"`, `"routeRecvType":"HIGH_CHURN"`, `"group":"g1"`,
		`"segmentResourceShare":"s1"`, `"sourceCXP":"US-WEST"`,
	} {
		t.Run(filter, func(t *testing.T) {
			union := map[string][]string{}
			for _, typ := range []string{"IP_SEC", "AWS_VPC"} {
				a := routePage(t, RouteGet, &filterService{routes: routes}, fmt.Sprintf(`{"entityType":%q,%s}`, typ, filter))
				connectorsByPrefix(t, a.Data, union, false)
			}
			a := routePage(t, RouteGet, &filterService{routes: routes}, fmt.Sprintf(`{"connectorTypes":"IP_SEC,AWS_VPC",%s}`, filter))
			list := map[string][]string{}
			connectorsByPrefix(t, a.Data, list, true)
			if fmt.Sprint(list) != fmt.Sprint(union) || a.Pagination.Hits != len(a.Data) {
				t.Errorf("list %v hits=%d, want the union %v", list, a.Pagination.Hits, union)
			}
		})
	}
}

func TestRouteGet_ConnectorTypesReadLimit(t *testing.T) {
	var routes []ak.RouteUIResult
	for i := range 12000 {
		routes = append(routes, route(fmt.Sprintf("10.%d.%d.0/24", i/256, i%256), []string{"AWS_VPC", "IP_SEC"}[i%2]))
	}
	a := routePage(t, RouteGet, &filterService{routes: routes}, `{"connectorTypes":"AWS_VPC,IP_SEC"}`)
	if !a.Partial || a.RoutesRead != 10000 || a.Pagination.Hits != 10000 ||
		!strings.Contains(a.Note, "at most 10000 routes") || !strings.Contains(a.Note, "not read in full: IP_SEC.") {
		t.Errorf("hits=%d partial=%v routesRead=%d note=%q", a.Pagination.Hits, a.Partial, a.RoutesRead, a.Note)
	}

	// The first type spends the whole limit; the total still counts the second.
	for i := range routes {
		routes[i].Connectors[0].Connector.ConnectorType = "AWS_VPC"
		if i >= 11900 {
			routes[i].Connectors[0].Connector.ConnectorType = "IP_SEC"
		}
	}
	a = routePage(t, RouteGet, &filterService{routes: routes}, `{"connectorTypes":"AWS_VPC,IP_SEC"}`)
	if a.RoutesRead != 10000 || !strings.Contains(a.Note, "10000 of 12000 routes read.") || !strings.Contains(a.Note, "not read in full: AWS_VPC, IP_SEC.") {
		t.Errorf("routesRead=%d note=%q", a.RoutesRead, a.Note)
	}
}

func TestRouteTools_ConnectorTypeCase(t *testing.T) {
	for _, tc := range []struct {
		h    routeHandler
		args string
	}{
		{RouteGet, `{"entityType":" aws_vpc "}`},
		{RouteGet, `{"connectorTypes":"aws_vpc"}`},
		{AllRouteGet, `{"connectorType":"aws_vpc"}`},
		{RouteGetCount, `{"entityType":"aws_vpc"}`},
	} {
		s := &filterService{routes: []ak.RouteUIResult{route("10.0.0.0/24", "AWS_VPC")}}
		texts, isErr := routeTexts(t, tc.h, s, tc.args)
		if q := s.requests(); isErr || q[0].Get("entityType") != "AWS_VPC" || strings.Contains(texts[0], "note") {
			t.Errorf("%s: isError=%v query=%v text=%.150s", tc.args, isErr, q, texts[0])
		}
	}
}

func TestRouteTools_UnmatchedConnectorTypeNote(t *testing.T) {
	routes := []ak.RouteUIResult{route("10.0.0.0/24", "AWS_VPC")}
	const note = "No route matched connector type VPC with the other filters given. Connector types are spelled like "
	for _, tc := range []struct {
		h    routeHandler
		args string
		want bool
	}{
		{RouteGet, `{"entityType":"VPC"}`, true},
		{RouteGet, `{"connectorTypes":"vpc"}`, true},
		{RouteGet, `{"connectorTypes":"AWS_VPC,VPC"}`, true},
		{RouteGet, `{"entityType":"VPC","prefixRange":"10.0.0.0/8"}`, true},
		{RouteGet, `{"entityType":"VPC","outputFormat":"summary"}`, true},
		{RouteGet, `{"entityType":"VPC","outputFormat":"table"}`, true},
		{RouteGet, `{"entityType":"VPC","outputFormat":"csv"}`, true},
		{AllRouteGet, `{"connectorType":"VPC"}`, true},
		{AllRouteGet, `{"connectorType":"VPC","outputFormat":"count"}`, true},
		{AllRouteGet, `{"connectorType":"VPC","outputFormat":"summary"}`, true},
		{RouteGetCount, `{"entityType":"VPC"}`, true},
		{RouteGet, `{"entityType":"AWS_VPC","prefixRange":"192.168.0.0/16"}`, false},
		{RouteGet, `{}`, false},
	} {
		texts, isErr := routeTexts(t, tc.h, &filterService{routes: routes}, tc.args)
		if got := strings.Contains(strings.Join(texts, " "), note); isErr || got != tc.want {
			t.Errorf("%s: isError=%v text=%q, want the note: %v", tc.args, isErr, texts, tc.want)
		}
	}
}

func TestRouteTools_InputsThatCannotAnswer(t *testing.T) {
	const adv = `"type":"advertised","segmentName":"corp","cxp":"US-WEST",`
	for _, tc := range []struct {
		h          routeHandler
		args, want string
	}{
		{AllRouteGet, `{"connectorType":"AWS_VPC,IP_SEC"}`, "use route_get with connectorTypes"},
		{RouteGet, `{"entityType":"AWS_VPC,IP_SEC"}`, "use route_get with connectorTypes"},
		{RouteGetCount, `{"entityType":"AWS_VPC,IP_SEC"}`, "use route_get with connectorTypes"},
		{RouteGet, `{"entityType":"SAAS","connectorTypes":"AWS_VPC,IP_SEC"}`, "entityType SAAS is not in connectorTypes"},
		{RouteGet, `{` + adv + `"overlapType":"ALL_OVERLAP"}`, "received routes only"},
		{RouteGet, `{` + adv + `"routeStatus":"overlap"}`, "received routes only"},
		{RouteGet, `{` + adv + `"routeRecvType":"OVERLAP"}`, "received routes only"},
		{RouteGet, `{` + adv + `"routeType":"OVERLAP"}`, "received routes only"},
		{RouteGet, `{` + adv + `"segmentId":"12"}`, "advertised routes take segmentName, not segmentId"},
		{RouteGet, `{` + adv + `"segmentId":"12","connectorId":"60"}`, "advertised routes take segmentName, not segmentId"},
		{RouteGet, `{"lpmPrefix":"10.1.0.0/16"}`, "lpmPrefix must be an IP address"},
		{RouteGetCount, `{"lpmPrefix":"10.1.0.0/16"}`, "lpmPrefix must be an IP address"},
		{RouteGet, `{"connectorTypes":"T0,T1,T2,T3,T4,T5,T6,T7,T8,T9,T10,T11,T12,T13,T14,T15,T16,T17,T18,T19,T20,T21,T22,T23,T24,T25,T26,T27,T28,T29,T30,T31,T32,T33,T34,T35,T36,T37,T38,T39,T40,T41,T42,T43,T44,T45,T46,T47,T48,T49,T50"}`, "connectorTypes takes at most 50 types"},
		{RouteGet, `{"segmentId":"12"}`, "segmentId filters only together with connectorId"},
		{RouteGet, `{"connectorId":"60","lpmPrefix":"10.0.0.1"}`, "lpmPrefix with connectorId needs segmentName"},
		{RouteGet, `{"connectorId":"60","lpmPrefix":"10.0.0.1","segmentNames":"corp"}`, "lpmPrefix with connectorId needs segmentName"},
		{RouteGetCount, `{"connectorId":"60","lpmPrefix":"10.0.0.1"}`, "lpmPrefix with connectorId needs segmentName"},
	} {
		s := &filterService{}
		texts, isErr := routeTexts(t, tc.h, s, tc.args)
		if !isErr || !strings.Contains(texts[0], tc.want) || len(s.requests()) != 0 {
			t.Errorf("%s: isError=%v requests=%d text=%.150q, want %q", tc.args, isErr, len(s.requests()), texts[0], tc.want)
		}
	}
	for _, tc := range []struct {
		h    routeHandler
		args string
	}{
		{RouteGet, `{"segmentId":"12","connectorId":"60"}`},
		{RouteGet, `{"connectorId":"60","lpmPrefix":"10.0.0.1","segmentName":"corp"}`},
		{RouteGet, `{"connectorId":"60","lpmPrefix":"10.0.0.1","segmentId":"12"}`},
		{RouteGet, `{"lpmPrefix":"10.0.0.1"}`},
		{RouteGet, `{"lpmPrefix":" 2001:db8::1 "}`},
		{RouteGetCount, `{"connectorId":"60","lpmPrefix":"10.0.0.1","segmentNames":"corp"}`},
	} {
		s := &filterService{}
		if texts, isErr := routeTexts(t, tc.h, s, tc.args); isErr || len(s.requests()) != 1 {
			t.Errorf("%s: isError=%v requests=%d text=%.150q, want it sent", tc.args, isErr, len(s.requests()), texts[0])
		}
	}
}

// The route service answers 400 or an empty page to an offset past the end, depending on
// the filters. route_get answers both the same way.
func TestRouteGet_OffsetPastEnd(t *testing.T) {
	var routes []ak.RouteUIResult
	for i := range 20 {
		routes = append(routes, route(fmt.Sprintf("10.0.%d.0/24", i), []string{"IP_SEC", "SAAS"}[i%2]))
	}
	for args, hits := range map[string]int{
		`{"offset":25}`:                                20,
		`{"offset":15,"entityType":"IP_SEC"}`:          10,
		`{"offset":25,"entityType":"IP_SEC"}`:          10,
		`{"offset":25,"connectorTypes":"IP_SEC,SAAS"}`: 20,
	} {
		texts, isErr := routeTexts(t, RouteGet, &filterService{routes: routes}, args)
		if isErr {
			t.Errorf("%s: tool error: %s", args, texts[0])
			continue
		}
		a := decodeRouteAnswer(t, texts[0])
		want := fmt.Sprintf("is past the end of the %d matching routes", hits)
		if !strings.Contains(texts[0], `"data":[]`) || a.Pagination.Hits != hits || a.Pagination.Offset < 15 || !strings.Contains(a.Note, want) {
			t.Errorf("%s: %s, want an empty page noting %q", args, texts[0], want)
		}
	}
	// A request the service refuses for another reason stays an error.
	s := &filterService{routes: routes}
	texts, isErr := routeTexts(t, RouteGet, s, `{"offset":5,"cxp":"US-WEST","limit":7}`)
	if isErr || strings.Contains(texts[0], "past the end") {
		t.Errorf("offset inside the list: %s", texts[0])
	}
}

func TestRouteGet_SummaryNoteAboveReadLimit(t *testing.T) {
	var routes []ak.RouteUIResult
	for i := range 10050 {
		routes = append(routes, route(fmt.Sprintf("10.%d.%d.0/24", i/256, i%256), "IP_SEC"))
	}
	a := routePage(t, RouteGet, &filterService{routes: routes}, `{"prefixRange":"10.0.0.0/8","outputFormat":"summary"}`)
	for _, want := range []string{"100 of 10000 matching routes found in the routes read.", "10000 of 10050 routes read."} {
		if !strings.Contains(a.Note, want) {
			t.Errorf("note=%q, want %q", a.Note, want)
		}
	}
	if a.RoutesRead != 10000 || strings.Contains(a.Note, "10050 matching") {
		t.Errorf("routesRead=%d note=%q", a.RoutesRead, a.Note)
	}
}

// suppressedTwice returns n routes, each with two suppressed IP_SEC connectors, so the
// route service lists 2n rows under suppressed or search=ip_sec.
func suppressedTwice(n int) []ak.RouteUIResult {
	var routes []ak.RouteUIResult
	for i := range n {
		r := route(fmt.Sprintf("10.0.%d.0/24", i), "IP_SEC", "IP_SEC")
		r.Connectors[0].RouteSuppressed, r.Connectors[1].RouteSuppressed = true, true
		routes = append(routes, r)
	}
	return routes
}

// The route service counts one row per matching connector in hits, and refuses an offset
// past the number of routes before filtering.
func TestRouteGet_RowsPastTheUnfilteredList(t *testing.T) {
	for _, args := range []string{
		`{"routeStatus":"suppressed","connectorTypes":"IP_SEC,AWS_VPC"}`,
		`{"routeStatus":"suppressed","prefixRange":"10.0.0.0/8"}`,
		`{"search":"ip_sec","connectorTypes":"IP_SEC,AWS_VPC"}`,
		`{"search":"ip_sec","prefixRange":"10.0.0.0/8"}`,
	} {
		a := routePage(t, RouteGet, &filterService{routes: suppressedTwice(60)}, args)
		if !a.Partial || a.RoutesRead != 100 || !strings.Contains(a.Note, "100 of 120 routes read. The route service refused the next page.") {
			t.Errorf("%s: partial=%v routesRead=%d note=%q", args, a.Partial, a.RoutesRead, a.Note)
		}
		if !strings.Contains(args, "connectorTypes") {
			continue
		}
		seen := map[string]bool{}
		for _, r := range a.Data {
			if seen[r.Prefix] || len(r.Connectors) != 2 || r.Connectors[0].Connector.ConnectorName == r.Connectors[1].Connector.ConnectorName {
				t.Errorf("%s: route %s repeated or connectors %+v", args, r.Prefix, r.Connectors)
				break
			}
			seen[r.Prefix] = true
		}
		if len(a.Data) != 50 || a.Pagination.Hits != 50 {
			t.Errorf("%s: rows=%d hits=%d, want the 50 routes read", args, len(a.Data), a.Pagination.Hits)
		}
	}
}

// Only the refusal of a further page leaves a partial answer.
func TestRouteGet_OtherErrorsFail(t *testing.T) {
	for _, tc := range []struct {
		status   int
		args     string
		requests int
	}{
		{http.StatusForbidden, `{"prefixRange":"10.0.0.0/8"}`, 2},
		{http.StatusForbidden, `{"connectorTypes":"IP_SEC,AWS_VPC"}`, 2},
		{http.StatusForbidden, `{"offset":5}`, 1},
		{http.StatusBadRequest, `{"offset":5}`, 2},
		{0, `{"offset":80,"routeStatus":"suppressed"}`, 2},
	} {
		s := &filterService{routes: suppressedTwice(60), status: tc.status}
		if tc.status == http.StatusForbidden {
			s.routes = suppressedTwice(120)
		}
		texts, isErr := routeTexts(t, RouteGet, s, tc.args)
		if !isErr || len(s.requests()) != tc.requests {
			t.Errorf("status %d %s: isError=%v requests=%d text=%.150q, want an error after %d", tc.status, tc.args, isErr, len(s.requests()), texts[0], tc.requests)
		}
	}
}

// A route with 200 or more matching connectors fills two pages with the same rows.
func TestRouteGet_RepeatedPageNote(t *testing.T) {
	var routes []ak.RouteUIResult
	for i := range 250 {
		connectors := []string{"IP_SEC"}
		if i == 0 {
			connectors = slices.Repeat(connectors, 250)
		}
		r := route(fmt.Sprintf("10.0.%d.0/24", i), connectors...)
		for j := range r.Connectors {
			r.Connectors[j].RouteSuppressed = true
			r.Connectors[j].Connector.ConnectorName = "same"
		}
		routes = append(routes, r)
	}
	a := routePage(t, RouteGet, &filterService{routes: routes}, `{"routeStatus":"suppressed","prefixRange":"10.0.0.0/8"}`)
	if !a.Partial || !strings.Contains(a.Note, "returned the same page twice") || strings.Contains(a.Note, "send the call again") {
		t.Errorf("partial=%v note=%q", a.Partial, a.Note)
	}
}

// Another filter can leave a correctly spelled type without routes, so the note must not
// call the name wrong.
func TestRouteTools_UnmatchedTypeExcludedByAnotherFilter(t *testing.T) {
	s := &filterService{routes: []ak.RouteUIResult{route("10.0.0.0/24", "AWS_VPC")}}
	a := routePage(t, RouteGet, s, `{"entityType":"AWS_VPC","search":"ipsec"}`)
	if !strings.Contains(a.Note, "No route matched connector type AWS_VPC with the other filters given.") || strings.Contains(a.Note, "Check the name") {
		t.Errorf("note=%q", a.Note)
	}
}

func TestRouteGet_ConnectorTypesLatestTimestamp(t *testing.T) {
	routes := []ak.RouteUIResult{route("10.0.0.0/24", "AWS_VPC"), route("10.0.1.0/24", "IP_SEC")}
	for _, types := range []string{"AWS_VPC,IP_SEC", "IP_SEC,AWS_VPC"} {
		s := &filterService{routes: routes, read: map[string]int64{"AWS_VPC": 200, "IP_SEC": 100}}
		texts, isErr := routeTexts(t, RouteGet, s, `{"connectorTypes":"`+types+`"}`)
		if isErr || !strings.Contains(texts[0], `"latestRouteTimestamp":200`) {
			t.Errorf("%s: isError=%v text=%s, want the latest timestamp", types, isErr, texts[0])
		}
	}
}
