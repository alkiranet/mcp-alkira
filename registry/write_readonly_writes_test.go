package registry

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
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
	familySpecs = append(familySpecs, tgwGatewaySpec)
	common := func(crud, guard string) map[string]string {
		return map[string]string{
			scCRUD:              crud,
			scExternalDelete:    "TestReadonlyWrites_NotFound",
			scRetryOn429:        "TestWrite_ErrorMapping; CG-W5 (client-go)",
			scImportNonexistent: "TestReadonlyWrites_NotFound",
			scPreflightBlocked:  guard,
		}
	}
	gw := common("TestFamilies_CreateRequestShape TestFamilies_UpdateMerge TestFamilies_DeleteWithCode TestReadonlyWrites_TgwGatewayInUse", "TestReadonlyWrites_GoneStateRefused")
	gw[scExternalDelete] = "TestFamilies_NotFound TestFamilies_DeleteWithCode TestReadonlyWrites_NotFound"
	maps.Copy(scenarioRows, map[string]map[string]string{
		"peering_gateway_aws_tgw":            gw,
		"peering_gateway_aws_tgw_attachment": common("TestReadonlyWrites_TgwAttachmentCRUD", "TestReadonlyWrites_GoneStateRefused"),
		"zta_profile":                        common("TestReadonlyWrites_ZtaProfileCRUD", "TestReadonlyWrites_ZtaProfileUUID"),
	})
}

func tgwGatewayBody(name string) map[string]any {
	return map[string]any{"name": name, "cxp": "USEAST-AWS-1", "awsRegion": "us-east-1", "asn": 64600}
}

// Stored body follows the TPS GET shape (model/TransitGateway.java), without
// state: the shared fake marks a stored row with a state other than PENDING
// for deletion instead of removing it, which TPS does not do for gateways.
var tgwGatewaySpec = familySpec{
	name: "peering_gateway_aws_tgw", noun: "AWS TGW peering gateway", f: family(writes.PeeringGatewayAwsTgw), coll: "aws-tgws",
	notFound: fault{status: 200, body: ""}, flags: []string{"TGW-CONNECTOR"},
	stored: func() map[string]any {
		return map[string]any{"name": "gw7", "description": "seven", "cxp": "USEAST-AWS-1", "awsRegion": "us-east-1", "asn": 64600,
			"awsTgwId": "tgw-0abc", "providerTransitGatewayId": "tgw-0abc", "awsAccountId": "123456789012", "internalName": "tgw-7"}
	},
	create:   tgwGatewayBody,
	readOnly: []string{"state", "awsTgwId", "providerTransitGatewayId", "awsAccountId", "internalName"},
	creates:  []createCase{{[]string{"TGW-CONNECTOR"}, tgwGatewayBody("gw1"), tgwGatewayBody("gw1"), nil}},
	// The update reads the gateway once for its state check.
	updateGets: 2,
	invalid: map[string]toolCase{
		"trailing space": {},
		"leading space":  {"_create", map[string]any{"body": tgwGatewayBody(" a")}, "outside the slug character set"},
		"charset":        {"_create", map[string]any{"body": tgwGatewayBody("a.b")}, "outside the slug character set"},
		"asn range":      {"_create", map[string]any{"body": withFields(tgwGatewayBody("a"), map[string]any{"asn": 65535})}, "asn must be in"},
	},
	inUse: []inUseCase{{fault{status: 400, body: `{"code":"AK000002","message":"AWS-TGW gw7 cannot be deleted until transit gateway attachment(s) [att1] are deleted"}`},
		"cannot be deleted until transit gateway attachment"}},
	previews:      []previewCase{{"", []string{`Delete preview for AWS TGW peering gateway "gw7" (id 7).`}}},
	twoStepCreate: true,
}

func TestReadonlyWrites_TgwGatewayInUse(t *testing.T) {
	e := newFamilyEnv(t, tgwGatewaySpec)
	e.portal.put(7, tgwGatewaySpec.stored())
	code := previewCode(t, e.call("peering_gateway_aws_tgw_delete", map[string]any{"id": "7"}))
	e.portal.fail("DELETE", "/api/tenantnetworks/7/aws-tgws/7", tgwGatewaySpec.inUse[0].f)
	r := e.call("peering_gateway_aws_tgw_delete", map[string]any{"id": "7", "confirmCode": code})
	if !r.IsError || !strings.Contains(r.Text, "transit gateway attachment") {
		t.Fatalf("delete with attachments: %+v", r)
	}
}

// TestReadonlyWrites_GoneStateRefused: an update of a DELETING gateway or
// attachment sends nothing.
func TestReadonlyWrites_GoneStateRefused(t *testing.T) {
	e := newFamilyEnv(t, tgwGatewaySpec)
	gone := tgwGatewaySpec.stored()
	gone["state"] = "DELETING"
	e.portal.put(7, gone)
	r := e.call("peering_gateway_aws_tgw_update", map[string]any{"id": "7", "patch": map[string]any{"description": "x"}})
	mustRefuse(t, r, "update_refused", "is DELETING")
	if e.portal.count("PUT") != 0 {
		t.Fatal("PUT sent for a DELETING gateway")
	}

	a := newAttachmentPortal(t)
	a.objects["9"] = attachmentStored("DELETED")
	r = a.call("peering_gateway_aws_tgw_attachment_update", map[string]any{"id": "9", "patch": map[string]any{"name": "att2"}})
	mustRefuse(t, r, "update_refused", "is DELETED")
	if a.count("PUT") != 0 {
		t.Fatal("PUT sent for a DELETED attachment")
	}
}

// fakeTPS is a minimal fake of one collection whose list answers a plain
// JSON array (TPS /aws-tgw-peering-attachments) or a paged object
// (user-manager), with string ids and a request journal.
type fakeTPS struct {
	client   *ak.AlkiraClient
	t        *testing.T
	base     string
	paged    bool
	mu       sync.Mutex
	objects  map[string]map[string]any
	newID    func(n int) string
	n        int
	journal  []string
	bodies   map[string]string
	faults   map[string]fault
	notFound fault
	flags    []string
	after    func(r *http.Request) // runs once a request is answered
	srv      *httptest.Server
	env      *writeEnv
}

func newFakeTPS(t *testing.T, base string, paged bool, newID func(int) string, notFound fault, flags []string, f writeFamily) *fakeTPS {
	p := &fakeTPS{t: t, base: base, paged: paged, objects: map[string]map[string]any{}, newID: newID, bodies: map[string]string{},
		faults: map[string]fault{}, notFound: notFound, flags: flags}
	p.srv = httptest.NewServer(http.HandlerFunc(p.serve))
	t.Cleanup(p.srv.Close)
	hc := retryablehttp.NewClient()
	hc.RetryMax = 0
	hc.Logger = nil
	client := &ak.AlkiraClient{Client: hc, URI: p.srv.URL + "/api", HostHeader: uniqueHost(), TenantNetworkId: "7", Authorization: "api-key test"}
	p.client = client
	e := &writeEnv{t: t, now: time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC), key: confirm.RandomKey()}
	e.serve = func() *server.MCPServer {
		srv := server.NewMCPServer("mcp-alkira", "test")
		f.register(srv, providerFor(client), e.p)
		return srv
	}
	e.setPipeline()
	p.env = e
	return p
}

func (p *fakeTPS) call(name string, args map[string]any) writeResult {
	p.t.Helper()
	return p.env.call(name, args)
}

func (p *fakeTPS) count(method string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := 0
	for _, j := range p.journal {
		if strings.HasPrefix(j, method+" ") {
			n++
		}
	}
	return n
}

func (p *fakeTPS) serve(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	body, _ := io.ReadAll(r.Body)
	w.Header().Set("Content-Type", "application/json")
	if r.URL.Path == "/api/tenantenabledfeatures" {
		json.NewEncoder(w).Encode(p.flags)
		return
	}
	key := r.Method + " " + r.URL.Path
	p.journal = append(p.journal, key)
	p.bodies[r.Method] = string(body)
	if p.after != nil {
		defer p.after(r)
	}
	if f, ok := p.faults[key]; ok {
		delete(p.faults, key)
		w.WriteHeader(f.status)
		fmt.Fprint(w, f.body)
		return
	}
	id, one := strings.CutPrefix(r.URL.Path, p.base+"/")
	switch {
	case r.URL.Path == p.base && r.Method == "GET":
		rows := []map[string]any{}
		for _, o := range p.objects {
			rows = append(rows, o)
		}
		if p.paged {
			json.NewEncoder(w).Encode(map[string]any{"data": rows, "pagination": map[string]any{"hits": len(rows)}})
			return
		}
		json.NewEncoder(w).Encode(rows)
	case r.URL.Path == p.base && r.Method == "POST":
		var o map[string]any
		json.Unmarshal(body, &o)
		p.n++
		o["id"] = p.newID(p.n)
		p.objects[fmt.Sprint(o["id"])] = o
		w.WriteHeader(201)
		json.NewEncoder(w).Encode(o)
	case one && p.objects[id] == nil:
		w.WriteHeader(p.notFound.status)
		fmt.Fprint(w, p.notFound.body)
	case one && r.Method == "GET":
		json.NewEncoder(w).Encode(p.objects[id])
	case one && r.Method == "PUT":
		var o map[string]any
		json.Unmarshal(body, &o)
		o["id"] = p.objects[id]["id"]
		p.objects[id] = o
		json.NewEncoder(w).Encode(o)
	case one && r.Method == "DELETE":
		delete(p.objects, id)
		w.WriteHeader(200)
	default:
		w.WriteHeader(405)
	}
}

func newAttachmentPortal(t *testing.T) *fakeTPS {
	return newFakeTPS(t, "/api/tenantnetworks/7/aws-tgw-peering-attachments", false, func(n int) string { return fmt.Sprint(100 + n) },
		fault{status: 200}, []string{"TGW-CONNECTOR"}, family(writes.PeeringGatewayAwsTgwAttachment))
}

func attachmentStored(state string) map[string]any {
	return map[string]any{"id": 9, "name": "att1", "description": "", "requestor": "CXP", "state": state, "awsTgwId": 31, "type": "AWS_TRANSIT_GATEWAY",
		"peerAwsTgwId": "tgw-0peer", "peerAwsRegion": "us-west-2", "peerAwsAccountId": "123456789012", "internalName": "att-9",
		"awsTgwPeeringAttachmentId": "tgw-attach-1", "proposalStatus": "ACCEPTED", "failureReason": ""}
}

func TestReadonlyWrites_TgwAttachmentCRUD(t *testing.T) {
	p := newAttachmentPortal(t)
	body := map[string]any{"name": "att1", "awsTgwId": 31, "peerAwsAccountId": "123456789012", "peerAwsTgwId": "tgw-0peer", "peerAwsRegion": "us-west-2"}
	code := previewCode(t, p.call("peering_gateway_aws_tgw_attachment_create", map[string]any{"body": body}))
	mustOK(t, p.call("peering_gateway_aws_tgw_attachment_create", map[string]any{"body": body, "confirmCode": code}))
	var sent map[string]any
	json.Unmarshal([]byte(p.bodies["POST"]), &sent)
	if sent["requestor"] != "CXP" || sent["awsTgwId"] != float64(31) || sent["state"] != nil {
		t.Errorf("POST body %v", sent)
	}

	// A Direct Connect attachment needs prefixes and refuses peerAwsRegion before any request.
	n := p.count("POST")
	dx := map[string]any{"name": "dx1", "awsTgwId": 31, "peerAwsAccountId": "123456789012", "type": "AWS_DIRECT_CONNECT_GATEWAY",
		"peerDirectConnectGatewayId": "5b8f3c1e-7d2a-4e7b-9c1d-2a6f0e4b8c11", "peerAwsRegion": "us-west-2", "peerAllowedPrefixes": []any{"10.0.0.0/16"}}
	if r := p.call("peering_gateway_aws_tgw_attachment_create", map[string]any{"body": dx}); !r.IsError || p.count("POST") != n {
		t.Errorf("Direct Connect attachment with peerAwsRegion: %+v", r)
	}

	// Update resends the stored body without state or proposal fields.
	p.objects["9"] = attachmentStored("ACTIVE")
	mustOK(t, p.call("peering_gateway_aws_tgw_attachment_update", map[string]any{"id": "9", "patch": map[string]any{"name": "att2"}}))
	json.Unmarshal([]byte(p.bodies["PUT"]), &sent)
	for _, k := range []string{"state", "proposalStatus", "awsTgwPeeringAttachmentId", "failureReason", "internalName"} {
		if _, ok := sent[k]; ok {
			t.Errorf("PUT resent %s: %v", k, sent)
		}
	}
	if sent["name"] != "att2" || sent["peerAwsTgwId"] != "tgw-0peer" {
		t.Errorf("PUT body %v", sent)
	}
	if r := p.call("peering_gateway_aws_tgw_attachment_update", map[string]any{"id": "9", "patch": map[string]any{"peerAwsTgwId": "tgw-0other"}}); !r.IsError ||
		!strings.Contains(r.Text, "peerAwsTgwId cannot be changed") {
		t.Errorf("immutable peer: %+v", r)
	}

	// Delete refused while a connector uses the attachment.
	code = previewCode(t, p.call("peering_gateway_aws_tgw_attachment_delete", map[string]any{"id": "9"}))
	p.faults["DELETE /api/tenantnetworks/7/aws-tgw-peering-attachments/9"] = fault{status: 400,
		body: `{"code":"AK000002","message":"AK000002 unable to delete transit gateway attachment att2 until associated connector(s) [c1] are deleted"}`}
	r := p.call("peering_gateway_aws_tgw_attachment_delete", map[string]any{"id": "9", "confirmCode": code})
	if !r.IsError || !strings.Contains(r.Text, "until associated connector") {
		t.Errorf("delete in use: %+v", r)
	}
	code = previewCode(t, p.call("peering_gateway_aws_tgw_attachment_delete", map[string]any{"id": "9"}))
	mustOK(t, p.call("peering_gateway_aws_tgw_attachment_delete", map[string]any{"id": "9", "confirmCode": code}))
	if p.objects["9"] != nil {
		t.Error("attachment not deleted")
	}
}

// TestReadonlyWrites_NotFound: TPS answers a missing gateway or attachment
// id with 200 and an empty body, user-manager a missing profile with 404.
func TestReadonlyWrites_NotFound(t *testing.T) {
	e := newFamilyEnv(t, tgwGatewaySpec)
	for _, tool := range []string{"peering_gateway_aws_tgw_update", "peering_gateway_aws_tgw_delete"} {
		args := map[string]any{"id": "404"}
		if strings.HasSuffix(tool, "_update") {
			args["patch"] = map[string]any{"description": "x"}
		}
		if r := e.call(tool, args); !r.IsError || !strings.Contains(r.Text, "404") || e.portal.count("PUT")+e.portal.count("DELETE") != 0 {
			t.Errorf("%s: %+v", tool, r)
		}
	}
	a := newAttachmentPortal(t)
	if r := a.call("peering_gateway_aws_tgw_attachment_delete", map[string]any{"id": "404"}); !r.IsError || a.count("DELETE") != 0 {
		t.Errorf("attachment delete of a missing id: %+v", r)
	}
	z := newZtaPortal(t)
	if r := z.call("zta_profile_update", map[string]any{"id": ztaID(404), "patch": map[string]any{"description": "x"}}); !r.IsError || z.count("PUT") != 0 {
		t.Errorf("profile update of a missing id: %+v", r)
	}
}

func ztaID(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }

func newZtaPortal(t *testing.T) *fakeTPS {
	return newFakeTPS(t, "/api/zero-trust-access-profiles", true, ztaID,
		fault{status: 404, body: `{"code":"AK000003","message":"Zero Trust Access Profile not found"}`}, []string{"ZTNA-PHASE-1"}, family(writes.ZtaProfile))
}

func ztaStored() map[string]any {
	return map[string]any{"id": ztaID(7), "name": "p7", "description": "", "enabled": true, "version": 2, "tenantId": 5, "deployedVersion": 2,
		"docState": "ADDED", "createdAt": 1, "updatedAt": 2, "deployedAt": 2,
		"matchCriteria": map[string]any{"constraintType": "EXPRESSION", "operator": "AND",
			"constraints": []any{map[string]any{"constraintType": "CATEGORY", "name": "os-mac"}}}}
}

func TestReadonlyWrites_ZtaProfileCRUD(t *testing.T) {
	p := newZtaPortal(t)
	mc := map[string]any{"operator": "OR", "constraints": []any{map[string]any{"constraintType": "CATEGORY", "name": "os-win"}}}
	r := p.call("zta_profile_create", map[string]any{"body": map[string]any{"name": "p1", "matchCriteria": mc}})
	mustOK(t, r)
	if !strings.Contains(r.Text, ztaID(1)) {
		t.Errorf("create output lacks the UUID id: %s", r.Text)
	}

	p.objects[ztaID(7)] = ztaStored()
	r = p.call("zta_profile_update", map[string]any{"id": ztaID(7), "patch": map[string]any{"enabled": false}})
	mustOK(t, r)
	atOnce := "It was applied at once inside Alkira, with no provision step."
	if !strings.Contains(r.Text, atOnce) {
		t.Errorf("update text lacks %q: %s", atOnce, r.Text)
	}
	var sent map[string]any
	json.Unmarshal([]byte(p.bodies["PUT"]), &sent)
	for _, k := range []string{"version", "tenantId", "deployedVersion", "docState", "createdAt"} {
		if _, ok := sent[k]; ok {
			t.Errorf("PUT resent %s", k)
		}
	}
	if sent["enabled"] != false || sent["matchCriteria"] == nil {
		t.Errorf("PUT body %v", sent)
	}

	code := previewCode(t, p.call("zta_profile_delete", map[string]any{"id": ztaID(7)}))
	p.faults["DELETE /api/zero-trust-access-profiles/"+ztaID(7)] = fault{status: 409,
		body: `{"code":"AK000001","message":"Zero Trust Access Profile 'p7' cannot be deleted because it is in use by '1' profiles"}`}
	if r := p.call("zta_profile_delete", map[string]any{"id": ztaID(7), "confirmCode": code}); !r.IsError || !strings.Contains(r.Text, "in use") {
		t.Errorf("delete in use: %+v", r)
	}
	code = previewCode(t, p.call("zta_profile_delete", map[string]any{"id": ztaID(7)}))
	r = p.call("zta_profile_delete", map[string]any{"id": ztaID(7), "confirmCode": code})
	mustOK(t, r)
	if !strings.Contains(r.Text, atOnce) {
		t.Errorf("delete text lacks %q: %s", atOnce, r.Text)
	}
}

// TestReadonlyWrites_ZtaProfileUUID: profile ids are UUIDs; a digit id is
// refused before any request, and digit-id families still refuse a UUID.
func TestReadonlyWrites_ZtaProfileUUID(t *testing.T) {
	p := newZtaPortal(t)
	mustRefuse(t, p.call("zta_profile_delete", map[string]any{"id": "7"}), "invalid_arguments", "id must be a UUID")
	if len(p.journal) != 0 {
		t.Errorf("requests sent: %v", p.journal)
	}
	e := newFamilyEnv(t, tgwGatewaySpec)
	mustRefuse(t, e.call("peering_gateway_aws_tgw_delete", map[string]any{"id": ztaID(7)}), "invalid_arguments", "string of digits")
}

func tgwAttachmentBody(name string) map[string]any {
	return map[string]any{"name": name, "awsTgwId": 31, "peerAwsAccountId": "123456789012", "peerAwsTgwId": "tgw-0peer", "peerAwsRegion": "us-west-2"}
}

// createCodeFor signs a create code as the pipeline of p does, for tenant,
// tool, name and body.
func createCodeFor(t *testing.T, p *fakeTPS, tenant, tool, name string, body map[string]any) string {
	t.Helper()
	b, _ := json.Marshal(body)
	state, err := confirm.StateHash(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	code, _ := p.env.signer().Issue(tenant, tool, name, state)
	return code
}

// TestReadonlyWrites_LiveCreateConfirm: LW-1 to LW-3. A live create without
// confirmCode sends no POST and returns a preview naming AWS; a missing,
// expired, tampered, other-tenant, other-tool, other-name or other-body code
// is refused with no POST; a valid code sends one POST, and the same code
// again is refused by the duplicate-name guard with no POST.
func TestReadonlyWrites_LiveCreateConfirm(t *testing.T) {
	const tool = "peering_gateway_aws_tgw_attachment_create"
	p := newAttachmentPortal(t)
	body := tgwAttachmentBody("att1")

	r := p.call(tool, map[string]any{"body": body})
	code := previewCode(t, r)
	for _, want := range []string{`Create preview for AWS TGW peering attachment "att1". Nothing was sent.`, "External system: AWS", "at once", "no provision step", "expires: "} {
		if !strings.Contains(r.Text, want) {
			t.Errorf("preview lacks %q:\n%s", want, r.Text)
		}
	}
	if p.count("POST") != 0 {
		t.Fatal("preview sent a POST")
	}

	tenant := tenantID(p.client)
	tampered := []byte(code)
	tampered[len(tampered)-1] ^= 1
	refusals := map[string]struct {
		args       map[string]any
		code, text string
	}{
		"empty code":   {map[string]any{"body": body, "confirmCode": ""}, "invalid_arguments", "confirmCode must be a non-empty string"},
		"tampered":     {map[string]any{"body": body, "confirmCode": string(tampered)}, handlers.RefusalConfirmMismatch, "does not match this request"},
		"other tenant": {map[string]any{"body": body, "confirmCode": createCodeFor(t, p, "https://other.example/api#7", tool, "att1", body)}, handlers.RefusalConfirmMismatch, "does not match this request"},
		"other tool":   {map[string]any{"body": body, "confirmCode": createCodeFor(t, p, tenant, "peering_gateway_aws_tgw_create", "att1", body)}, handlers.RefusalConfirmMismatch, "does not match this request"},
		"other name":   {map[string]any{"body": tgwAttachmentBody("att2"), "confirmCode": code}, handlers.RefusalConfirmMismatch, "does not match this request"},
		"other body":   {map[string]any{"body": withFields(body, map[string]any{"peerAwsAccountId": "210987654321"}), "confirmCode": code}, handlers.RefusalConfirmStale, "does not match this request"},
	}
	for name, c := range refusals {
		t.Run(name, func(t *testing.T) {
			mustRefuse(t, p.call(tool, c.args), c.code, c.text)
			if p.count("POST") != 0 {
				t.Fatal("POST sent")
			}
		})
	}
	// The test signer issues codes the pipeline accepts.
	if r := p.call(tool, map[string]any{"body": withFields(body, map[string]any{"name": "att9"}), "confirmCode": createCodeFor(t, p, tenant, tool, "att9", withFields(body, map[string]any{"name": "att9"}))}); r.IsError {
		t.Fatalf("code from the test signer: %s", r.Text)
	}
	delete(p.objects, "101")
	p.journal = nil

	p.env.now = p.env.now.Add(confirm.Lifetime)
	mustRefuse(t, p.call(tool, map[string]any{"body": body, "confirmCode": code}), handlers.RefusalConfirmExpired, "confirmation code expired")
	if p.count("POST") != 0 {
		t.Fatal("expired code sent a POST")
	}

	code = previewCode(t, p.call(tool, map[string]any{"body": body}))
	r = p.call(tool, map[string]any{"body": body, "confirmCode": code})
	mustOK(t, r)
	if !strings.Contains(r.Text, `Created AWS TGW peering attachment "att1"`) || p.count("POST") != 1 {
		t.Fatalf("create: %d POST, %s", p.count("POST"), r.Text)
	}
	mustRefuse(t, p.call(tool, map[string]any{"body": body, "confirmCode": code}), "duplicate", `named "att1" already exists`)
	if p.count("POST") != 1 {
		t.Fatalf("reused code: %d POST", p.count("POST"))
	}
}

// TestReadonlyWrites_LiveCreatePreviewChecksBody: a body the backend would
// refuse is refused at the preview, with no code and no request.
func TestReadonlyWrites_LiveCreatePreviewChecksBody(t *testing.T) {
	p := newAttachmentPortal(t)
	dx := map[string]any{"name": "dx1", "awsTgwId": 31, "peerAwsAccountId": "123456789012", "type": "AWS_DIRECT_CONNECT_GATEWAY",
		"peerDirectConnectGatewayId": "5b8f3c1e-7d2a-4e7b-9c1d-2a6f0e4b8c11", "peerAwsRegion": "us-west-2", "peerAllowedPrefixes": []any{"10.0.0.0/16"}}
	r := p.call("peering_gateway_aws_tgw_attachment_create", map[string]any{"body": dx})
	mustRefuse(t, r, "invalid_arguments", "peerAwsRegion is not allowed")
	if strings.Contains(r.Text, "confirmCode") || len(p.journal) != 0 {
		t.Fatalf("requests %v, text %s", p.journal, r.Text)
	}
}

// TestReadonlyWrites_GatewayCreateConfirm: the AWS TGW peering gateway
// create takes the same two steps.
func TestReadonlyWrites_GatewayCreateConfirm(t *testing.T) {
	e := newFamilyEnv(t, tgwGatewaySpec)
	r := e.call("peering_gateway_aws_tgw_create", map[string]any{"body": tgwGatewayBody("gw1")})
	code := previewCode(t, r)
	if !strings.Contains(r.Text, "External system: AWS. The create orders the AWS transit gateway at once") || e.portal.count("POST") != 0 {
		t.Fatalf("preview: %d POST, %s", e.portal.count("POST"), r.Text)
	}
	mustRefuse(t, e.call("peering_gateway_aws_tgw_create", map[string]any{"body": tgwGatewayBody("gw2"), "confirmCode": code}), handlers.RefusalConfirmMismatch, "does not match this request")
	mustOK(t, e.call("peering_gateway_aws_tgw_create", map[string]any{"body": tgwGatewayBody("gw1"), "confirmCode": code}))
	if e.portal.count("POST") != 1 {
		t.Fatalf("%d POST", e.portal.count("POST"))
	}
}

func dxAttachmentStored(prefixes ...any) map[string]any {
	o := attachmentStored("ACTIVE")
	delete(o, "peerAwsTgwId")
	delete(o, "peerAwsRegion")
	o["type"] = "AWS_DIRECT_CONNECT_GATEWAY"
	o["peerDirectConnectGatewayId"] = "5b8f3c1e-7d2a-4e7b-9c1d-2a6f0e4b8c11"
	o["peerAllowedPrefixes"] = prefixes
	return o
}

// TestReadonlyWrites_UpdateNoConfirm: LW-5. Updates of a transit gateway
// attachment and of a gateway description take one call and one PUT.
func TestReadonlyWrites_UpdateNoConfirm(t *testing.T) {
	p := newAttachmentPortal(t)
	p.objects["9"] = attachmentStored("ACTIVE")
	for i, patch := range []map[string]any{
		{"description": "edited"},
		{"name": "att2"},
	} {
		r := p.call("peering_gateway_aws_tgw_attachment_update", map[string]any{"id": "9", "patch": patch})
		mustOK(t, r)
		if strings.Contains(r.Text, "confirmCode") || p.count("PUT") != i+1 {
			t.Fatalf("patch %v: %d PUT, %s", patch, p.count("PUT"), r.Text)
		}
	}
	e := newFamilyEnv(t, tgwGatewaySpec)
	e.portal.put(7, tgwGatewaySpec.stored())
	mustOK(t, e.call("peering_gateway_aws_tgw_update", map[string]any{"id": "7", "patch": map[string]any{"description": "x"}}))
	if e.portal.count("PUT") != 1 {
		t.Fatalf("gateway description update: %d PUT", e.portal.count("PUT"))
	}
}

// TestReadonlyWrites_DxPrefixesConfirm: LW-6. A Direct Connect allowed
// prefixes change sends no PUT without a code and previews the prefixes
// added and removed; a valid code sends one PUT; the same code again fails
// the state check with no PUT.
func TestReadonlyWrites_DxPrefixesConfirm(t *testing.T) {
	const tool = "peering_gateway_aws_tgw_attachment_update"
	p := newAttachmentPortal(t)
	p.objects["9"] = dxAttachmentStored("10.0.0.0/16", "10.2.0.0/16")
	patch := map[string]any{"peerAllowedPrefixes": []any{"10.0.0.0/16", "10.1.0.0/16"}}

	r := p.call(tool, map[string]any{"id": "9", "patch": patch})
	code := previewCode(t, r)
	for _, want := range []string{`Update preview for AWS TGW peering attachment "att1" (id 9). Nothing was sent.`, "External system: AWS", "routing changes",
		"Prefixes added: 10.1.0.0/16.", "Prefixes removed: 10.2.0.0/16."} {
		if !strings.Contains(r.Text, want) {
			t.Errorf("preview lacks %q:\n%s", want, r.Text)
		}
	}
	if p.count("PUT") != 0 {
		t.Fatal("preview sent a PUT")
	}

	tampered := []byte(code)
	tampered[len(tampered)-1] ^= 1
	mustRefuse(t, p.call(tool, map[string]any{"id": "9", "patch": patch, "confirmCode": string(tampered)}), handlers.RefusalConfirmMismatch, "does not match this request")
	mustRefuse(t, p.call(tool, map[string]any{"id": "9", "patch": map[string]any{"peerAllowedPrefixes": []any{"10.9.0.0/16"}}, "confirmCode": code}),
		handlers.RefusalConfirmStale, "changed since the preview")
	// A delete code of the same object is not an update code.
	delCode := previewCode(t, p.call("peering_gateway_aws_tgw_attachment_delete", map[string]any{"id": "9"}))
	mustRefuse(t, p.call(tool, map[string]any{"id": "9", "patch": patch, "confirmCode": delCode}), handlers.RefusalConfirmMismatch, "does not match this request")
	if p.count("PUT") != 0 {
		t.Fatal("refused code sent a PUT")
	}

	mustOK(t, p.call(tool, map[string]any{"id": "9", "patch": patch, "confirmCode": code}))
	if p.count("PUT") != 1 {
		t.Fatalf("%d PUT", p.count("PUT"))
	}
	var sent map[string]any
	json.Unmarshal([]byte(p.bodies["PUT"]), &sent)
	if fmt.Sprint(sent["peerAllowedPrefixes"]) != "[10.0.0.0/16 10.1.0.0/16]" {
		t.Errorf("PUT body %v", sent)
	}
	mustRefuse(t, p.call(tool, map[string]any{"id": "9", "patch": patch, "confirmCode": code}), handlers.RefusalConfirmStale, "changed since the preview")
	if p.count("PUT") != 1 {
		t.Fatalf("reused code: %d PUT", p.count("PUT"))
	}

	code = previewCode(t, p.call(tool, map[string]any{"id": "9", "patch": map[string]any{"peerAllowedPrefixes": []any{"10.3.0.0/16"}}}))
	p.env.now = p.env.now.Add(confirm.Lifetime)
	mustRefuse(t, p.call(tool, map[string]any{"id": "9", "patch": map[string]any{"peerAllowedPrefixes": []any{"10.3.0.0/16"}}, "confirmCode": code}),
		handlers.RefusalConfirmExpired, "confirmation code expired")
	if p.count("PUT") != 1 {
		t.Fatalf("expired code: %d PUT", p.count("PUT"))
	}
}

const dxUpdate = "peering_gateway_aws_tgw_attachment_update"

// The confirmed update is checked on the object the PUT is built from: the
// call reads it once, and an edit between the preview and the call voids the
// code.
func TestReadonlyWrites_DxConfirmChecksSentState(t *testing.T) {
	p := newAttachmentPortal(t)
	p.objects["9"] = dxAttachmentStored("10.0.0.0/16")
	args := map[string]any{"id": "9", "patch": map[string]any{"peerAllowedPrefixes": []any{"10.1.0.0/16"}}}
	args["confirmCode"] = previewCode(t, p.call(dxUpdate, args))
	p.journal = nil
	// Another writer changes the attachment right after the first read.
	p.after = func(r *http.Request) {
		if r.Method == "GET" {
			p.objects["9"] = dxAttachmentStored("10.9.0.0/16")
		}
	}
	r := p.call(dxUpdate, args)
	mustRefuse(t, r, "not_sent", "another change saved the object after this update read it")
	if n := p.count("PUT"); n != 0 {
		t.Fatalf("%d PUTs on a state the code was not checked on", n)
	}
}

// AWS accepting or rejecting a proposal changes what the next prefix update
// does, so it voids the code.
func TestReadonlyWrites_DxConfirmBindsProposal(t *testing.T) {
	for field, v := range map[string]any{"proposalStatus": "REQUESTED", "proposalDetails": map[string]any{"id": "p-2"}} {
		p := newAttachmentPortal(t)
		p.objects["9"] = dxAttachmentStored("10.0.0.0/16")
		args := map[string]any{"id": "9", "patch": map[string]any{"peerAllowedPrefixes": []any{"10.1.0.0/16"}}}
		args["confirmCode"] = previewCode(t, p.call(dxUpdate, args))
		p.objects["9"][field] = v
		mustRefuse(t, p.call(dxUpdate, args), handlers.RefusalConfirmStale, "changed since the preview")
		if p.count("PUT") != 0 {
			t.Fatalf("%s: PUT sent", field)
		}
	}
}

// Without a signing key the live creates and the Direct Connect prefix change
// are refused, and an update that needs no code still works.
func TestReadonlyWrites_NoSigningKey(t *testing.T) {
	for _, s := range []familySpec{tgwGatewaySpec, specNamed("peering_gateway_cxp")} {
		e := newFamilyEnv(t, s)
		e.p = newPipeline(t, handlers.WithoutConfirm())
		e.srv = e.serve()
		for _, args := range []map[string]any{{"body": s.createBody("gw1")}, {"body": s.createBody("gw1"), "confirmCode": "c"}} {
			mustRefuse(t, e.call(s.name+"_create", args), handlers.RefusalConfirmUnavailable, "nothing was sent")
		}
		if n := len(e.portal.requests()); n != 0 {
			t.Fatalf("%s: %d requests", s.name, n)
		}
	}
	p := newAttachmentPortal(t)
	p.env.p = newPipeline(t, handlers.WithoutConfirm())
	p.env.srv = p.env.serve()
	p.objects["9"] = dxAttachmentStored("10.0.0.0/16")
	mustRefuse(t, p.call("peering_gateway_aws_tgw_attachment_create", map[string]any{"body": tgwAttachmentBody("a1")}), handlers.RefusalConfirmUnavailable, "nothing was sent")
	prefixes := map[string]any{"id": "9", "patch": map[string]any{"peerAllowedPrefixes": []any{"10.1.0.0/16"}}}
	mustRefuse(t, p.call(dxUpdate, prefixes), handlers.RefusalConfirmUnavailable, "nothing was sent")
	mustRefuse(t, p.call(dxUpdate, withFields(prefixes, map[string]any{"confirmCode": "c"})), handlers.RefusalConfirmUnavailable, "nothing was sent")
	mustRefuse(t, p.call(dxUpdate, map[string]any{"id": "9", "patch": map[string]any{"description": "x"}}), handlers.RefusalConfirmUnavailable, "nothing was sent")
	if p.count("PUT")+p.count("POST") != 0 {
		t.Fatal("write sent")
	}
	p.objects["9"] = attachmentStored("ACTIVE")
	for _, patch := range []map[string]any{{"description": "x"}, {"name": "att2"}} {
		mustOK(t, p.call(dxUpdate, map[string]any{"id": "9", "patch": patch}))
	}
	if p.count("PUT") != 2 {
		t.Fatalf("%d PUT", p.count("PUT"))
	}
}

// CG-P.4: with TGW-CONNECTOR off every attachment write is refused, the
// preview of a prefix change included, and no write is sent.
func TestReadonlyWrites_TgwAttachmentFlagOff(t *testing.T) {
	p := newAttachmentPortal(t)
	p.flags = []string{}
	p.objects["9"] = dxAttachmentStored("10.0.0.0/16")
	for name, args := range map[string]map[string]any{
		"create":             {"body": tgwAttachmentBody("a1")},
		"update":             {"id": "9", "patch": map[string]any{"description": "x"}},
		"update of prefixes": {"id": "9", "patch": map[string]any{"peerAllowedPrefixes": []any{"10.1.0.0/16"}}},
		"delete":             {"id": "9"},
	} {
		tool, _, _ := strings.Cut(name, " ")
		r := p.call("peering_gateway_aws_tgw_attachment_"+tool, args)
		if r.Code != "not_enabled" || !strings.Contains(r.Text, "TGW-CONNECTOR") || strings.Contains(r.Text, "confirmCode") {
			t.Errorf("%s: %+v", name, r)
		}
	}
	if p.count("PUT")+p.count("POST")+p.count("DELETE") != 0 {
		t.Fatal("write sent")
	}
}

// MA-P.6: each write result names its kind. A CXP peering gateway update
// and an update of a transit gateway attachment stay inside Alkira; the
// other writes of those families act in the cloud.
func TestReadonlyWrites_WriteKinds(t *testing.T) {
	for _, c := range []struct{ name, create, update, delete string }{
		{"peering_gateway_aws_tgw", "AWS", "AWS", "AWS"},
		{"peering_gateway_cxp", "Azure", "internal", "Azure"},
		{"peering_gateway_cxp_attachment", "internal", "internal", "internal"},
	} {
		s := specNamed(c.name)
		e := newFamilyEnv(t, s)
		r := s.createCall(t, e, s.createBody("gw1"))
		mustOK(t, r)
		wantKind(t, r.Text, c.create)
		s.put(e, 7, s.stored())
		r = e.call(c.name+"_update", map[string]any{"id": "7", "patch": map[string]any{"description": "x"}})
		mustOK(t, r)
		wantKind(t, r.Text, c.update)
		code := previewCode(t, e.call(c.name+"_delete", map[string]any{"id": "7"}))
		r = e.call(c.name+"_delete", map[string]any{"id": "7", "confirmCode": code})
		mustOK(t, r)
		wantKind(t, r.Text, c.delete)
	}

	p := newAttachmentPortal(t)
	const att = "peering_gateway_aws_tgw_attachment"
	twoStep := func(tool string, args map[string]any) string {
		t.Helper()
		args["confirmCode"] = previewCode(t, p.call(tool, args))
		r := p.call(tool, args)
		mustOK(t, r)
		return r.Text
	}
	wantKind(t, twoStep(att+"_create", map[string]any{"body": tgwAttachmentBody("a1")}), "AWS")
	p.objects["9"] = attachmentStored("ACTIVE")
	r := p.call(att+"_update", map[string]any{"id": "9", "patch": map[string]any{"description": "x"}})
	mustOK(t, r)
	wantKind(t, r.Text, "internal")
	p.objects["9"] = dxAttachmentStored("10.0.0.0/16")
	wantKind(t, twoStep(att+"_update", map[string]any{"id": "9", "patch": map[string]any{"description": "x"}}), "AWS")
	wantKind(t, twoStep(att+"_delete", map[string]any{"id": "9"}), "AWS")

	z := newZtaPortal(t)
	r = z.call("zta_profile_create", map[string]any{"body": map[string]any{"name": "p1", "matchCriteria": map[string]any{"operator": "OR", "constraints": []any{map[string]any{"constraintType": "CATEGORY", "name": "os-win"}}}}})
	mustOK(t, r)
	wantKind(t, r.Text, "internal")
}

// The preview shows the values the create adds to the body.
func TestReadonlyWrites_PreviewShowsDefaults(t *testing.T) {
	p := newAttachmentPortal(t)
	r := p.call("peering_gateway_aws_tgw_attachment_create", map[string]any{"body": tgwAttachmentBody("a1")})
	previewCode(t, r)
	if !strings.Contains(r.Text, `"requestor": "CXP"`) {
		t.Errorf("preview lacks the default requestor:\n%s", r.Text)
	}
}

// A 5xx on a live create can follow the request to AWS or Azure.
func TestReadonlyWrites_LiveCreate5xx(t *testing.T) {
	for name, system := range map[string]string{"peering_gateway_aws_tgw": "AWS", "peering_gateway_cxp": "Azure", "azure_vnm": "Azure"} {
		for _, body := range []string{`{"code":"AK000001","message":"timeout"}`, `{"message":"Request failed"}`} {
			s := azureVnmSpec()
			if name != s.name {
				s = specNamed(name)
			}
			e := newFamilyEnv(t, s)
			args := map[string]any{"body": s.createBody("gw1")}
			args["confirmCode"] = previewCode(t, e.call(name+"_create", args))
			e.portal.fail("POST", e.portal.base(), fault{status: 500, body: body})
			r := e.call(name+"_create", args)
			want := "Check " + name + "_get_all and " + system + " for it before creating it again"
			if !r.IsError || !strings.Contains(r.Text, want) || !strings.Contains(r.Refusal, want) {
				t.Errorf("%s: want %q: %+v", name, want, r)
			}
		}
	}
}

func azureVnmSpec() familySpec {
	m := mgmtSpecByName("azure_vnm")
	return familySpec{name: m.name, noun: "Azure virtual network manager", f: family(writes.AzureVnm), coll: "azure-virtual-network-managers",
		create:        func(name string) map[string]any { return withFields(m.create, map[string]any{"name": name}) },
		stored:        func() map[string]any { return withFields(m.stored, nil) },
		twoStepCreate: true}
}

// LW-1 to LW-3 for the Azure virtual network manager create.
func TestManagement_AzureVnmCreateConfirm(t *testing.T) {
	gatewayCreateConfirm(t, azureVnmSpec(), "peering_gateway_cxp_create", "Azure", map[string]any{"region": "westus"})
}

// LW-6: an update that acts outside Alkira sends nothing without a code and
// takes one valid code for one PUT.
func TestLiveUpdateConfirm(t *testing.T) {
	const sub2 = "1b2c3d4e-5f6a-4b7c-8d9e-0f1a2b3c4d5e"
	dx := familySpec{name: "peering_gateway_aws_tgw_attachment", noun: "AWS TGW peering attachment", f: family(writes.PeeringGatewayAwsTgwAttachment),
		coll: "aws-tgw-peering-attachments", flags: []string{"TGW-CONNECTOR"}, stored: func() map[string]any { return dxAttachmentStored("10.0.0.0/16") }}
	for _, c := range []struct {
		name         string
		s            familySpec
		patch, other map[string]any
		preview      []string
		changed      string // a stored field whose change voids the code
	}{
		{"DX description", dx, map[string]any{"description": "x"}, map[string]any{"description": "y"},
			[]string{"External system: AWS", "live AWS association", "Prefixes added: none.", "Prefixes removed: none."}, "proposalStatus"},
		{"DX name", dx, map[string]any{"name": "att2"}, map[string]any{"name": "att3"}, []string{"live AWS association"}, "description"},
		{"DX same prefixes", dx, map[string]any{"peerAllowedPrefixes": []any{"10.0.0.0/16"}}, map[string]any{"description": "y"}, []string{"live AWS association"}, "description"},
		{"VNM subscriptions", azureVnmSpec(), map[string]any{"subscriptionsInScope": []any{sub2}}, map[string]any{"subscriptionsInScope": []any{sub2, "2c3d4e5f-6a7b-4c8d-9e0f-1a2b3c4d5e6f"}},
			[]string{"External system: Azure", "at once", "Subscriptions added: " + sub2 + ".", "Subscriptions removed: 0a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d."}, "description"},
		{"VNM subscriptions and description", azureVnmSpec(), map[string]any{"description": "x", "subscriptionsInScope": []any{sub2}}, map[string]any{"description": "x"}, []string{"External system: Azure", "at once"}, "description"},
	} {
		t.Run(c.name, func(t *testing.T) {
			tool := c.s.name + "_update"
			e := newFamilyEnv(t, c.s)
			e.portal.put(7, c.s.stored())
			e.portal.put(8, withFields(c.s.stored(), map[string]any{"name": "other"}))
			with := func(code string) map[string]any {
				return map[string]any{"id": "7", "patch": c.patch, "confirmCode": code}
			}
			noPut := func(n int) {
				t.Helper()
				if got := e.portal.count("PUT"); got != n {
					t.Fatalf("%d PUT, want %d", got, n)
				}
			}

			r := e.call(tool, map[string]any{"id": "7", "patch": c.patch})
			code := previewCode(t, r)
			for _, want := range append(c.preview, "Update preview for "+c.s.noun, "Nothing was sent.", "expires: ") {
				if !strings.Contains(r.Text, want) {
					t.Errorf("preview lacks %q:\n%s", want, r.Text)
				}
			}
			noPut(0)

			raw := []byte(mustJSON(e.portal.object(7)))
			state := updateState(t, c.s, raw, c.patch)
			issue := func(tenant, tool, id string) string {
				code, _ := e.signer().Issue(tenant, tool, id, state)
				return code
			}
			tenant := tenantID(e.portal.client())
			tampered := []byte(code)
			tampered[len(tampered)-1] ^= 1
			mustRefuse(t, e.call(tool, with("")), "invalid_arguments", "confirmCode must be a non-empty string")
			for name, bad := range map[string]string{"tampered": string(tampered), "other tenant": issue("https://other.example/api#7", tool, "7"),
				"other tool": issue(tenant, c.s.name, "7"), "other object": issue(tenant, tool, "8")} {
				if r := e.call(tool, with(bad)); r.Code != handlers.RefusalConfirmMismatch {
					t.Errorf("%s: %+v", name, r)
				}
			}
			mustRefuse(t, e.call(tool, map[string]any{"id": "8", "patch": c.patch, "confirmCode": code}), handlers.RefusalConfirmMismatch, "does not match")
			mustRefuse(t, e.call(tool, map[string]any{"id": "7", "patch": c.other, "confirmCode": code}), handlers.RefusalConfirmStale, "changed since the preview")
			noPut(0)

			e.now = e.now.Add(confirm.Lifetime)
			mustRefuse(t, e.call(tool, with(code)), handlers.RefusalConfirmExpired, "expired")
			noPut(0)

			// An edit by someone else voids the code.
			code = previewCode(t, e.call(tool, map[string]any{"id": "7", "patch": c.patch}))
			e.portal.put(7, withFields(c.s.stored(), map[string]any{c.changed: "edited"}))
			mustRefuse(t, e.call(tool, with(code)), handlers.RefusalConfirmStale, "changed since the preview")
			e.portal.put(7, c.s.stored())
			noPut(0)

			// The test signer issues codes the pipeline accepts.
			mustOK(t, e.call(tool, with(issue(tenant, tool, "7"))))
			noPut(1)
			e.portal.put(7, c.s.stored())
			code = previewCode(t, e.call(tool, map[string]any{"id": "7", "patch": c.patch}))
			mustOK(t, e.call(tool, with(code)))
			noPut(2)
			if c.name != "DX same prefixes" { // its PUT leaves the object as it was
				mustRefuse(t, e.call(tool, with(code)), handlers.RefusalConfirmStale, "changed since the preview")
				noPut(2)
			}
		})
	}
}

// updateState is the state an update code binds: the stored object without
// the volatile fields, then the patch.
func updateState(t *testing.T, s familySpec, stored []byte, patch map[string]any) [32]byte {
	t.Helper()
	volatile := writes.AzureVnm.Volatile
	if s.name != writes.AzureVnm.Name {
		volatile = writes.PeeringGatewayAwsTgwAttachment.Volatile
	}
	a, err := confirm.StateHash(stored, volatile)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(patch)
	b, err := confirm.StateHash(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	return sha256.Sum256(append(a[:], b[:]...))
}

// LW-5: a description-only Azure VNM update, also one that resends the same
// subscriptions, is one call.
func TestManagement_AzureVnmDescriptionOneCall(t *testing.T) {
	s := azureVnmSpec()
	e := newFamilyEnv(t, s)
	e.portal.put(7, s.stored())
	for i, patch := range []map[string]any{{"description": "x"}, {"description": "y", "subscriptionsInScope": s.stored()["subscriptionsInScope"]}} {
		r := e.call("azure_vnm_update", map[string]any{"id": "7", "patch": patch})
		mustOK(t, r)
		if strings.Contains(r.Text, "confirmCode") || e.portal.count("PUT") != i+1 {
			t.Fatalf("patch %v: %d PUT, %s", patch, e.portal.count("PUT"), r.Text)
		}
	}
	e.p = newPipeline(t, handlers.WithoutConfirm())
	e.srv = e.serve()
	mustOK(t, e.call("azure_vnm_update", map[string]any{"id": "7", "patch": map[string]any{"description": "z"}}))
	mustRefuse(t, e.call("azure_vnm_update", map[string]any{"id": "7", "patch": map[string]any{"subscriptionsInScope": []any{"1b2c3d4e-5f6a-4b7c-8d9e-0f1a2b3c4d5e"}}}), handlers.RefusalConfirmUnavailable, "nothing was sent")
	mustRefuse(t, e.call("azure_vnm_create", map[string]any{"body": s.createBody("v1")}), handlers.RefusalConfirmUnavailable, "nothing was sent")
}

// An update code binds the patch only, so a family with an update
// confirmation takes no add or remove argument.
func TestLiveUpdateConfirm_NoListEdits(t *testing.T) {
	for name, tool := range toolSchemas(t, allWriteServer(t)) {
		props, _ := tool.Schema["properties"].(map[string]any)
		if strings.HasSuffix(name, "_update") && props["confirmCode"] != nil && (props["add"] != nil || props["remove"] != nil) {
			t.Errorf("%s takes confirmCode and list edits", name)
		}
	}
}
