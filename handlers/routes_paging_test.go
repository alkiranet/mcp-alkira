package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	ak "github.com/alkiranet/client-go/tenant"
	"github.com/hashicorp/go-retryablehttp"
	"github.com/mark3labs/mcp-go/mcp"
)

// routeService answers /routes as route-collector-server does: no limit means every
// route. After maxRequests it answers 400, so that a loop with no end fails the test
// instead of hanging it.
type routeService struct {
	total        int
	ignoreLimit  bool
	ignoreOffset bool
	// hits, when set, is the total reported in place of the number of routes served.
	hits int
	// rejectAtEnd answers 400 to an offset at the end of the list, as the route service
	// does once the list has shrunk below it.
	rejectAtEnd bool
	onRequest   func()

	mu      sync.Mutex
	queries []string
}

const maxRequests = 500

func (s *routeService) client(t *testing.T) *ak.AlkiraClient {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		s.mu.Lock()
		s.queries = append(s.queries, r.URL.RawQuery)
		n := len(s.queries)
		s.mu.Unlock()
		if s.onRequest != nil {
			s.onRequest()
		}
		if at, _ := strconv.Atoi(q.Get("offset")); n > maxRequests || s.rejectAtEnd && at >= s.total {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		offset, limit := 0, s.total
		if !s.ignoreOffset {
			offset, _ = strconv.Atoi(q.Get("offset"))
		}
		if v := q.Get("limit"); v != "" && !s.ignoreLimit {
			limit, _ = strconv.Atoi(v)
		}
		offset = max(0, min(offset, s.total))
		end := max(offset, min(offset+limit, s.total))
		data := []map[string]any{}
		for i := offset; i < end; i++ {
			data = append(data, map[string]any{"prefix": "10." + strconv.Itoa(i/256) + "." + strconv.Itoa(i%256) + ".0/24"})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data, "pagination": map[string]any{"offset": offset, "limit": limit, "hits": max(s.hits, s.total)}})
	}))
	t.Cleanup(srv.Close)
	httpClient := retryablehttp.NewClient()
	httpClient.RetryMax, httpClient.Logger = 0, nil
	return &ak.AlkiraClient{Client: httpClient, URI: srv.URL + "/api", TenantNetworkId: "7", Authorization: "api-key test"}
}

func (s *routeService) requests() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.queries...)
}

type routeHandler func(*ak.AlkiraClient) func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error)

// callRoute calls a route handler with arguments decoded from JSON, as a tool call is.
func callRoute(t *testing.T, ctx context.Context, h routeHandler, client *ak.AlkiraClient, args string) (string, bool) {
	t.Helper()
	var req mcp.CallToolRequest
	var decoded map[string]any
	if err := json.Unmarshal([]byte(args), &decoded); err != nil {
		t.Fatal(err)
	}
	req.Params.Arguments = decoded
	res, err := h(client)(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	return res.Content[0].(mcp.TextContent).Text, res.IsError
}

// routeAnswer holds the fields of every route_get_all and route_get_summary answer.
type routeAnswer struct {
	Data       []ak.RouteUIResult `json:"data"`
	Pagination ak.PaginationData  `json:"pagination"`
	// TotalRoutes is set by the count and summary formats.
	TotalRoutes int    `json:"totalRoutes"`
	Partial     bool   `json:"partial"`
	RoutesRead  int    `json:"routesRead"`
	Note        string `json:"note"`
}

func decodeRouteAnswer(t *testing.T, text string) routeAnswer {
	t.Helper()
	var a routeAnswer
	if err := json.Unmarshal([]byte(text), &a); err != nil {
		t.Fatalf("answer %.200q: %v", text, err)
	}
	return a
}

func TestAllRouteGet_BatchSize(t *testing.T) {
	for _, tc := range []struct {
		name, args string
		total      int
		wantLimit  string
		requests   int
	}{
		{"absent", `{}`, 3, "50", 1},
		{"zero uses the default", `{"batchSize":0}`, 3, "50", 1},
		{"zero with no routes", `{"batchSize":0}`, 0, "50", 1},
		{"zero over several pages", `{"batchSize":0}`, 120, "50", 3},
		{"the minimum", `{"batchSize":1}`, 2, "1", 2},
		{"above the maximum", `{"batchSize":500}`, 150, "100", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &routeService{total: tc.total}
			text, isErr := callRoute(t, context.Background(), AllRouteGet, s.client(t), tc.args)
			if isErr {
				t.Fatalf("tool error: %s", text)
			}
			a := decodeRouteAnswer(t, text)
			unique := map[string]bool{}
			for _, r := range a.Data {
				unique[r.Prefix] = true
			}
			if len(a.Data) != tc.total || len(unique) != tc.total || a.Pagination.Hits != tc.total || a.Partial {
				t.Errorf("rows=%d unique=%d hits=%d partial=%v, want %d complete routes", len(a.Data), len(unique), a.Pagination.Hits, a.Partial, tc.total)
			}
			got := s.requests()
			if len(got) != tc.requests || !strings.Contains(got[0], "limit="+tc.wantLimit+"&") {
				t.Errorf("%d requests starting %q, want %d with limit=%s", len(got), got[0], tc.requests, tc.wantLimit)
			}
		})
	}
}

func TestRouteTools_PagingArgsRefused(t *testing.T) {
	for _, tc := range []struct {
		tool, arg, args string
		h               routeHandler
	}{
		{"route_get_all", "batchSize", `{"batchSize":-1}`, AllRouteGet},
		{"route_get_all", "batchSize", `{"batchSize":1.5}`, AllRouteGet},
		{"route_get", "limit", `{"limit":-1}`, RouteGet},
		{"route_get", "offset", `{"offset":-1}`, RouteGet},
		{"route_get", "offset", `{"offset":"-5"}`, RouteGet},
	} {
		t.Run(tc.tool+" "+tc.args, func(t *testing.T) {
			s := &routeService{total: 3}
			text, isErr := callRoute(t, context.Background(), tc.h, s.client(t), tc.args)
			if want := tc.arg + " must be a non-negative integer"; !isErr || !strings.Contains(text, want) {
				t.Errorf("isError=%v text=%.200q, want %q", isErr, text, want)
			}
			if got := s.requests(); len(got) != 0 {
				t.Errorf("%d requests, want none; first %q", len(got), got[0])
			}
		})
	}
}

func TestRouteGet_LimitBounds(t *testing.T) {
	for args, want := range map[string]string{
		`{}`: "100", `{"limit":0}`: "100", `{"limit":1000}`: "1000", `{"limit":1001}`: "100", `{"limit":"25"}`: "25",
	} {
		s := &routeService{total: 3}
		if text, isErr := callRoute(t, context.Background(), RouteGet, s.client(t), args); isErr {
			t.Fatalf("%s: tool error: %s", args, text)
		}
		if got := s.requests(); len(got) != 1 || !strings.Contains(got[0], "limit="+want+"&") {
			t.Errorf("%s: requests %q, want limit=%s", args, got, want)
		}
	}
}

func TestRouteReadLoop_Ends(t *testing.T) {
	for _, h := range []struct {
		tool string
		h    routeHandler
	}{{"route_get_all", AllRouteGet}, {"route_get_summary", RouteSummaryGet}} {
		for _, tc := range []struct {
			name     string
			service  *routeService
			requests int
			read     int
		}{
			{"with no routes", &routeService{}, 1, 0},
			{"at the reported total", &routeService{total: 200, rejectAtEnd: true}, 2, 200},
			{"on an empty page", &routeService{total: 100, hits: 130}, 2, 100},
			{"on a repeated page", &routeService{total: 150, ignoreOffset: true}, 2, 100},
			{"when the service ignores the limit", &routeService{total: 250, ignoreLimit: true}, 1, 250},
		} {
			t.Run(h.tool+" "+tc.name, func(t *testing.T) {
				s := tc.service
				text, isErr := callRoute(t, context.Background(), h.h, s.client(t), `{"batchSize":100}`)
				if isErr || len(s.requests()) != tc.requests {
					t.Fatalf("isError=%v requests=%d text=%.200q, want %d requests", isErr, len(s.requests()), text, tc.requests)
				}
				a := decodeRouteAnswer(t, text)
				read := a.TotalRoutes
				if h.tool == "route_get_all" {
					unique := map[string]bool{}
					for _, r := range a.Data {
						unique[r.Prefix] = true
					}
					if read = len(a.Data); len(unique) != read {
						t.Errorf("rows=%d unique=%d, want each route once", read, len(unique))
					}
				}
				if a.Partial {
					read = a.RoutesRead
				}
				if total := max(s.hits, s.total); read != tc.read || a.Partial != (tc.read < total) {
					t.Errorf("read=%d partial=%v, want %d of %d routes", read, a.Partial, tc.read, total)
				}
			})
		}
		t.Run(h.tool+" when the context is cancelled", func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			s := &routeService{total: 1000, onRequest: cancel}
			text, isErr := callRoute(t, ctx, h.h, s.client(t), `{}`)
			if !isErr || !strings.Contains(text, context.Canceled.Error()) || len(s.requests()) != 1 {
				t.Fatalf("isError=%v requests=%d text=%.200q, want the context error after 1 request", isErr, len(s.requests()), text)
			}
		})
		t.Run(h.tool+" with a context cancelled before the call", func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			s := &routeService{total: 1000}
			text, isErr := callRoute(t, ctx, h.h, s.client(t), `{}`)
			if !isErr || len(s.requests()) != 0 {
				t.Fatalf("isError=%v requests=%d text=%.200q, want no request", isErr, len(s.requests()), text)
			}
		})
	}
}

func TestRouteReadLimit(t *testing.T) {
	for _, tc := range []struct {
		tool, args string
		h          routeHandler
		rows       bool
	}{
		{"route_get_all json", `{"batchSize":100}`, AllRouteGet, true},
		{"route_get_all uneven batch", `{"batchSize":30}`, AllRouteGet, true},
		{"route_get_all count", `{"batchSize":100,"outputFormat":"count"}`, AllRouteGet, false},
		{"route_get_all summary", `{"batchSize":100,"outputFormat":"summary"}`, AllRouteGet, false},
		{"route_get_summary", `{}`, RouteSummaryGet, false},
	} {
		for _, total := range []int{10000, 10050} {
			t.Run(tc.tool+" "+strconv.Itoa(total), func(t *testing.T) {
				s := &routeService{total: total}
				text, isErr := callRoute(t, context.Background(), tc.h, s.client(t), tc.args)
				if isErr {
					t.Fatalf("tool error: %s", text)
				}
				a := decodeRouteAnswer(t, text)
				got := a.TotalRoutes
				if tc.rows {
					got = a.Pagination.Hits
					if len(a.Data) != 10000 {
						t.Errorf("rows=%d, want 10000", len(a.Data))
					}
				}
				if got != total {
					t.Errorf("total=%d, want %d", got, total)
				}
				if total == 10000 {
					if a.Partial || a.Note != "" {
						t.Errorf("partial=%v note=%q, want a complete answer", a.Partial, a.Note)
					}
					return
				}
				if !a.Partial || a.RoutesRead != 10000 || !strings.Contains(a.Note, "10000 of 10050") || !strings.Contains(a.Note, "at most 10000 routes") {
					t.Errorf("partial=%v routesRead=%d note=%q", a.Partial, a.RoutesRead, a.Note)
				}
			})
		}
	}
}

// The note names the reason for a short read and only filters that the tool has.
func TestRoutePartialNote(t *testing.T) {
	for _, tc := range []struct {
		name      string
		h         routeHandler
		service   *routeService
		want, not string
	}{
		{"route_get_all at the limit", AllRouteGet, &routeService{total: 10050},
			"at most 10000 routes. Narrow the query with segmentName, connectorType or cxp", "returned no further"},
		{"route_get_summary at the limit", RouteSummaryGet, &routeService{total: 10050},
			"use route_get_all with segmentName, connectorType or cxp", "Narrow the query"},
		{"route_get_all short read", AllRouteGet, &routeService{total: 100, hits: 130},
			"100 of 130 routes read. The route service returned no further routes", "10000"},
		{"route_get_summary short read", RouteSummaryGet, &routeService{total: 100, hits: 130},
			"100 of 130 routes read. The route service returned no further routes", "10000"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text, isErr := callRoute(t, context.Background(), tc.h, tc.service.client(t), `{}`)
			if a := decodeRouteAnswer(t, text); isErr || !strings.Contains(a.Note, tc.want) || strings.Contains(a.Note, tc.not) {
				t.Errorf("isError=%v note=%q, want %q and not %q", isErr, a.Note, tc.want, tc.not)
			}
		})
	}
}

func TestAllRouteGet_EmptyData(t *testing.T) {
	text, isErr := callRoute(t, context.Background(), AllRouteGet, (&routeService{}).client(t), `{}`)
	if isErr || !strings.Contains(text, `"data":[]`) {
		t.Errorf("isError=%v text=%s, want an empty data list", isErr, text)
	}
}
