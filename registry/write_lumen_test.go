package registry

import (
	"encoding/json"
	"maps"
	"net/url"
	"strings"
	"testing"

	ak "github.com/alkiranet/client-go/tenant"
	"github.com/alkiranet/mcp-alkira/handlers"
	"github.com/alkiranet/mcp-alkira/writes"
	"github.com/mark3labs/mcp-go/server"
)

func init() {
	familySpecs = append(familySpecs, lumenConnectorSpec)
	maps.Copy(scenarioRows, map[string]map[string]string{
		"connector_lumen_intelligent_gateway": {
			scCRUD:              "TestFamilies_CreateRequestShape TestFamilies_UpdateMerge TestFamilies_DeleteWithCode; unit only (no Lumen gateway on dev)",
			scExternalDelete:    "TestFamilies_NotFound TestFamilies_DeleteWithCode",
			scRetryOn429:        "TestWrite_ErrorMapping; CG-W5 (client-go)",
			scImportNonexistent: "TestFamilies_NotFound",
			scWaveCoalescing:    "MA-W13 (ST-03)",
			scRequestFailed:     "MA-W18 (ST-03)",
			scPreflightBlocked:  "TestFamilies_StateGuard; MA-W13 (ST-03)",
			scMissingRequestID:  "MA-W12 (ST-03)",
			scTimeoutPartial:    "TestWrite_Outcomes; MA-W18 (ST-03)",
			scSoftDeleteOff:     "TestFamilies_DeletePreview",
		},
	})
}

// Stored bodies follow the TPS GET shapes
// (model/lumenintelligentgateway/LumenIntelligentGatewayConnector.java).
var lumenConnectorSpec = familySpec{
	name: "connector_lumen_intelligent_gateway", noun: "Lumen Intelligent Gateway connector", f: family(writes.ConnectorLumenIntelligentGateway),
	coll: "lumen-intelligent-gateway-connectors", connector: "LUMEN_INTELLIGENT_GATEWAY",
	flags:    []string{ak.LumenIntelligentGatewayFlag},
	notFound: fault{status: 404, body: `{"code":"AK000003","message":"Could not find connector with id : 404"}`},
	stored:   lumenConnectorStored,
	create:   lumenConnectorBody,
	readOnly: []string{"implicitGroupId", "lastEnabled", "previousState"},
	creates: []createCase{
		{[]string{ak.LumenIntelligentGatewayFlag}, lumenConnectorBody("lc1"), withFields(lumenConnectorBody("lc1"), map[string]any{
			"enabled":        true,
			"segmentOptions": []any{map[string]any{"segmentName": "seg-a", "advertiseOnPremRoutes": false, "disableInternetExit": false}},
		}), nil},
	},
	invalid: map[string]toolCase{
		// TPS sets no charset or length on the connector name or description
		// (LumenIntelligentGatewayConnector.java:40-45).
		"charset":        {},
		"maxlen":         {},
		"trailing space": {},
		"loopback /24":   {"_create", map[string]any{"body": withFields(lumenConnectorBody("lc1"), map[string]any{"loopbackPrefix": "10.200.34.0/24"})}, "loopbackPrefix"},
		"two segments": {"_create", map[string]any{"body": withFields(lumenConnectorBody("lc1"), map[string]any{"segmentOptions": []any{
			map[string]any{"segmentName": "seg-a"}, map[string]any{"segmentName": "seg-b"}}})}, "segmentOptions"},
		"size": {"_create", map[string]any{"body": withFields(lumenConnectorBody("lc1"), map[string]any{"size": "XSMALL"})}, "size must be one of"},
	},
	inUse: []inUseCase{
		{fault{status: 409, body: `{"code":"AK000001","message":"CONNECTOR with id 7 is still referred externally"}`}, "referred externally"},
	},
	previews: []previewCase{
		{"PENDING", []string{"Deployed: no, never deployed (state PENDING).", `Also deleted with it: "lc7".`}},
	},
}

func lumenConnectorStored() map[string]any {
	return map[string]any{"name": "lc7", "description": "seven", "cxp": "US-WEST", "size": "LARGE", "enabled": true, "billingTags": []any{},
		"implicitGroupId": 61101, "lumenIntelligentGatewayId": 1, "loopbackPrefix": "10.200.34.0/26", "lastEnabled": 1763600000,
		"segmentOptions": []any{map[string]any{"segmentName": "seg-a", "advertiseOnPremRoutes": false, "disableInternetExit": true}},
		"instances":      []any{map[string]any{"id": 500, "name": "a", "onRampRegion": "SEA-01", "bandwidthInMbps": 1000}}}
}

func lumenConnectorBody(name string) map[string]any {
	return map[string]any{"name": name, "cxp": "US-WEST", "size": "LARGE", "lumenIntelligentGatewayId": 1, "loopbackPrefix": "10.200.34.0/26",
		"segmentOptions": []any{map[string]any{"segmentName": "seg-a"}},
		"instances":      []any{map[string]any{"name": "a", "onRampRegion": "SEA-01"}}}
}

// Gateways have no write tool, with or without writes enabled (LU-2), and
// their read tools say so (LU-3).
func TestLumenGateway_ReadOnly(t *testing.T) {
	var res struct {
		Tools []struct{ Name, Description string } `json:"tools"`
	}
	srv := allWriteServer(t)
	if err := Register(srv, noClient); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(call(t, srv, "tools/list", nil), &res); err != nil {
		t.Fatal(err)
	}
	reads := 0
	for _, tool := range res.Tools {
		rest, ok := strings.CutPrefix(tool.Name, "lumen_intelligent_gateway_")
		if !ok {
			continue
		}
		switch rest {
		case "create", "update", "delete":
			t.Errorf("gateway write tool %s is served", tool.Name)
		case "get_all", "get_by_id", "get_by_name", "get_total":
			reads++
			if !strings.Contains(tool.Description, "ordered, changed and deleted in the portal only") {
				t.Errorf("%s description lacks the portal-only note: %s", tool.Name, tool.Description)
			}
		}
	}
	if reads != 4 {
		t.Fatalf("%d gateway read tools, want 4", reads)
	}
}

// LU-5: with the flag off, every Lumen tool refuses and sends no request
// other than the flag read.
func TestLumen_FlagOffRefusesEveryTool(t *testing.T) {
	args := map[string]map[string]any{
		"lumen_intelligent_gateway_get_all":               {},
		"lumen_intelligent_gateway_get_by_id":             {"lumenIntelligentGatewayId": "1"},
		"lumen_intelligent_gateway_get_by_name":           {"lumenIntelligentGatewayName": "g"},
		"lumen_intelligent_gateway_get_total":             {},
		"lumen_intelligent_gateway_on_ramp_regions":       {"cxp": "US-WEST"},
		"lumen_intelligent_gateway_loopback_subnets":      {},
		"connector_lumen_intelligent_gateway_get_all":     {},
		"connector_lumen_intelligent_gateway_get_by_id":   {"connectorId": "7"},
		"connector_lumen_intelligent_gateway_get_by_name": {"connectorName": "lc7"},
		"connector_lumen_intelligent_gateway_get_total":   {},
		"connector_lumen_intelligent_gateway_create":      {"body": lumenConnectorBody("lc1")},
		"connector_lumen_intelligent_gateway_update":      {"id": "7", "patch": map[string]any{"description": "x"}},
		"connector_lumen_intelligent_gateway_delete":      {"id": "7"},
	}
	for _, c := range []struct {
		name, code, text string
		flagStatus       int
	}{
		{"off", "not_enabled", "is not enabled for this tenant (tenant feature " + ak.LumenIntelligentGatewayFlag + " is off); nothing was sent.", 0},
		{"unreadable", "flags_unavailable", "Nothing was sent.", 400},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newLumenEnv(t)
			e.portal.flagStatus = c.flagStatus
			served := 0
			for name := range toolSchemas(t, e.srv) {
				if !strings.Contains(name, "lumen") {
					continue
				}
				served++
				a, ok := args[name]
				if !ok {
					t.Errorf("%s: no flag-off case", name)
					continue
				}
				mustRefuse(t, e.call(name, a), c.code, c.text)
			}
			if served != len(args) {
				t.Errorf("%d Lumen tools served, want %d", served, len(args))
			}
			if reqs := e.portal.requests(); len(reqs) != 0 {
				t.Fatalf("requests sent: %+v", reqs)
			}
		})
	}
}

// Reads need the Lumen flag only: they keep working while MCP writes are
// disabled for the tenant.
func TestLumen_ReadsWithWritesDisabled(t *testing.T) {
	e := newLumenEnv(t)
	e.portal.flags = []string{ak.LumenIntelligentGatewayFlag, ak.WriteDisabledFlag}
	r := e.call("connector_lumen_intelligent_gateway_get_by_id", map[string]any{"connectorId": "7"})
	mustOK(t, r)
	if !strings.Contains(r.Text, "lc7") {
		t.Fatalf("text = %s", r.Text)
	}
	mustRefuse(t, e.call("connector_lumen_intelligent_gateway_update", map[string]any{"id": "7", "patch": map[string]any{"description": "x"}}), "writes_disabled", "nothing was sent")
}

// newLumenEnv serves every registered tool against a portal that holds
// connector 7 and has no tenant feature.
func newLumenEnv(t *testing.T) *writeEnv {
	t.Helper()
	s := lumenConnectorSpec
	s.flags = nil
	e := newFamilyEnv(t, s)
	s.put(e, 7, s.stored())
	e.serve = func() *server.MCPServer {
		srv := server.NewMCPServer("mcp-alkira", "test")
		get := providerFor(e.portal.client())
		if err := Register(srv, get); err != nil {
			t.Fatal(err)
		}
		if err := RegisterWrite(srv, get, handlers.WithConfirmKey(e.key)); err != nil {
			t.Fatal(err)
		}
		return srv
	}
	e.setPipeline()
	return e
}

// LU-1: each Lumen read sends one GET to its own path (TPS
// ResourceCollectionName.java:75-77, ipam GlobalIPBlockController).
func TestLumen_ReadPaths(t *testing.T) {
	const net = "/api/tenantnetworks/7/"
	for _, c := range []struct {
		tool  string
		args  map[string]any
		path  string
		query string
	}{
		{"lumen_intelligent_gateway_get_all", map[string]any{"offset": "5", "limit": "20"}, net + "lumen-intelligent-gateways", "limit=20&offset=5"},
		{"lumen_intelligent_gateway_get_by_id", map[string]any{"lumenIntelligentGatewayId": "1"}, net + "lumen-intelligent-gateways/1", ""},
		{"lumen_intelligent_gateway_get_by_name", map[string]any{"lumenIntelligentGatewayName": "g 1"}, net + "lumen-intelligent-gateways", "search=g+1"},
		{"lumen_intelligent_gateway_get_total", nil, net + "lumen-intelligent-gateways", ""},
		{"lumen_intelligent_gateway_on_ramp_regions", map[string]any{"cxp": "US-WEST"}, net + "lumen-intelligent-gateway-on-ramp-regions", "cxp=US-WEST"},
		{"lumen_intelligent_gateway_loopback_subnets", nil, "/api/loopbacksubnets", "type=LUMEN_INTELLIGENT_GATEWAY_LOOPBACK"},
		{"connector_lumen_intelligent_gateway_get_all", map[string]any{"offset": "5", "limit": "20"}, net + "lumen-intelligent-gateway-connectors", "limit=20&offset=5"},
		{"connector_lumen_intelligent_gateway_get_by_id", map[string]any{"connectorId": "7"}, net + "lumen-intelligent-gateway-connectors/7", ""},
		{"connector_lumen_intelligent_gateway_get_by_name", map[string]any{"connectorName": "lc7"}, net + "lumen-intelligent-gateway-connectors", "name=lc7"},
		{"connector_lumen_intelligent_gateway_get_total", nil, net + "lumen-intelligent-gateway-connectors", ""},
	} {
		t.Run(c.tool, func(t *testing.T) {
			client, seen := fakePortal(t, nil)
			var res toolResult
			args := c.args
			if args == nil {
				args = map[string]any{}
			}
			if err := json.Unmarshal(call(t, newServer(providerFor(client)), "tools/call", map[string]any{"name": c.tool, "arguments": args}), &res); err != nil || res.IsError {
				t.Fatalf("%v %+v", err, res)
			}
			want, err := url.ParseQuery(c.query)
			if err != nil {
				t.Fatal(err)
			}
			paths, queries := seen.get(), seen.getQueries()
			if len(paths) != 1 || paths[0] != c.path {
				t.Fatalf("requests = %v, want one GET %s", paths, c.path)
			}
			for k := range want {
				if queries[0].Get(k) != want.Get(k) {
					t.Errorf("query %v, want %s", queries[0], c.query)
				}
			}
		})
	}
}
