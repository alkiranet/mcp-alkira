package registry

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	ak "github.com/alkiranet/client-go/tenant"
	"github.com/alkiranet/mcp-alkira/handlers"
	"github.com/alkiranet/mcp-alkira/internal/confirm"
	"github.com/alkiranet/mcp-alkira/writes"
	"github.com/hashicorp/go-retryablehttp"
	"github.com/mark3labs/mcp-go/server"
)

func init() {
	familySpecs = append(familySpecs, lumenConnectorSpec)
	maps.Copy(scenarioRows, map[string]map[string]string{
		"lumen_intelligent_gateway": {
			scCRUD:              "TestLumenGateway_CreateTwoStep TestLumenGateway_UpdateDelete; unit only (a create orders from Lumen)",
			scExternalDelete:    "TestLumenGateway_NotFound",
			scRetryOn429:        "TestLumenGateway_CreateLost; client-go lumen create sent once",
			scImportNonexistent: "TestLumenGateway_NotFound",
		},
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
		"lumen_intelligent_gateway_billing_accounts":      {},
		"connector_lumen_intelligent_gateway_get_all":     {},
		"connector_lumen_intelligent_gateway_get_by_id":   {"connectorId": "7"},
		"connector_lumen_intelligent_gateway_get_by_name": {"connectorName": "lc7"},
		"connector_lumen_intelligent_gateway_get_total":   {},
		"connector_lumen_intelligent_gateway_create":      {"body": lumenConnectorBody("lc1")},
		"connector_lumen_intelligent_gateway_update":      {"id": "7", "patch": map[string]any{"description": "x"}},
		"connector_lumen_intelligent_gateway_delete":      {"id": "7"},
		"lumen_intelligent_gateway_create":                {"body": lumenGatewayBody(nil)},
		"lumen_intelligent_gateway_update":                {"id": "1", "patch": map[string]any{"description": "x"}},
		"lumen_intelligent_gateway_delete":                {"id": "1"},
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
		{"lumen_intelligent_gateway_billing_accounts", map[string]any{"search": "ban 1"}, "/api/billing-accounts", "offset=0&limit=100&search=ban+1"},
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

// lumenGatewayEnv serves the gateway write tools over a writePortal of
// /lumen-intelligent-gateways, behind a front that answers the tenant
// network and tenant preference reads of the default billing account.
type lumenGatewayEnv struct {
	*writeEnv
	mu  sync.Mutex
	ban string // the tenant default; "" leaves it unset
}

func newLumenGatewayEnv(t *testing.T) *lumenGatewayEnv {
	t.Helper()
	e := &lumenGatewayEnv{writeEnv: &writeEnv{t: t, portal: newWritePortal(t, "lumen-intelligent-gateways"),
		now: time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC), key: confirm.RandomKey()}, ban: "BAN-DEFAULT"}
	e.portal.flags = []string{ak.LumenIntelligentGatewayFlag}
	e.portal.notFound = &fault{status: 404, body: `{"code":"AK000003","message":"Lumen Intelligent Gateway not found"}`}
	back, _ := url.Parse(e.portal.srv.URL)
	proxy := httputil.NewSingleHostReverseProxy(back)
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "GET" && r.URL.Path == "/api/tenantnetworks/7":
			fmt.Fprint(w, `{"id":7,"tenantId":42,"state":"SUCCESS"}`)
		case r.Method == "GET" && r.URL.Path == "/api/tenants/42/preferences":
			e.mu.Lock()
			defer e.mu.Unlock()
			if e.ban == "" {
				fmt.Fprint(w, `{"lumenDefaultBillingAccountNumber":null}`)
				return
			}
			fmt.Fprintf(w, `{"lumenDefaultBillingAccountNumber":%q}`, e.ban)
		default:
			proxy.ServeHTTP(w, r)
		}
	}))
	t.Cleanup(front.Close)
	hc := retryablehttp.NewClient()
	hc.RetryMax, hc.Logger = 0, nil
	client := &ak.AlkiraClient{Client: hc, URI: front.URL + "/api", TenantNetworkId: "7", Authorization: "api-key test"}
	e.serve = func() *server.MCPServer {
		srv := server.NewMCPServer("mcp-alkira", "test")
		for _, f := range writeFamilies {
			if f.Name == "lumen_intelligent_gateway" {
				f.register(srv, providerFor(client), e.p)
			}
		}
		return srv
	}
	e.setPipeline()
	return e
}

func (e *lumenGatewayEnv) setBAN(ban string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.ban = ban
}

func lumenGatewayBody(fields map[string]any) map[string]any {
	return withFields(map[string]any{"name": "g1", "tier": "10GBPS"}, fields)
}

func TestLumenGateway_CreateTwoStep(t *testing.T) {
	e := newLumenGatewayEnv(t)
	body := lumenGatewayBody(map[string]any{"description": "edge"})
	r := e.call("lumen_intelligent_gateway_create", map[string]any{"body": body})
	code := previewCode(t, r)
	for _, want := range []string{
		"Nothing was sent.",
		"Billing account: BAN-DEFAULT (the tenant's default Lumen billing account",
		"Tier (size): 10GBPS.",
		"Billable: yes.",
		"Live at once: yes.",
		"lumen_intelligent_gateway_get_by_name",
	} {
		if !strings.Contains(r.Text, want) {
			t.Fatalf("preview lacks %q:\n%s", want, r.Text)
		}
	}
	if n := len(e.portal.requests()); n != 0 {
		t.Fatalf("preview sent %d requests: %+v", n, e.portal.requests())
	}

	r = e.call("lumen_intelligent_gateway_create", map[string]any{"body": body, "confirmCode": code})
	mustOK(t, r)
	if e.portal.count("POST") != 1 || !strings.Contains(r.Text, "Lumen has not confirmed the order yet (state PENDING)") {
		t.Fatalf("create: %s\n%+v", r.Text, e.portal.requests())
	}
	if got := sentBody(t, e.writeEnv, "POST"); got["billingAccountNumber"] != nil || got["tier"] != "10GBPS" || got["description"] != "edge" {
		t.Fatalf("POST body = %v", got)
	}

	// The code is spent: the same name now exists, and the duplicate guard refuses a second order.
	r = e.call("lumen_intelligent_gateway_create", map[string]any{"body": body, "confirmCode": code})
	if !r.IsError || e.portal.count("POST") != 1 {
		t.Fatalf("replayed code: %+v, %d POSTs", r, e.portal.count("POST"))
	}
}

func TestLumenGateway_CreateExplicitBAN(t *testing.T) {
	e := newLumenGatewayEnv(t)
	e.setBAN("")
	body := lumenGatewayBody(map[string]any{"billingAccountNumber": "BAN-7"})
	r := e.call("lumen_intelligent_gateway_create", map[string]any{"body": body})
	code := previewCode(t, r)
	if !strings.Contains(r.Text, "Billing account: BAN-7 (from billingAccountNumber") {
		t.Fatalf("preview:\n%s", r.Text)
	}
	mustOK(t, e.call("lumen_intelligent_gateway_create", map[string]any{"body": body, "confirmCode": code}))
	if got := sentBody(t, e.writeEnv, "POST"); got["billingAccountNumber"] != "BAN-7" {
		t.Fatalf("POST body = %v", got)
	}
}

func TestLumenGateway_CreateRefusals(t *testing.T) {
	create := func(e *lumenGatewayEnv, body map[string]any, code string) writeResult {
		args := map[string]any{"body": body}
		if code != "" {
			args["confirmCode"] = code
		}
		return e.call("lumen_intelligent_gateway_create", args)
	}
	t.Run("no default billing account", func(t *testing.T) {
		e := newLumenGatewayEnv(t)
		e.setBAN("")
		r := create(e, lumenGatewayBody(nil), "")
		mustRefuse(t, r, "not_sent", "no default Lumen billing account")
		if strings.Contains(r.Text, "confirmCode:") {
			t.Fatalf("code issued: %s", r.Text)
		}
	})
	t.Run("blank billing account", func(t *testing.T) {
		e := newLumenGatewayEnv(t)
		mustRefuse(t, create(e, lumenGatewayBody(map[string]any{"billingAccountNumber": ""}), ""), "not_sent", "billingAccountNumber is blank")
	})
	t.Run("flag off", func(t *testing.T) {
		e := newLumenGatewayEnv(t)
		e.portal.flags = nil
		r := create(e, lumenGatewayBody(nil), "")
		if !r.IsError || strings.Contains(r.Text, "confirmCode:") {
			t.Fatalf("flag off: %+v", r)
		}
	})
	t.Run("body changed", func(t *testing.T) {
		e := newLumenGatewayEnv(t)
		code := previewCode(t, create(e, lumenGatewayBody(nil), ""))
		mustRefuse(t, create(e, lumenGatewayBody(map[string]any{"tier": "50GBPS"}), code), handlers.RefusalConfirmStale, "changed since the preview")
	})
	t.Run("default billing account changed", func(t *testing.T) {
		e := newLumenGatewayEnv(t)
		code := previewCode(t, create(e, lumenGatewayBody(nil), ""))
		e.setBAN("BAN-OTHER")
		mustRefuse(t, create(e, lumenGatewayBody(nil), code), handlers.RefusalConfirmStale, "changed since the preview")
	})
	t.Run("other name", func(t *testing.T) {
		e := newLumenGatewayEnv(t)
		code := previewCode(t, create(e, lumenGatewayBody(nil), ""))
		mustRefuse(t, create(e, lumenGatewayBody(map[string]any{"name": "g2"}), code), handlers.RefusalConfirmMismatch, "does not match this request")
	})
	t.Run("expired", func(t *testing.T) {
		e := newLumenGatewayEnv(t)
		code := previewCode(t, create(e, lumenGatewayBody(nil), ""))
		e.now = e.now.Add(confirm.Lifetime + time.Second)
		mustRefuse(t, create(e, lumenGatewayBody(nil), code), handlers.RefusalConfirmExpired, "expired")
	})
	t.Run("delete code", func(t *testing.T) {
		e := newLumenGatewayEnv(t)
		e.portal.put(7, map[string]any{"name": "g1", "tier": "10GBPS", "state": "PROVISIONED", "connectorIds": []any{}})
		code := previewCode(t, e.call("lumen_intelligent_gateway_delete", map[string]any{"id": "7"}))
		mustRefuse(t, create(e, lumenGatewayBody(nil), code), handlers.RefusalConfirmMismatch, "does not match this request")
	})
	t.Run("bad tier", func(t *testing.T) {
		e := newLumenGatewayEnv(t)
		mustRefuse(t, create(e, lumenGatewayBody(map[string]any{"tier": "1GBPS"}), ""), "invalid_arguments", "tier must be one of")
	})
}

// A lost create response is reported as unknown after one POST: no resend, no lookup.
func TestLumenGateway_CreateLost(t *testing.T) {
	for name, f := range map[string]fault{
		"timeout": {kind: faultHang},
		"reset":   {kind: faultReset},
		"429":     {status: 429, header: map[string]string{"Retry-After": "0"}, body: `{"code":"AK000429","message":"slow down"}`},
		"502":     {status: 502, body: `bad gateway`},
	} {
		t.Run(name, func(t *testing.T) {
			e := newLumenGatewayEnv(t)
			e.setPipeline(handlers.WithWriteTimeout(500 * time.Millisecond))
			code := previewCode(t, e.call("lumen_intelligent_gateway_create", map[string]any{"body": lumenGatewayBody(nil)}))
			e.portal.fail("POST", e.portal.base(), f)
			r := e.call("lumen_intelligent_gateway_create", map[string]any{"body": lumenGatewayBody(nil), "confirmCode": code})
			if e.portal.count("POST") != 1 {
				t.Fatalf("%d POSTs", e.portal.count("POST"))
			}
			if name == "429" {
				// A 429 answer is a refusal before the order: nothing was created.
				if !r.IsError {
					t.Fatalf("429: %+v", r)
				}
				return
			}
			mustRefuse(t, r, "outcome_unknown", `Do not create it again. Read it with lumen_intelligent_gateway_get_by_name and name "g1" first`)
			mustRefuse(t, r, "outcome_unknown", "If no gateway of that name is listed, the order may still be going through: wait, look the name up again, and do not send the create again until a later lookup or the portal confirms it is absent.")
		})
	}
}

func TestLumenGateway_UpdateDelete(t *testing.T) {
	e := newLumenGatewayEnv(t)
	e.portal.put(7, map[string]any{"name": "g1", "tier": "10GBPS", "description": "d", "billingAccountNumber": "BAN-1",
		"nativeId": "lig-1", "state": "PROVISIONED", "external": false, "connectorIds": []any{}})
	mustRefuse(t, e.call("lumen_intelligent_gateway_update", map[string]any{"id": "7", "patch": map[string]any{"billingAccountNumber": "BAN-2"}}),
		"invalid_arguments", "billingAccountNumber")
	mustRefuse(t, e.call("lumen_intelligent_gateway_update", map[string]any{"id": "7", "patch": map[string]any{"name": "g2"}}),
		"invalid_arguments", "name")
	if e.portal.count("PUT") != 0 {
		t.Fatal("refused update sent a PUT")
	}
	mustOK(t, e.call("lumen_intelligent_gateway_update", map[string]any{"id": "7", "patch": map[string]any{"tier": "50GBPS"}}))
	if got := sentBody(t, e.writeEnv, "PUT"); got["tier"] != "50GBPS" || got["billingAccountNumber"] != "BAN-1" || got["nativeId"] != nil || got["state"] != nil {
		t.Fatalf("PUT body = %v", got)
	}

	r := e.call("lumen_intelligent_gateway_delete", map[string]any{"id": "7"})
	code := previewCode(t, r)
	if !strings.Contains(r.Text, "asks Lumen to delete the gateway at once") {
		t.Fatalf("delete preview:\n%s", r.Text)
	}
	mustOK(t, e.call("lumen_intelligent_gateway_delete", map[string]any{"id": "7", "confirmCode": code}))
	if e.portal.count("DELETE") != 1 {
		t.Fatal("no DELETE")
	}

	e.portal.put(8, map[string]any{"name": "g8", "tier": "10GBPS", "state": "PROVISIONED", "connectorIds": []any{51, 52}})
	r = e.call("lumen_intelligent_gateway_delete", map[string]any{"id": "8"})
	if !strings.Contains(r.Text, "Lumen Intelligent Gateway connectors with ids 51, 52") {
		t.Fatalf("in-use preview:\n%s", r.Text)
	}
}

func TestLumenGateway_NotFound(t *testing.T) {
	e := newLumenGatewayEnv(t)
	for _, c := range []struct {
		tool string
		args map[string]any
	}{
		{"lumen_intelligent_gateway_update", map[string]any{"id": "404", "patch": map[string]any{"tier": "50GBPS"}}},
		{"lumen_intelligent_gateway_delete", map[string]any{"id": "404"}},
	} {
		if r := e.call(c.tool, c.args); !r.IsError || r.Code != "not_found" {
			t.Fatalf("%s: %+v", c.tool, r)
		}
	}
	if e.portal.count("PUT")+e.portal.count("DELETE") != 0 {
		t.Fatal("write sent for a missing gateway")
	}
}
