package registry

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	ak "github.com/alkiranet/client-go/tenant"
	"github.com/alkiranet/mcp-alkira/handlers"
	"github.com/alkiranet/mcp-alkira/internal/confirm"
	"github.com/alkiranet/mcp-alkira/tools"
	"github.com/alkiranet/mcp-alkira/writes"
	"github.com/hashicorp/go-retryablehttp"
	"github.com/mark3labs/mcp-go/server"
)

func init() {
	for _, r := range managementReads {
		wantToolNames = append(wantToolNames, r.name+"_get_all", r.name+"_get_by_id")
		if r.name != "ip_reservation" && r.name != "health_probe" {
			wantToolNames = append(wantToolNames, r.name+"_get_by_name")
		}
	}
	slices.Sort(wantToolNames)
	rows := map[string]string{
		scCRUD:              "TestManagement_CRUD",
		scExternalDelete:    "TestManagement_NotFound TestManagement_CRUD",
		scRetryOn429:        "TestWrite_ErrorMapping; CG-W5 (client-go)",
		scImportNonexistent: "TestManagement_NotFound",
		scWaveCoalescing:    "MA-W13 (ST-03)",
		scRequestFailed:     "MA-W18 (ST-03); TestManagement_InvalidArgumentsSendNothing",
		scPreflightBlocked:  "TestManagement_Refusals; MA-W13 (ST-03)",
		scMissingRequestID:  "MA-W12 (ST-03)",
		scTimeoutPartial:    "TestWrite_Outcomes; MA-W18 (ST-03)",
		scSoftDeleteOff:     "TestManagement_Refusals TestManagement_CRUD",
	}
	for _, s := range mgmtSpecs {
		scenarioRows[s.name] = maps.Clone(rows)
	}
}

const (
	mgmtUUID  = "0b9e3c4a-5d6f-4a1b-9c2d-3e4f5a6b7c8d"
	mgmtUUID2 = "4f5c9e0a-1b2c-4d3e-8f4a-5b6c7d8e9f0a"
)

// mgmtSpec is one management family under test.
type mgmtSpec struct {
	name, path, id string
	paged          bool // GET list answers a Paginated body
	flags          []string
	stored         map[string]any
	create         map[string]any
	readOnly       []string
	patchField     string // a string field the update sets
	notFound       mgmtFault
	inUse          mgmtFault
	inUseText      string
	deleted        mgmtFault // answer of a DELETE that succeeded, when not 200 with the object
	provisioned    bool
}

type mgmtFault struct {
	status int
	body   string
}

var mgmtSpecs = []mgmtSpec{
	{name: "user_group", path: "/api/user-groups", id: mgmtUUID, patchField: "description",
		stored:   map[string]any{"name": "ug-1", "description": "one", "tenantId": 3, "refCount": 0, "userCount": 2, "zeroTrustAccessProfileIds": []any{}},
		create:   map[string]any{"name": "ug-1", "description": "one"},
		readOnly: []string{"tenantId", "refCount", "userCount", "zeroTrustAccessProfileIds"},
		notFound: mgmtFault{400, `{"code":"AK000001","message":"Validation failed","errors":[{"field":"userGroup","code":"constraint.notexist","message":"Could not find userGroup"}]}`},
		inUse:    mgmtFault{500, `{"code":"AK000001","message":"USER_GROUP with id x is still referred externally"}`}, inUseText: "still referred externally"},
	{name: "zta_constraint", path: "/api/zero-trust-access-constraints", id: mgmtUUID, paged: true, flags: []string{"ZTNA-PHASE-1"}, patchField: "description",
		stored: map[string]any{"name": "zc-1", "description": "one", "category": "DEVICE", "version": "v1", "type": "USER_DEFINED", "docState": "ADDED",
			"conditions": []any{map[string]any{"id": "c1", "operator": "EQ", "values": []any{"x"}, "attributeDefinition": map[string]any{"name": "os", "category": "DEVICE", "order": 1}}}},
		create: map[string]any{"name": "zc-1", "category": "DEVICE",
			"conditions": []any{map[string]any{"operator": "EQ", "values": []any{"x"}, "attributeDefinition": map[string]any{"name": "os", "category": "DEVICE"}}}},
		readOnly: []string{"version", "type", "docState"},
		notFound: mgmtFault{400, `{"code":"AK000001","message":"Validation failed","errors":[{"field":"id","code":"constraint.notexist","message":"Constraint not found"}]}`},
		inUse:    mgmtFault{409, `{"code":"AK000001","message":"Constraint 'zc-1' cannot be deleted because it is in use by '1' profiles: [p]"}`}, inUseText: "in use by"},
	{name: "ip_reservation", path: "/api/tenantnetworks/7/ip-reservations", id: mgmtUUID, paged: true, flags: []string{"ADVANCED-IPSEC-CONNECTOR"}, patchField: "name",
		stored: map[string]any{"name": "ipr-1", "type": "OVERLAY", "prefixType": "APIPA", "prefix": "169.254.10.0/32", "prefixLen": 32, "cxp": "USEAST-AZURE-1",
			"scaleGroupId": "s1", "segment": "seg", "segmentId": 3, "customerEndIp": "169.254.10.0", "state": "SUCCESS", "docState": "ADDED", "referenceCount": 0},
		create:   map[string]any{"name": "ipr-1", "type": "OVERLAY", "prefixType": "APIPA", "prefixLen": 32, "cxp": "USEAST-AZURE-1", "scaleGroupId": "s1", "segment": "seg"},
		readOnly: []string{"segmentId", "customerEndIp", "state", "docState", "referenceCount"},
		// resource-manager bodies carry no code.
		notFound: mgmtFault{404, `{"message":"IPReservation with id x not found"}`},
		inUse:    mgmtFault{403, `{"message":"IPReservation with id x is in use and cannot be deleted, please de-provision pending deleted connector if any."}`}, inUseText: "is in use and cannot be deleted",
		deleted: mgmtFault{500, `{"code":"AK000000","message":"Internal Server Error"}`}},
	{name: "group_direct_inter_connector", path: "/api/tenantnetworks/7/inter-connector-communication-groups", id: "7", paged: true,
		flags: []string{"DIRECT-INTER-VPC-COMM-GROUP"}, patchField: "description", provisioned: true,
		stored: map[string]any{"name": "icc-1", "description": "one", "segment": "seg", "segmentId": 3, "connectorType": "AWS_VPC", "cxp": "USEAST-AWS-1",
			"connectorProviderRegion": "us-east-1", "connectors": []any{11}, "updatedAt": 1},
		create:    map[string]any{"name": "icc-1", "segment": "seg", "connectorType": "AWS_VPC", "cxp": "USEAST-AWS-1", "connectorProviderRegion": "us-east-1"},
		readOnly:  []string{"segmentId", "connectors", "updatedAt"},
		notFound:  mgmtFault{404, `{"code":"AK000003","message":"InterConnectorCommunicationGroup not found"}`},
		inUse:     mgmtFault{400, `{"code":"AK000001","message":"Validation failed","errors":[{"field":"id","code":"group.00000011","message":"inter-communication-group icc-1 is associated with connector(s) [11]"}]}`},
		inUseText: "is associated with connector"},
	{name: "flow_collector", path: "/api/tenantnetworks/7/flow-collectors", id: "7", paged: true, patchField: "name", provisioned: true,
		stored: map[string]any{"name": "fc-1", "collectorType": "GENERIC", "destinationIp": "198.51.100.20", "destinationPort": 2055, "transportProtocol": "UDP",
			"exportType": "IPFIX", "flowRecordTemplateId": 1, "cxps": []any{"USEAST-AZURE-1"}, "enabled": true, "internalName": "fc-7", "state": "PENDING",
			"previousState": "PENDING", "docState": "ADDED", "routeTag": 12},
		create:   map[string]any{"name": "fc-1", "destinationIp": "198.51.100.20", "destinationPort": 2055, "cxps": []any{"USEAST-AZURE-1"}, "enabled": true},
		readOnly: []string{"internalName", "state", "previousState", "docState", "routeTag"},
		notFound: mgmtFault{404, `{"code":"AK000003","message":"Flow collector with id 404 not found"}`},
		inUse:    mgmtFault{400, `{"code":"AK000002","message":"Flow collector 'fc-1' is being used in a policy or a rule. Please remove it from policy first to delete this."}`}, inUseText: "is being used in a policy or a rule"},
	{name: "health_probe", path: "/api/tenantnetworks/7/probes", id: mgmtUUID, paged: true, patchField: "description",
		stored: map[string]any{"name": "pr-1", "description": "one", "type": "HTTP", "enabled": true, "networkEntity": map[string]any{"id": "42", "type": "INTERNET_APPLICATION"},
			"parameters":       map[string]any{"uri": "http://app.example.com/health", "headers": map[string]any{"Authorization": "stored-token"}},
			"failureThreshold": 3, "successThreshold": 1, "periodSeconds": 60, "timeoutSeconds": 60, "internalName": "probe-1", "lastUpdated": 1},
		create:   map[string]any{"name": "pr-1", "type": "TCP", "enabled": true, "parameters": map[string]any{"port": 443}, "networkEntity": map[string]any{"id": "42", "type": "INTERNET_APPLICATION"}},
		readOnly: []string{"internalName", "lastUpdated"},
		notFound: mgmtFault{200, ""}},
	{name: "policy_inter_cxp_route", path: "/api/tenantnetworks/7/intercxp-route-policies", id: "7", paged: true, patchField: "description", provisioned: true,
		stored: map[string]any{"name": "icx-1", "description": "one", "segment": "seg", "sourceCxps": []any{"USEAST-AZURE-1"}, "destCxps": []any{"USWEST-AZURE-1"},
			"direction": "OUTBOUND", "enabled": true, "rules": []any{map[string]any{"sequenceNo": 1000, "name": "r1", "match": map[string]any{"all": true}, "action": "ALLOW"}},
			"state": "PENDING", "previousState": "PENDING", "docState": "ADDED"},
		create: map[string]any{"name": "icx-1", "segment": "seg", "sourceCxps": []any{"USEAST-AZURE-1"}, "destCxps": []any{"USWEST-AZURE-1"}, "enabled": true,
			"rules": []any{map[string]any{"name": "r1", "match": map[string]any{"all": true}, "action": "ALLOW"}}},
		readOnly: []string{"state", "previousState", "docState"},
		notFound: mgmtFault{404, `{"code":"AK000003","message":"inter-cxp route policy with id 404 not found"}`}},
	{name: "azure_vnm", path: "/api/tenantnetworks/7/azure-virtual-network-managers", id: "7", paged: true, patchField: "description",
		stored: map[string]any{"name": "avnm-1", "description": "one", "cxp": "USEAST-AZURE-1", "region": "eastus", "subscriptionId": "0a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d",
			"resourceGroup": "rg-1", "credentialId": "1b2c3d4e-5f6a-4b7c-8d9e-0f1a2b3c4d5e", "subscriptionsInScope": []any{"0a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d"},
			"avnmState": "ACTIVE", "avnmId": "/subscriptions/x"},
		create: map[string]any{"name": "avnm-1", "cxp": "USEAST-AZURE-1", "region": "eastus", "subscriptionId": "0a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d", "resourceGroup": "rg-1",
			"credentialId": "1b2c3d4e-5f6a-4b7c-8d9e-0f1a2b3c4d5e", "subscriptionsInScope": []any{"0a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d"}},
		readOnly: []string{"avnmState", "avnmId"},
		notFound: mgmtFault{404, `{"code":"AK000003","message":"Could not find network entity"}`},
		inUse:    mgmtFault{403, `{"code":"AK000001","message":"Cannot delete Azure Virtual Network Manager 'avnm-1' as it is being referred to by [g]"}`}, inUseText: "being referred"},
}

// mgmtPortal is a stateful fake of one management collection with string ids.
type mgmtPortal struct {
	host    string
	t       *testing.T
	s       mgmtSpec
	mu      sync.Mutex
	objects map[string]map[string]any
	reqs    []journalEntry
	faults  map[string]mgmtFault // "METHOD" -> answer of the next such write
	srv     *httptest.Server
}

func newMgmtPortal(t *testing.T, s mgmtSpec) *mgmtPortal {
	p := &mgmtPortal{host: uniqueHost(), t: t, s: s, objects: map[string]map[string]any{}, faults: map[string]mgmtFault{}}
	p.srv = httptest.NewServer(http.HandlerFunc(p.serve))
	t.Cleanup(p.srv.Close)
	return p
}

func (p *mgmtPortal) put(id string, obj map[string]any) {
	p.mu.Lock()
	defer p.mu.Unlock()
	o := jsonRoundTrip(obj)
	o["id"] = idValue(id)
	p.objects[id] = o
}

func idValue(id string) any {
	if strings.Contains(id, "-") {
		return id
	}
	return json.Number(id)
}

func (p *mgmtPortal) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	p.mu.Lock()
	defer p.mu.Unlock()
	if r.URL.Path == "/api/tenantenabledfeatures" {
		f, _ := json.Marshal(append([]string{}, p.s.flags...))
		w.Write(f)
		return
	}
	p.reqs = append(p.reqs, journalEntry{r.Method, r.URL.Path, r.URL.RawQuery, string(body)})
	answer := func(status int, v any) {
		w.WriteHeader(status)
		if s, ok := v.(string); ok {
			io.WriteString(w, s)
			return
		}
		json.NewEncoder(w).Encode(v)
	}
	if f, ok := p.faults[r.Method]; ok && r.Method != "GET" {
		delete(p.faults, r.Method)
		answer(f.status, f.body)
		return
	}
	id := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, p.s.path), "/")
	switch {
	case r.Method == "GET" && id == "":
		rows := []any{}
		for _, o := range p.objects {
			rows = append(rows, o)
		}
		if p.s.paged {
			answer(200, map[string]any{"data": rows, "pagination": map[string]any{"offset": 0, "limit": 100, "hits": len(rows)}})
			return
		}
		answer(200, rows)
	case r.Method == "GET":
		if o, ok := p.objects[id]; ok {
			answer(200, o)
			return
		}
		answer(p.s.notFound.status, p.s.notFound.body)
	case r.Method == "POST":
		var o map[string]any
		json.Unmarshal(body, &o)
		nid := "101"
		if strings.Contains(p.s.id, "-") {
			nid = mgmtUUID2
		}
		o["id"] = idValue(nid)
		p.objects[nid] = o
		answer(201, o)
	case r.Method == "PUT":
		if _, ok := p.objects[id]; !ok {
			answer(p.s.notFound.status, p.s.notFound.body)
			return
		}
		// The backend keeps the server-owned fields the PUT leaves out.
		o := maps.Clone(p.objects[id])
		var in map[string]any
		json.Unmarshal(body, &in)
		maps.Copy(o, in)
		p.objects[id] = o
		answer(200, o)
	case r.Method == "DELETE":
		o := p.objects[id]
		delete(p.objects, id)
		if p.s.deleted.status != 0 {
			answer(p.s.deleted.status, p.s.deleted.body)
			return
		}
		answer(200, o)
	}
}

func (p *mgmtPortal) requests() []journalEntry {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.reqs)
}

func (p *mgmtPortal) sent(method string) map[string]any {
	for _, r := range p.requests() {
		if r.Method == method {
			var m map[string]any
			json.Unmarshal([]byte(r.Body), &m)
			return m
		}
	}
	p.t.Fatalf("no %s in %+v", method, p.requests())
	return nil
}

func (p *mgmtPortal) client() *ak.AlkiraClient {
	hc := retryablehttp.NewClient()
	hc.RetryMax = 0
	hc.Logger = nil
	return &ak.AlkiraClient{Client: hc, URI: p.srv.URL + "/api", HostHeader: p.host, TenantNetworkId: "7", Authorization: "api-key test"}
}

type mgmtEnv struct {
	t      *testing.T
	portal *mgmtPortal
	srv    *server.MCPServer
}

// mgmtKey signs the delete codes of every mgmtEnv.
var mgmtKey = confirm.RandomKey()

// newMgmtEnv serves the read and write tools of every family against the
// fake of s.
func newMgmtEnv(t *testing.T, s mgmtSpec) *mgmtEnv {
	t.Helper()
	return newMgmtEnvAt(t, s, uniqueHost())
}

func newMgmtEnvAt(t *testing.T, s mgmtSpec, host string) *mgmtEnv {
	t.Helper()
	e := &mgmtEnv{t: t, portal: newMgmtPortal(t, s)}
	e.portal.host = host
	p := newPipeline(t, handlers.WithConfirmKey(mgmtKey))
	e.srv = server.NewMCPServer("mcp-alkira", "test")
	get := providerFor(e.portal.client())
	for _, f := range writeFamilies {
		if f.Name == s.name {
			f.register(e.srv, get, p)
		}
	}
	for _, r := range managementReads {
		if r.name == s.name {
			e.srv.AddTool(tools.ManagementGetAll(r.name, r.plural, r.note, r.read.Paged), perCall(get, handlers.ManagementGetAll(r.read)))
			e.srv.AddTool(tools.ManagementGetById(r.name, r.noun, r.idForm), perCall(get, handlers.ManagementGetById(r.read)))
		}
	}
	return e
}

func (e *mgmtEnv) call(name string, args map[string]any) writeResult {
	e.t.Helper()
	return callWrite(e.t, e.srv, name, args)
}

func (s mgmtSpec) writes(e *mgmtEnv) int {
	n := 0
	for _, r := range e.portal.requests() {
		if r.Method != "GET" {
			n++
		}
	}
	return n
}

// MA-W1, MA-W4: create, read, update and two-step delete of every family,
// against its own path, with read-only fields left out of the PUT.
func TestManagement_CRUD(t *testing.T) {
	for _, s := range mgmtSpecs {
		t.Run(s.name, func(t *testing.T) {
			e := newMgmtEnv(t, s)
			args := map[string]any{"body": s.create}
			if s.name == "azure_vnm" { // a two-step create
				args["confirmCode"] = previewCode(t, e.call(s.name+"_create", args))
			}
			r := e.call(s.name+"_create", args)
			mustOK(t, r)
			if !strings.Contains(r.Text, "Created ") || strings.Contains(r.Text, "Pending:") == !s.provisioned {
				t.Fatalf("create text:\n%s", r.Text)
			}
			checkWriteKind(t, s, r.Text)
			post := e.portal.sent("POST")
			for k, v := range jsonRoundTrip(s.create) {
				if !reflect.DeepEqual(post[k], v) {
					t.Fatalf("POST %s = %v, want %v", k, post[k], v)
				}
			}
			e.portal.put(s.id, s.stored)
			r = e.call(s.name+"_update", map[string]any{"id": s.id, "patch": map[string]any{s.patchField: "x2"}})
			mustOK(t, r)
			checkWriteKind(t, s, r.Text)
			put := e.portal.sent("PUT")
			if put[s.patchField] != "x2" {
				t.Fatalf("PUT body %v", put)
			}
			for _, ro := range append([]string{"id"}, s.readOnly...) {
				if _, ok := put[ro]; ok {
					t.Fatalf("read-only %s resent: %v", ro, put)
				}
			}
			got := e.call(s.name+"_get_by_id", map[string]any{"id": s.id})
			mustOK(t, got)
			all := e.call(s.name+"_get_all", map[string]any{})
			mustOK(t, all)
			if !strings.Contains(all.Text, "x2") {
				t.Fatalf("get_all: %s", all.Text)
			}
			preview := e.call(s.name+"_delete", map[string]any{"id": s.id})
			code := previewCode(t, preview)
			if !s.provisioned && !strings.Contains(preview.Text, "this family is not provisioned") {
				t.Fatalf("preview of a family applied at once:\n%s", preview.Text)
			}
			r = e.call(s.name+"_delete", map[string]any{"id": s.id, "confirmCode": code})
			mustOK(t, r)
			if !s.provisioned {
				checkWriteKind(t, s, r.Text)
			}
			if marked := strings.Contains(r.Text, "the next provision releases it"); marked != (s.name == "ip_reservation") {
				t.Errorf("delete text:\n%s", r.Text)
			}
			var del []journalEntry
			for _, r := range e.portal.requests() {
				if r.Method != "GET" && r.Path != s.path && r.Path != s.path+"/"+s.id {
					t.Fatalf("write outside the family path: %+v", r)
				}
				if r.Method == "DELETE" {
					del = append(del, r)
				}
			}
			if len(del) != 1 {
				t.Fatalf("DELETE requests %+v", del)
			}
		})
	}
}

// checkWriteKind checks that a write result names the kind of a family's
// writes: staged, live in Azure for the virtual network manager, internal
// for the others (MA-P.6).
func checkWriteKind(t *testing.T, s mgmtSpec, text string) {
	t.Helper()
	switch {
	case s.provisioned:
		if !strings.Contains(text, "Pending:") || writeKind(text) != "" {
			t.Errorf("want a staged write:\n%s", text)
		}
	case s.name == "azure_vnm":
		wantKind(t, text, "Azure")
	default:
		wantKind(t, text, "internal")
	}
}

// wantKind checks that a write result says the write was applied at once
// inside Alkira ("internal") or took effect at once in an external system.
func wantKind(t *testing.T, text, kind string) {
	t.Helper()
	result, _, _ := strings.Cut(text, "\n") // the object below it can carry a state PENDING
	if got := writeKind(result); got != kind || strings.Contains(strings.ToUpper(result), "PENDING") {
		t.Errorf("write kind %q, want %q:\n%s", got, kind, text)
	}
}

var liveKind = regexp.MustCompile(`It took effect in (\w+) at once, with no provision step\.`)

func writeKind(text string) string {
	if m := liveKind.FindStringSubmatch(text); m != nil {
		return m[1]
	}
	if strings.Contains(text, "It was applied at once inside Alkira, with no provision step.") {
		return "internal"
	}
	return ""
}

// MA-W9: a missing id answers not_found on update and delete, with no write.
func TestManagement_NotFound(t *testing.T) {
	for _, s := range mgmtSpecs {
		t.Run(s.name, func(t *testing.T) {
			e := newMgmtEnv(t, s)
			mustRefuse(t, e.call(s.name+"_update", map[string]any{"id": s.id, "patch": map[string]any{s.patchField: "x"}}), "not_found", "not found")
			mustRefuse(t, e.call(s.name+"_delete", map[string]any{"id": s.id}), "not_found", "not found")
			if n := s.writes(e); n != 0 {
				t.Fatalf("%d writes", n)
			}
		})
	}
}

// MA-W10: the backend's in-use refusal of a confirmed delete reads as in_use.
func TestManagement_InUse(t *testing.T) {
	for _, s := range mgmtSpecs {
		if s.inUse.status == 0 {
			continue
		}
		t.Run(s.name, func(t *testing.T) {
			e := newMgmtEnv(t, s)
			e.portal.put(s.id, s.stored)
			code := previewCode(t, e.call(s.name+"_delete", map[string]any{"id": s.id}))
			e.portal.faults["DELETE"] = s.inUse
			mustRefuse(t, e.call(s.name+"_delete", map[string]any{"id": s.id, "confirmCode": code}), "in_use", s.inUseText)
		})
	}
}

// MA-W2: ids of the wrong form and cross-field errors are refused with no request.
func TestManagement_InvalidArgumentsSendNothing(t *testing.T) {
	cases := []struct {
		family, tool string
		args         map[string]any
		want         string
	}{
		{"user_group", "_update", map[string]any{"id": "7", "patch": map[string]any{"description": "x"}}, "id must be a UUID"},
		{"health_probe", "_delete", map[string]any{"id": "7"}, "id must be a UUID"},
		{"flow_collector", "_update", map[string]any{"id": mgmtUUID, "patch": map[string]any{"name": "x"}}, "id must be a string of digits"},
		{"user_group", "_create", map[string]any{"body": map[string]any{"name": "a", "zeroTrustAccessProfileIds": []any{}}}, "read-only"},
		{"health_probe", "_create", map[string]any{"body": withFields(mgmtSpecs[5].create, map[string]any{"parameters": map[string]any{"port": 443, "headers": map[string]any{"a": "b"}}})}, "headers"},
		{"flow_collector", "_create", map[string]any{"body": withFields(mgmtSpecs[4].create, map[string]any{"destinationFqdn": "a.example.com"})}, "exclusive"},
		{"ip_reservation", "_create", map[string]any{"body": withFields(mgmtSpecs[2].create, map[string]any{"type": "PUBLIC"})}, "type"},
		{"policy_inter_cxp_route", "_create", map[string]any{"body": withFields(mgmtSpecs[6].create, map[string]any{"destCxps": []any{"USEAST-AZURE-1"}})}, "source CXP"},
		{"azure_vnm", "_create", map[string]any{"body": withFields(mgmtSpecs[7].create, map[string]any{"name": "a b"})}, "name"},
		{"zta_constraint", "_create", map[string]any{"body": withFields(mgmtSpecs[1].create, map[string]any{"category": "NETWORK"})}, "must equal category"},
	}
	for _, c := range cases {
		t.Run(c.family+c.tool+"/"+c.want, func(t *testing.T) {
			s := mgmtSpecByName(c.family)
			e := newMgmtEnv(t, s)
			e.portal.put(s.id, s.stored)
			mustRefuse(t, e.call(c.family+c.tool, c.args), "invalid_arguments", c.want)
			if n := s.writes(e); n != 0 {
				t.Fatalf("%d writes", n)
			}
		})
	}
}

// State and immutability refusals send no write.
func TestManagement_Refusals(t *testing.T) {
	for _, c := range []struct {
		family string
		stored map[string]any
		patch  map[string]any
		code   string
		want   string
	}{
		{"azure_vnm", map[string]any{"avnmState": "DELETING"}, map[string]any{"description": "x"}, "update_refused", "DELETING"},
		{"azure_vnm", nil, map[string]any{"credentialId": "2c3d4e5f-6a7b-4c8d-9e0f-1a2b3c4d5e6f"}, "invalid_arguments", "credentialId cannot be changed"},
		{"flow_collector", map[string]any{"state": "IN_PROGRESS"}, map[string]any{"name": "x"}, "state_refused", "IN_PROGRESS"},
		{"flow_collector", map[string]any{"docState": "MARKED_FOR_DELETION"}, map[string]any{"name": "x"}, "state_refused", "marked for deletion"},
		{"ip_reservation", nil, map[string]any{"cxp": "other"}, "invalid_arguments", "cxp cannot be changed"},
		{"policy_inter_cxp_route", nil, map[string]any{"segment": "other"}, "invalid_arguments", "segment cannot be changed"},
		{"health_probe", nil, map[string]any{"networkEntity": map[string]any{"id": "43", "type": "INTERNET_APPLICATION"}}, "invalid_arguments", "networkEntity cannot be changed"},
	} {
		t.Run(c.family+"/"+c.want, func(t *testing.T) {
			s := mgmtSpecByName(c.family)
			e := newMgmtEnv(t, s)
			e.portal.put(s.id, withFields(s.stored, c.stored))
			mustRefuse(t, e.call(c.family+"_update", map[string]any{"id": s.id, "patch": c.patch}), c.code, c.want)
			if n := s.writes(e); n != 0 {
				t.Fatalf("%d writes", n)
			}
		})
	}
}

// Q-N12: probe HTTP headers can carry credentials; no schema takes them,
// every output masks them and an update resends the stored map.
func TestManagement_ProbeHeadersMasked(t *testing.T) {
	s := mgmtSpecByName("health_probe")
	e := newMgmtEnv(t, s)
	for name, schema := range toolSchemas(t, e.srv) {
		if b, _ := json.Marshal(schema.Schema); strings.Contains(string(b), `"headers"`) {
			t.Errorf("%s schema names headers: %s", name, b)
		}
	}
	e.portal.put(s.id, s.stored)
	for _, r := range []writeResult{
		e.call("health_probe_get_by_id", map[string]any{"id": s.id}),
		e.call("health_probe_get_all", map[string]any{}),
		e.call("health_probe_update", map[string]any{"id": s.id, "patch": map[string]any{"description": "x"}}),
		e.call("health_probe_delete", map[string]any{"id": s.id}),
	} {
		mustOK(t, r)
		if strings.Contains(r.Text, "stored-token") {
			t.Fatalf("headers not masked:\n%s", r.Text)
		}
	}
	put := e.portal.sent("PUT")
	if h := put["parameters"].(map[string]any)["headers"].(map[string]any)["Authorization"]; h != "stored-token" {
		t.Fatalf("PUT headers %v", h)
	}
}

// HP-1, HP-2: the password of a probe URL is masked in read output, the
// write echo, the delete preview, the pre-change object and error text; the
// POST and the PUT carry the full URL.
func TestManagement_ProbeURLPasswordMasked(t *testing.T) {
	const (
		storedURI = "https://probe-user:St0red%40pw@app.example.com:8443/health"
		storedPW  = "St0red"
		newURI    = "https://probe-user:N3w-p%24ss!@app.example.com:8443/health"
		newPW     = "N3w-p"
		masked    = "https://probe-user:****@app.example.com:8443/health"
	)
	s := mgmtSpecByName("health_probe")
	stored := withFields(s.stored, map[string]any{"parameters": map[string]any{"uri": storedURI}})
	clean := func(t *testing.T, r writeResult, ok bool) {
		t.Helper()
		if r.IsError == ok {
			t.Fatalf("IsError %v:\n%s", r.IsError, r.Text)
		}
		for _, pw := range []string{storedPW, newPW} {
			if strings.Contains(r.Text, pw) || strings.Contains(r.Refusal, pw) {
				t.Fatalf("password %s in output:\n%s", pw, r.Text)
			}
		}
		if !strings.Contains(r.Text, masked) {
			t.Fatalf("no masked URL in output:\n%s", r.Text)
		}
	}

	t.Run("read", func(t *testing.T) {
		e := newMgmtEnv(t, s)
		e.portal.put(s.id, stored)
		clean(t, e.call("health_probe_get_by_id", map[string]any{"id": s.id}), true)
		clean(t, e.call("health_probe_get_all", map[string]any{}), true)
	})

	t.Run("create", func(t *testing.T) {
		e := newMgmtEnv(t, s)
		body := withFields(s.create, map[string]any{"type": "HTTP", "parameters": map[string]any{"uri": newURI}})
		r := e.call("health_probe_create", map[string]any{"body": body})
		clean(t, r, true)
		if got := e.portal.sent("POST")["parameters"].(map[string]any)["uri"]; got != newURI {
			t.Fatalf("POST uri %v", got)
		}
	})

	t.Run("update", func(t *testing.T) {
		e := newMgmtEnv(t, s)
		e.portal.put(s.id, stored)
		r := e.call("health_probe_update", map[string]any{"id": s.id, "patch": map[string]any{"parameters": map[string]any{"uri": newURI}}})
		clean(t, r, true)
		if got := e.portal.sent("PUT")["parameters"].(map[string]any)["uri"]; got != newURI {
			t.Fatalf("PUT uri %v", got)
		}
	})

	// The mask copied from tool output would replace the real password.
	for _, uri := range []string{masked, "https://probe-user:%2A%2A%2A%2A@app.example.com:8443/health", "https://probe user:****@app.example.com/health"} {
		t.Run("masked password refused/"+uri, func(t *testing.T) {
			e := newMgmtEnv(t, s)
			e.portal.put(s.id, stored)
			params := map[string]any{"uri": uri}
			mustRefuse(t, e.call("health_probe_update", map[string]any{"id": s.id, "patch": map[string]any{"parameters": params}}), "invalid_arguments", "real password")
			mustRefuse(t, e.call("health_probe_create", map[string]any{"body": withFields(s.create, map[string]any{"type": "HTTP", "parameters": params})}), "invalid_arguments", "real password")
			if reqs := e.portal.requests(); len(reqs) != 0 {
				t.Fatalf("requests sent: %+v", reqs)
			}
		})
	}

	t.Run("update keeps the stored URL", func(t *testing.T) {
		e := newMgmtEnv(t, s)
		e.portal.put(s.id, stored)
		clean(t, e.call("health_probe_update", map[string]any{"id": s.id, "patch": map[string]any{"description": "x"}}), true)
		if got := e.portal.sent("PUT")["parameters"].(map[string]any)["uri"]; got != storedURI {
			t.Fatalf("PUT uri %v", got)
		}
	})

	t.Run("delete", func(t *testing.T) {
		e := newMgmtEnv(t, s)
		e.portal.put(s.id, stored)
		preview := e.call("health_probe_delete", map[string]any{"id": s.id})
		clean(t, preview, true)
		clean(t, e.call("health_probe_delete", map[string]any{"id": s.id, "confirmCode": previewCode(t, preview)}), true)
	})

	// The backend message can quote the URL as sent, its password alone, or
	// the URL escaped inside a JSON string.
	for _, msg := range []string{
		"uri " + storedURI + " is not reachable",
		"uri " + strings.Replace(masked, "****", "St0red@pw", 1) + " is not reachable",
		`bad uri {\"uri\":\"` + storedURI + `\"} at ` + masked,
	} {
		t.Run("error text/"+msg, func(t *testing.T) {
			e := newMgmtEnv(t, s)
			e.portal.put(s.id, stored)
			b, _ := json.Marshal(map[string]any{"code": "AK000001", "message": msg})
			e.portal.faults["PUT"] = mgmtFault{400, string(b)}
			r := e.call("health_probe_update", map[string]any{"id": s.id, "patch": map[string]any{"description": "x"}})
			if r.Code != "backend_error" {
				t.Fatalf("%+v", r)
			}
			clean(t, r, false)
		})
	}

	t.Run("create error text", func(t *testing.T) {
		e := newMgmtEnv(t, s)
		body := withFields(s.create, map[string]any{"type": "HTTP", "parameters": map[string]any{"uri": newURI}})
		b, _ := json.Marshal(map[string]any{"code": "AK000001", "message": "uri " + newURI + " is not one of the application's target ports"})
		e.portal.faults["POST"] = mgmtFault{400, string(b)}
		r := e.call("health_probe_create", map[string]any{"body": body})
		if r.Code != "backend_error" {
			t.Fatalf("%+v", r)
		}
		clean(t, r, false)
	})
}

// UUID families publish a UUID id pattern; numeric families keep digits.
func TestManagement_IDSchema(t *testing.T) {
	for _, s := range mgmtSpecs {
		e := newMgmtEnv(t, s)
		schemas := toolSchemas(t, e.srv)
		id := schemas[s.name+"_update"].Schema["properties"].(map[string]any)["id"].(map[string]any)
		want := "^[0-9]+$"
		if strings.Contains(s.id, "-") {
			want = handlers.UUIDPattern
		}
		if id["pattern"] != want {
			t.Errorf("%s id pattern %v, want %s", s.name, id["pattern"], want)
		}
	}
}

func mgmtSpecByName(name string) mgmtSpec {
	for _, s := range mgmtSpecs {
		if s.name == name {
			return s
		}
	}
	panic(name)
}

// MA-W11: a taken name is refused with no POST.
func TestManagement_DuplicateGuard(t *testing.T) {
	for _, s := range mgmtSpecs {
		if duplicateNamesAllowed[s.name] != "" {
			continue
		}
		t.Run(s.name, func(t *testing.T) {
			e := newMgmtEnv(t, s)
			e.portal.put(s.id, withFields(s.stored, map[string]any{"name": s.create["name"]}))
			args := map[string]any{"body": s.create}
			if s.name == "azure_vnm" { // a two-step create
				args["confirmCode"] = previewCode(t, e.call(s.name+"_create", args))
			}
			mustRefuse(t, e.call(s.name+"_create", args), "duplicate", "already exists (id "+s.id+")")
			if n := s.writes(e); n != 0 {
				t.Fatalf("%d writes", n)
			}
		})
	}
}

// CG-P.4: with the tenant feature off, create, update and both steps of the
// delete are refused with no request.
func TestManagement_FlagOff(t *testing.T) {
	for _, s := range mgmtSpecs {
		if s.flags == nil {
			continue
		}
		t.Run(s.name, func(t *testing.T) {
			e := newMgmtEnv(t, s)
			e.portal.put(s.id, s.stored)
			code := previewCode(t, e.call(s.name+"_delete", map[string]any{"id": s.id}))
			flag := s.flags[0]
			host := e.portal.host
			s.flags = nil
			e = newMgmtEnvAt(t, s, host) // the same tenant, so the code binds it
			e.portal.put(s.id, s.stored)
			for _, r := range []writeResult{
				e.call(s.name+"_create", map[string]any{"body": s.create}),
				e.call(s.name+"_update", map[string]any{"id": s.id, "patch": map[string]any{s.patchField: "x"}}),
				e.call(s.name+"_delete", map[string]any{"id": s.id}),
				e.call(s.name+"_delete", map[string]any{"id": s.id, "confirmCode": code}),
			} {
				mustRefuse(t, r, "not_enabled", "tenant feature "+flag+" is off")
			}
			if reqs := e.portal.requests(); len(reqs) != 0 {
				t.Fatalf("requests sent: %+v", reqs)
			}
		})
	}
}

// AC1: every family whose API filters by name has a get_by_name tool that
// sends the filter.
func TestReads_GetByName(t *testing.T) {
	const net = "/api/tenantnetworks/7/"
	for name, c := range map[string]struct{ arg, path string }{
		"connector_azure_vhub":             {"connectorName", net + "azure-vhub-connectors"},
		"connector_azure_vnet_third_party": {"connectorName", net + "azure-vnet-third-party-connectors"},
		"peering_gateway_cxp":              {"peeringGatewayName", net + "cxp-peering-gateways"},
		"peering_gateway_cxp_attachment":   {"attachmentName", net + "azure-vnet-third-party-connector-attachments"},
		"service_bluecat":                  {"serviceName", net + "bluecat-services"},
		"group_direct_inter_connector":     {"name", net + "inter-connector-communication-groups"},
		"flow_collector":                   {"name", net + "flow-collectors"},
		"policy_inter_cxp_route":           {"name", net + "intercxp-route-policies"},
		"azure_vnm":                        {"name", net + "azure-virtual-network-managers"},
		"user_group":                       {"name", "/api/user-groups"},
	} {
		t.Run(name, func(t *testing.T) {
			client, seen := fakePortal(t, map[string]string{c.path: `[{"id":7,"name":"a b&c"}]`})
			srv := newServer(providerFor(client))
			var res toolResult
			if err := json.Unmarshal(call(t, srv, "tools/call", map[string]any{"name": name + "_get_by_name", "arguments": map[string]any{c.arg: "a b&c"}}), &res); err != nil {
				t.Fatal(err)
			}
			if res.IsError || !strings.Contains(res.Content[0].Text, "a b&c") {
				t.Fatalf("result = %+v", res)
			}
			if q := seen.getQueries(); len(q) != 1 || q[0].Get("name") != "a b&c" {
				t.Fatalf("queries = %v", q)
			}
		})
	}
}

// The constraint API matches its name filter with SQL LIKE and pages with a
// default limit of 10, so the tool reads every page and keeps the exact name.
func TestReads_ZtaConstraintGetByName(t *testing.T) {
	var rows []map[string]any
	for i := range 120 {
		rows = append(rows, map[string]any{"id": i, "name": fmt.Sprintf("other%d", i)})
	}
	rows[3]["name"], rows[110]["name"] = "axb", "a_b"
	var queries []url.Values
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		queries = append(queries, q)
		offset, _ := strconv.Atoi(q.Get("offset"))
		limit, err := strconv.Atoi(q.Get("limit"))
		if err != nil {
			limit = 10
		}
		page := rows[min(offset, len(rows)):min(offset+limit, len(rows))]
		writeJSON(w, 200, map[string]any{"data": page, "pagination": map[string]any{"hits": len(rows)}})
	}))
	t.Cleanup(ts.Close)
	client := (&mgmtPortal{host: uniqueHost(), srv: ts}).client()
	for name, want := range map[string]string{"a_b": `[{"id":110,"name":"a_b"}]`, "a%b": `[]`} {
		queries = nil
		res := callTool(t, newServer(providerFor(client)), "zta_constraint_get_by_name", map[string]any{"name": name})
		if res.IsError || res.Content[0].Text != want {
			t.Errorf("%s: result = %+v, want %s", name, res, want)
		}
		if len(queries) != 2 || queries[0].Has("name") {
			t.Errorf("%s: queries = %v, want two unfiltered pages", name, queries)
		}
	}
}

// The F5 vServer endpoint API refuses paginated=false, which the name filter
// of the read client sends, so the tool matches the name in the whole list.
func TestReads_F5VServerEndpointGetByName(t *testing.T) {
	const path = "/api/tenantnetworks/7/f5-vserver-endpoints"
	client, seen := fakePortal(t, map[string]string{path: `[{"id":1,"name":"ep"},{"id":2,"name":"other"}]`})
	srv := newServer(providerFor(client))
	var res toolResult
	if err := json.Unmarshal(call(t, srv, "tools/call", map[string]any{"name": "service_f5_vserver_endpoint_get_by_name", "arguments": map[string]any{"endpointName": "ep"}}), &res); err != nil {
		t.Fatal(err)
	}
	if res.IsError || res.Content[0].Text != `[{"id":1,"name":"ep"}]` {
		t.Fatalf("result = %+v", res)
	}
	if q := seen.getQueries(); len(q) != 1 || len(q[0]) != 0 {
		t.Fatalf("queries = %v", q)
	}
}

// A reservation that is public or still held by a deployed tunnel is only
// marked for deletion, so neither the preview nor the description says that
// every delete removes it at once.
func TestIPReservation_DeleteText(t *testing.T) {
	s := mgmtSpecByName("ip_reservation")
	e := newMgmtEnv(t, s)
	e.portal.put(s.id, s.stored)
	preview := e.call("ip_reservation_delete", map[string]any{"id": s.id})
	mustOK(t, preview)
	desc := toolSchemas(t, e.srv)["ip_reservation_delete"].Description
	for where, text := range map[string]string{"preview": preview.Text, "description": desc} {
		for _, want := range []string{"unless it is public or a deployed tunnel still holds it", "marked for deletion"} {
			if !strings.Contains(text, want) {
				t.Errorf("%s lacks %q:\n%s", where, want, text)
			}
		}
		for _, wrong := range []string{"removes it at once", "The next provision: no effect.", "takes effect at once; nothing needs provisioning"} {
			if strings.Contains(text, wrong) {
				t.Errorf("%s says %q:\n%s", where, wrong, text)
			}
		}
	}
}

// The name reads of the four SD-WAN edge and Prolexic connectors send the
// name filter, their get_total and the Lumen ones return the total of one
// paged request, and the attachment list sends the gateway filter TPS takes.
func TestReads_Queries(t *testing.T) {
	const net = "/api/tenantnetworks/7/"
	type read struct {
		tool, path string
		args       map[string]any
		query      url.Values
		text       string
	}
	total := url.Values{"paginated": {"true"}, "offset": {"0"}, "limit": {"1"}}
	reads := []read{
		{"lumen_intelligent_gateway_get_total", net + "lumen-intelligent-gateways", map[string]any{}, total, `{"total":17}`},
		{"connector_lumen_intelligent_gateway_get_total", net + "lumen-intelligent-gateway-connectors", map[string]any{}, total, `{"total":17}`},
		{"peering_gateway_cxp_attachment_get_all", net + "azure-vnet-third-party-connector-attachments",
			map[string]any{"peeringGatewayId": "21"}, url.Values{"peeringGatewayId": {"21"}}, "row-1"},
	}
	for name, coll := range map[string]string{
		"connector_juniper_sdwan":   "juniper-sdwan-connectors",
		"connector_meraki_sdwan":    "meraki-sdwan-connectors",
		"connector_prisma_sdwan":    "prisma-sdwan-connectors",
		"connector_akamai_prolexic": "akamai-prolexic-connectors",
	} {
		reads = append(reads,
			read{name + "_get_by_name", net + coll, map[string]any{"connectorName": "a b&c"}, url.Values{"name": {"a b&c"}}, "row-1"},
			read{name + "_get_total", net + coll, map[string]any{}, total, `{"total":17}`})
	}
	for _, r := range reads {
		client, seen := fakePortal(t, map[string]string{r.path: `{"data":[{"name":"row-1"}],"pagination":{"hits":17}}`})
		res := callTool(t, newServer(providerFor(client)), r.tool, r.args)
		if res.IsError || !strings.Contains(res.Content[0].Text, r.text) {
			t.Errorf("%s: %+v, want %s", r.tool, res, r.text)
		}
		q := seen.getQueries()
		if len(q) != 1 {
			t.Errorf("%s: requests %v", r.tool, seen.get())
			continue
		}
		for k, v := range r.query {
			if !slices.Equal(q[0][k], v) {
				t.Errorf("%s: query %v, want %v", r.tool, q[0], r.query)
			}
		}
	}
}

// An update that can need a confirmation step takes no list edits, which
// that step does not cover.
func TestUpdateConfirm_RefusesListEdits(t *testing.T) {
	f := writes.GlobalCidrList
	f.UpdateConfirm = func(_, _ []byte) ([]string, error) { return nil, nil }
	defer func() {
		if r := recover(); r == nil || !strings.Contains(fmt.Sprint(r), "UpdateConfirm does not cover list edits") {
			t.Fatalf("recovered %v", r)
		}
	}()
	writes.Tools(newPipeline(t).Schema(), f)
}
