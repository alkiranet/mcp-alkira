package registry

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	ak "github.com/alkiranet/client-go/tenant"
	"github.com/alkiranet/mcp-alkira/handlers"
	"github.com/alkiranet/mcp-alkira/internal/confirm"
	mcptools "github.com/alkiranet/mcp-alkira/tools"
	"github.com/alkiranet/mcp-alkira/writes"
	"github.com/hashicorp/go-retryablehttp"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// credPortal fakes the credentials service under /api/credentials and the
// TPS credential references under /api/tenantnetworks/7/credentials.
type credPortal struct {
	host    string
	t       *testing.T
	mu      sync.Mutex
	creds   map[string]map[string]any // id -> stored row: credentialId, name, credentialType, description, subType, plainTextAttributes
	inUse   map[string][]map[string]any
	journal []journalEntry
	// fail answers "METHOD path" once with status and body.
	fail map[string][2]string
	// after runs once a request is answered.
	after func(p *credPortal, r *http.Request)
	next  int
	srv   *httptest.Server
}

var credPath = regexp.MustCompile(`^/api/credentials/([a-z0-9-]+)(?:/(meta))?(?:/([A-Za-z0-9-]+))?$`)

func newCredPortal(t *testing.T) *credPortal {
	p := &credPortal{host: uniqueHost(), t: t, creds: map[string]map[string]any{}, inUse: map[string][]map[string]any{}, fail: map[string][2]string{}}
	p.srv = httptest.NewServer(http.HandlerFunc(p.serve))
	t.Cleanup(p.srv.Close)
	return p
}

func (p *credPortal) client() *ak.AlkiraClient {
	hc := retryablehttp.NewClient()
	hc.RetryMax = 0
	hc.Logger = nil
	return &ak.AlkiraClient{Client: hc, URI: p.srv.URL + "/api", HostHeader: p.host, TenantNetworkId: "7", Authorization: "api-key test"}
}

func (p *credPortal) add(id, typ, enum, name string, extra map[string]any) {
	row := map[string]any{"credentialId": id, "name": name, "credentialType": enum, "_type": typ}
	for k, v := range extra {
		row[k] = v
	}
	p.creds[id] = row
}

func (p *credPortal) requests(method string) []journalEntry {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []journalEntry
	for _, j := range p.journal {
		if method == "" || j.Method == method {
			out = append(out, j)
		}
	}
	return out
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.WriteHeader(status)
	if s, ok := v.(string); ok {
		io.WriteString(w, s)
		return
	}
	_ = json.NewEncoder(w).Encode(v)
}

const credNotFound = `{"code":"AK000003","message":"Credential was not found"}`

func (p *credPortal) meta(row map[string]any) map[string]any {
	m := map[string]any{"id": row["credentialId"], "name": row["name"], "plainTextAttributes": row["plainTextAttributes"]}
	if row["subType"] != nil {
		m["type"] = row["subType"]
	}
	for _, k := range []string{"description", "expires", "createdAt"} {
		if row[k] != nil {
			m[k] = row[k]
		}
	}
	return m
}

func (p *credPortal) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	if r.URL.Path == "/api/tenantenabledfeatures" {
		writeJSON(w, 200, "[]")
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.journal = append(p.journal, journalEntry{Method: r.Method, Path: r.URL.Path, Body: string(body)})
	if p.after != nil {
		defer p.after(p, r)
	}
	if f, ok := p.fail[r.Method+" "+r.URL.Path]; ok {
		delete(p.fail, r.Method+" "+r.URL.Path)
		var status int
		_ = json.Unmarshal([]byte(f[0]), &status)
		writeJSON(w, status, f[1])
		return
	}
	switch {
	case r.URL.Path == "/api/tenantnetworks/7/credentials":
		var out []map[string]any
		for id, uses := range p.inUse {
			out = append(out, map[string]any{"credentialId": id, "instance": uses})
		}
		writeJSON(w, 200, out)
		return
	case r.URL.Path == "/api/credentials" || r.URL.Path == "/api/credentials/":
		var out []map[string]any
		for _, row := range p.creds {
			c := map[string]any{}
			for k, v := range row {
				if k != "_type" {
					c[k] = v
				}
			}
			out = append(out, c)
		}
		writeJSON(w, 200, out)
		return
	}
	m := credPath.FindStringSubmatch(r.URL.Path)
	if m == nil {
		writeJSON(w, 404, credNotFound)
		return
	}
	typ, isMeta, id := m[1], m[2] != "", m[3]
	switch {
	case r.Method == "GET" && isMeta && id == "":
		out := []map[string]any{}
		for _, row := range p.creds {
			if row["_type"] == typ {
				out = append(out, p.meta(row))
			}
		}
		writeJSON(w, 200, out)
	case r.Method == "GET" && isMeta:
		row := p.creds[id]
		if row == nil || row["_type"] != typ {
			writeJSON(w, 404, credNotFound)
			return
		}
		writeJSON(w, 200, p.meta(row))
	case r.Method == "GET":
		writeJSON(w, 405, `{"message":"Method not allowed"}`)
	case r.Method == "POST":
		var req map[string]any
		_ = json.Unmarshal(body, &req)
		p.next++
		nid := "c0ffee00-0000-0000-0000-00000000000" + string(rune('0'+p.next))
		p.creds[nid] = map[string]any{"credentialId": nid, "name": req["name"], "credentialType": strings.ToUpper(strings.ReplaceAll(typ, "-", "_")), "_type": typ, "description": req["description"]}
		writeJSON(w, 200, map[string]any{"id": nid, "name": req["name"]})
	case r.Method == "PUT":
		row := p.creds[id]
		if row == nil || row["_type"] != typ {
			writeJSON(w, 404, credNotFound)
			return
		}
		var req map[string]any
		_ = json.Unmarshal(body, &req)
		row["name"], row["description"] = req["name"], req["description"]
		writeJSON(w, 200, map[string]any{"id": id, "name": req["name"]})
	case r.Method == "DELETE":
		row := p.creds[id]
		if row == nil {
			writeJSON(w, 404, credNotFound)
			return
		}
		k, _ := ak.CredentialKindOf(typ)
		if len(p.inUse[id]) > 0 {
			if !k.SingleUse {
				writeJSON(w, 409, `{"code":"AK000001","message":"Credential 'x' with id '`+id+`' is still being used"}`)
				return
			}
			writeJSON(w, 200, "true")
			return
		}
		delete(p.creds, id)
		writeJSON(w, 200, "true")
	default:
		writeJSON(w, 404, credNotFound)
	}
}

type credEnv struct {
	t      *testing.T
	portal *credPortal
	srv    *server.MCPServer
	now    time.Time
	key    []byte
}

func newCredEnv(t *testing.T) *credEnv {
	e := &credEnv{t: t, portal: newCredPortal(t), now: time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC), key: confirm.RandomKey()}
	p := newPipeline(t, handlers.WithConfirmKey(e.key), handlers.WithClock(func() time.Time { return e.now }))
	e.srv = server.NewMCPServer("mcp-alkira", "test")
	if err := Register(e.srv, providerFor(e.portal.client())); err != nil {
		t.Fatal(err)
	}
	writes.RegisterCredentials(e.srv, providerFor(e.portal.client()), p)
	return e
}

func (e *credEnv) call(name string, args map[string]any) writeResult {
	e.t.Helper()
	return callWrite(e.t, e.srv, name, args)
}

const (
	awsRoleArn  = "arn:aws:iam::123456789012:role/alkira"
	awsKeyID    = "AKIAEXAMPLEKEYID"
	awsSecret   = "wJalrXUtnFEMI-secret-value"
	f5Password  = "S3cretPassw0rdQ"
	gcpProject  = "my-gcp-project-7"
	azureTenant = "11111111-2222-3333-4444-555555555555"
)

func seedCreds(p *credPortal) {
	p.add("a-1", "awsvpc", "AWSVPC", "aws-role", map[string]any{"subType": "ROLE", "plainTextAttributes": map[string]any{"ec2RoleArn": awsRoleArn}})
	p.add("a-2", "awsvpc", "AWSVPC", "aws-key", map[string]any{"subType": "ACCESS_KEY", "plainTextAttributes": map[string]any{"ec2AccessKey": awsKeyID}})
	p.add("g-1", "gcpvpc", "GCPVPC", "gcp", map[string]any{"plainTextAttributes": map[string]any{"projectId": gcpProject, "clientId": "1234567"}})
	p.add("z-1", "azurevnet", "AZUREVNET", "azure", map[string]any{"plainTextAttributes": map[string]any{"tenantId": azureTenant}})
	p.add("f-1", "f5-lb-instance", "F5_LB_INSTANCE", "f5", map[string]any{"description": "lab", "expires": 1999999999})
	p.add("k-1", "chkpfw", "CHKPFW", "chk", nil)
}

// Reads show id, name, type, subType, description and expires only.
func TestCredential_ReadsProjected(t *testing.T) {
	e := newCredEnv(t)
	seedCreds(e.portal)
	leaks := []string{awsRoleArn, awsKeyID, gcpProject, azureTenant, "plainTextAttributes", "1234567"}
	for _, c := range []struct {
		tool string
		args map[string]any
		want []string
	}{
		{"credential_get_all", map[string]any{}, []string{`"aws-role"`, `"gcpvpc"`, `"chkpfw"`, `"ROLE"`, `"description": "lab"`, `"expires": 1999999999`}},
		{"credential_get_all", map[string]any{"type": "chkp-fw"}, []string{`"chk"`}},
		{"credential_get_by_id", map[string]any{"id": "a-1"}, []string{`"aws-role"`, `"awsvpc"`}},
		{"credential_get_by_id", map[string]any{"id": "f-1", "type": "f5-lb-instance"}, []string{`"description": "lab"`, `"expires": 1999999999`, `"f5-lb-instance"`}},
		{"credential_get_by_name", map[string]any{"name": "f5"}, []string{`"description": "lab"`, `"expires": 1999999999`}},
		{"credential_get_by_name", map[string]any{"name": "gcp"}, []string{`"g-1"`}},
	} {
		r := e.call(c.tool, c.args)
		mustOK(t, r)
		for _, w := range c.want {
			if !strings.Contains(r.Text, w) {
				t.Errorf("%s %v: missing %s in %s", c.tool, c.args, w, r.Text)
			}
		}
		for _, l := range leaks {
			if strings.Contains(r.Text, l) {
				t.Errorf("%s %v: leaks %q: %s", c.tool, c.args, l, r.Text)
			}
		}
	}
	if r := e.call("credential_get_all", map[string]any{"type": "chkpfw"}); strings.Contains(r.Text, "aws") {
		t.Errorf("type filter: %s", r.Text)
	}
	if got := e.portal.requests("GET"); got[len(got)-1].Path != "/api/credentials" {
		t.Errorf("get_by_name read %s", got[len(got)-1].Path)
	}
	for _, j := range e.portal.requests("GET") {
		if j.Path == "/api/credentials/f5-lb-instance/meta/f-1" {
			return
		}
	}
	t.Error("get_by_id with a type did not read /credentials/{type}/meta/{id}")
}

func TestCredential_GetAllUnknownType(t *testing.T) {
	e := newCredEnv(t)
	seedCreds(e.portal)
	for _, typ := range []string{"AWSVPC", "nosuch"} {
		r := e.call("credential_get_all", map[string]any{"type": typ})
		mustRefuse(t, r, "invalid_arguments", typ)
		for _, k := range ak.CredentialKinds() {
			if !strings.Contains(r.Text, k.Type) {
				t.Errorf("%s: %s not listed: %s", typ, k.Type, r.Text)
			}
		}
	}
	if n := len(e.portal.requests("")); n != 0 {
		t.Errorf("%d requests sent", n)
	}
}

// A master key without expires is refused before any write.
func TestCredential_MasterKeyNeedsExpires(t *testing.T) {
	e := newCredEnv(t)
	r := e.call("credential_create", map[string]any{"name": "mk",
		"credential": map[string]any{"pan-masterkey": map[string]any{"masterKey": "0123456789abcdef"}}})
	mustRefuse(t, r, "invalid_arguments", "expires is required")
	if n := len(e.portal.requests("POST")); n != 0 {
		t.Errorf("%d POSTs sent", n)
	}
}

// CR-3: neither the DEBUG log nor the output of a credential write shows a secret,
// also when the backend repeats it.
func TestCredential_DebugLogHidesSecrets(t *testing.T) {
	t.Setenv("AK_LOG", "DEBUG")
	var logs bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(prev) })
	for _, w := range f5Writes {
		for _, echo := range []bool{false, true} {
			logs.Reset()
			e := newCredEnv(t)
			seedCreds(e.portal)
			if echo {
				e.portal.fail[w.request] = [2]string{"400", `{"code":"AK000002","message":"refused ` + f5Password + `"}`}
			}
			r := e.call(w.tool, w.args)
			if r.IsError != echo {
				t.Fatalf("%s: %+v", w.tool, r)
			}
			method, path, _ := strings.Cut(w.request, " ")
			sent := e.portal.requests(method)
			if len(sent) != 1 || !strings.Contains(sent[0].Body, f5Password) {
				t.Errorf("%s: the password is not in the request", w.tool)
			}
			if !strings.Contains(logs.String(), path) || !strings.Contains(logs.String(), "f5") {
				t.Fatalf("%s: request not logged: %s", w.tool, logs.String())
			}
			if strings.Contains(logs.String(), f5Password) || strings.Contains(r.Text+r.Refusal, f5Password) {
				t.Errorf("%s, echo %v: password shown\nlog: %s\noutput: %s", w.tool, echo, logs.String(), r.Text)
			}
		}
	}
}

func TestCredential_Create(t *testing.T) {
	e := newCredEnv(t)
	seedCreds(e.portal)
	r := e.call("credential_create", map[string]any{"name": "role2", "description": "prod role",
		"credential": map[string]any{"awsvpc": map[string]any{"type": "ROLE", "ec2RoleArn": awsRoleArn}}})
	mustOK(t, r)
	if !strings.Contains(r.Text, "Created AWS credential \"role2\" (type awsvpc) with id c0ffee00-") || writeKind(r.Text) != "internal" {
		t.Errorf("text: %s", r.Text)
	}
	if strings.Contains(r.Text, awsRoleArn) {
		t.Errorf("create output shows a credential value: %s", r.Text)
	}
	posts := e.portal.requests("POST")
	if len(posts) != 1 || posts[0].Path != "/api/credentials/awsvpc" {
		t.Fatalf("POSTs = %+v", posts)
	}
	var body map[string]any
	_ = json.Unmarshal([]byte(posts[0].Body), &body)
	if body["name"] != "role2" || body["description"] != "prod role" || body["credentials"].(map[string]any)["ec2RoleArn"] != awsRoleArn {
		t.Errorf("body %s", posts[0].Body)
	}

	// Invalid calls send nothing.
	for name, args := range map[string]map[string]any{
		"two types":       {"name": "x", "credential": map[string]any{"api-key": map[string]any{"apiKey": "k"}, "infoblox": map[string]any{"sharedSecret": "s"}}},
		"no type":         {"name": "x", "credential": map[string]any{}},
		"unknown type":    {"name": "x", "credential": map[string]any{"oauth": map[string]any{}}},
		"alias as key":    {"name": "x", "credential": map[string]any{"chkp-fw": map[string]any{"adminPassword": "p"}}},
		"missing secret":  {"name": "x", "credential": map[string]any{"f5-lb-instance": map[string]any{"userName": "admin"}}},
		"unknown field":   {"name": "x", "credential": map[string]any{"awsvpc": map[string]any{"ec2AccessKey": "a", "ec2SecretKey": "s", "ec2ExternalId": "e"}}},
		"role with key":   {"name": "x", "credential": map[string]any{"awsvpc": map[string]any{"type": "ROLE", "ec2RoleArn": "a", "ec2SecretKey": "s"}}},
		"bad name":        {"name": "a/b", "credential": map[string]any{"api-key": map[string]any{"apiKey": "k"}}},
		"past expiry":     {"name": "x", "expires": 1000, "credential": map[string]any{"api-key": map[string]any{"apiKey": "k"}}},
		"keypair no key":  {"name": "x", "credential": map[string]any{"keypair": map[string]any{}}},
		"unknown arg":     {"name": "x", "singleUse": true, "credential": map[string]any{"api-key": map[string]any{"apiKey": "k"}}},
		"duplicate name":  {"name": "aws-role", "credential": map[string]any{"awsvpc": map[string]any{"ec2AccessKey": "a", "ec2SecretKey": "s"}}},
		"byol no license": {"name": "x", "credential": map[string]any{"ftntfw-instance": map[string]any{"licenseType": "BRING_YOUR_OWN"}}},
	} {
		r := e.call("credential_create", args)
		if !r.IsError {
			t.Errorf("%s: accepted: %s", name, r.Text)
		}
	}
	if n := len(e.portal.requests("POST")); n != 1 {
		t.Errorf("invalid creates sent %d POSTs", n-1)
	}
	if r := e.call("credential_create", map[string]any{"name": "aws-role", "credential": map[string]any{"awsvpc": map[string]any{"ec2AccessKey": "a", "ec2SecretKey": "s"}}}); r.Code != "duplicate" {
		t.Errorf("duplicate: %+v", r)
	}
}

// Backend text never echoes a value of the credential body.
func TestCredential_BackendTextMasked(t *testing.T) {
	for _, w := range f5Writes {
		e := newCredEnv(t)
		seedCreds(e.portal)
		e.portal.fail[w.request] = [2]string{"400", `{"code":"AK000002","message":"Validation failed","errors":[{"field":"password","code":"constraint.invalid","message":"password ` + f5Password + ` is invalid as it is a common word"}]}`}
		r := e.call(w.tool, w.args)
		if !r.IsError || strings.Contains(r.Text, f5Password) || !strings.Contains(r.Text, "password: constraint.invalid") {
			t.Fatalf("%s: result %+v", w.tool, r)
		}
	}
}

// f5Writes are the create and the update of an F5 instance credential, with
// the request each sends.
var f5Writes = []struct {
	tool, request string
	args          map[string]any
}{
	{"credential_create", "POST /api/credentials/f5-lb-instance", map[string]any{"name": "f5b", "credential": map[string]any{"f5-lb-instance": map[string]any{"userName": "admin", "password": f5Password}}}},
	{"credential_update", "PUT /api/credentials/f5-lb-instance/f-1", map[string]any{"id": "f-1", "credential": map[string]any{"f5-lb-instance": map[string]any{"userName": "admin", "password": f5Password}}}},
}

func TestCredential_UpdateRefusedTypes(t *testing.T) {
	e := newCredEnv(t)
	seedCreds(e.portal)
	for typ, body := range map[string]map[string]any{
		"chkpfw":                          {"adminPassword": "p"},
		"chkpfw-instance":                 {"sicKey": "p"},
		"chkpfw-management-server":        {"password": "p"},
		"ciscosdwan":                      {"userName": "u", "password": "p"},
		"arubaedgeconnect":                {"accountKey": "p"},
		"keypair":                         {"publicKey": "ssh-rsa AAAA"},
		"meraki-sdwan-connector-instance": {"authToken": "p"},
	} {
		r := e.call("credential_update", map[string]any{"id": "k-1", "credential": map[string]any{typ: body}})
		mustRefuse(t, r, "update_refused", "Create a new credential, point its users at it")
	}
	if n := len(e.portal.journal); n != 0 {
		t.Errorf("refused updates sent %d requests", n)
	}
}

func TestCredential_Update(t *testing.T) {
	e := newCredEnv(t)
	seedCreds(e.portal)
	r := e.call("credential_update", map[string]any{"id": "f-1", "credential": map[string]any{"f5-lb-instance": map[string]any{"userName": "admin", "password": f5Password}}})
	mustOK(t, r)
	if strings.Contains(r.Text, f5Password) || !strings.Contains(r.Text, `"lab"`) || !strings.Contains(r.Text, "Previous metadata") {
		t.Errorf("text: %s", r.Text)
	}
	puts := e.portal.requests("PUT")
	if len(puts) != 1 || puts[0].Path != "/api/credentials/f5-lb-instance/f-1" {
		t.Fatalf("PUTs %+v", puts)
	}
	var body map[string]any
	_ = json.Unmarshal([]byte(puts[0].Body), &body)
	if body["name"] != "f5" || body["description"] != "lab" {
		t.Errorf("stored name and description not resent: %s", puts[0].Body)
	}

	// Every secret is required: none is resent from the stored credential.
	r = e.call("credential_update", map[string]any{"id": "f-1", "name": "f5b", "credential": map[string]any{"f5-lb-instance": map[string]any{"userName": "admin"}}})
	mustRefuse(t, r, "invalid_arguments", "password is required")

	// An id of another type is not found; nothing is sent.
	r = e.call("credential_update", map[string]any{"id": "a-1", "credential": map[string]any{"f5-lb-instance": map[string]any{"userName": "admin", "password": "p"}}})
	mustRefuse(t, r, "not_found", "not found")

	r = e.call("credential_update", map[string]any{"id": "a-1", "credential": map[string]any{"awsvpc": map[string]any{"type": "ROLE", "ec2RoleArn": awsRoleArn}}})
	mustOK(t, r)
	if !strings.Contains(r.Text, "ExternalId") {
		t.Errorf("no ExternalId warning: %s", r.Text)
	}
	if n := len(e.portal.requests("PUT")); n != 2 {
		t.Errorf("PUTs = %d", n)
	}
}

// A null or empty description clears the stored one. A null expiry is refused, since
// client-go resends the stored expiry for an unset one.
func TestCredential_UpdateNullHeader(t *testing.T) {
	cred := map[string]any{"f5-lb-instance": map[string]any{"userName": "admin", "password": f5Password}}
	e := newCredEnv(t)
	seedCreds(e.portal)
	r := e.call("credential_update", map[string]any{"id": "f-1", "expires": nil, "credential": cred})
	mustRefuse(t, r, "invalid_arguments", "expires cannot be cleared by this tool: omit it to keep the stored expiry")
	if n := len(e.portal.requests("")); n != 0 {
		t.Fatalf("%d requests sent", n)
	}

	for _, description := range []any{nil, ""} {
		e := newCredEnv(t)
		seedCreds(e.portal)
		r := e.call("credential_update", map[string]any{"id": "f-1", "description": description, "credential": cred})
		mustOK(t, r)
		var body map[string]any
		_ = json.Unmarshal([]byte(e.portal.requests("PUT")[0].Body), &body)
		if body["description"] != "" || body["expires"] != float64(1999999999) {
			t.Errorf("description %#v: PUT description %#v, expires %v", description, body["description"], body["expires"])
		}
		saved, _, _ := strings.Cut(r.Text, "Previous metadata:")
		if strings.Contains(saved, `"description"`) {
			t.Errorf("description %#v: output shows the cleared description: %s", description, r.Text)
		}
	}
}

func TestCredential_DeleteTwoStep(t *testing.T) {
	e := newCredEnv(t)
	seedCreds(e.portal)
	e.portal.inUse["f-1"] = []map[string]any{{"name": "f5svc", "entityType": "SERVICE", "cxp": "US-WEST-1"}}
	e.portal.inUse["a-1"] = []map[string]any{{"name": "vpc1", "entityType": "CONNECTOR"}}

	prev := e.call("credential_delete", map[string]any{"id": "f-1"})
	mustOK(t, prev)
	for _, w := range []string{"Nothing was deleted", "f5svc (service, CXP US-WEST-1)", "Single-use type", "deletes nothing", "takes effect at once"} {
		if !strings.Contains(prev.Text, w) {
			t.Errorf("preview misses %q: %s", w, prev.Text)
		}
	}
	if n := len(e.portal.requests("DELETE")); n != 0 {
		t.Fatalf("preview sent a DELETE")
	}
	code := regexp.MustCompile(`confirmCode: (\S+)`).FindStringSubmatch(prev.Text)[1]
	r := e.call("credential_delete", map[string]any{"id": "f-1", "type": "f5-lb-instance", "confirmCode": code})
	mustOK(t, r)
	if !strings.Contains(r.Text, "Not deleted") || !strings.Contains(r.Text, "f5svc") {
		t.Errorf("single-use in use: %s", r.Text)
	}

	// A type that is not single-use: the backend refuses the delete.
	prev = e.call("credential_delete", map[string]any{"id": "a-1"})
	if !strings.Contains(prev.Text, "ExternalId") || !strings.Contains(prev.Text, "vpc1") || !strings.Contains(prev.Text, "refuses the delete") {
		t.Errorf("aws preview: %s", prev.Text)
	}
	code = regexp.MustCompile(`confirmCode: (\S+)`).FindStringSubmatch(prev.Text)[1]
	mustRefuse(t, e.call("credential_delete", map[string]any{"id": "a-1", "confirmCode": code}), "in_use", "still in use")

	// A code goes stale when the credential changes; a code of another id does not match.
	prev = e.call("credential_delete", map[string]any{"id": "g-1"})
	code = regexp.MustCompile(`confirmCode: (\S+)`).FindStringSubmatch(prev.Text)[1]
	mustRefuse(t, e.call("credential_delete", map[string]any{"id": "a-2", "confirmCode": code}), handlers.RefusalConfirmMismatch, "does not match")
	e.portal.creds["g-1"]["name"] = "gcp-renamed"
	mustRefuse(t, e.call("credential_delete", map[string]any{"id": "g-1", "confirmCode": code}), handlers.RefusalConfirmStale, "changed since the preview")
	prev = e.call("credential_delete", map[string]any{"id": "g-1"})
	code = regexp.MustCompile(`confirmCode: (\S+)`).FindStringSubmatch(prev.Text)[1]
	r = e.call("credential_delete", map[string]any{"id": "g-1", "confirmCode": code})
	mustOK(t, r)
	if !strings.Contains(r.Text, "Deleted Google Cloud credential \"gcp-renamed\"") || writeKind(r.Text) != "internal" {
		t.Errorf("delete: %s", r.Text)
	}
	if e.portal.creds["g-1"] != nil {
		t.Error("not deleted")
	}
	mustRefuse(t, e.call("credential_delete", map[string]any{"id": "nope"}), "not_found", "not found")
}

// CR-8: the delete preview of each of the 25 single-use types, and of no
// other type, says that a credential in use is not deleted.
func TestCredential_SingleUseNote(t *testing.T) {
	multi := []string{"awsvpc", "azurevnet", "gcpvpc", "ocivcn", "keypair", "akamai-prolexic", "api-key", "vmware-sdwan-connector-instance"}
	e := newCredEnv(t)
	single := 0
	for i, k := range ak.CredentialKinds() {
		id := fmt.Sprintf("s-%d", i)
		e.portal.add(id, k.Type, k.Enum, "n"+id, nil)
		r := e.call("credential_delete", map[string]any{"id": id})
		mustOK(t, r)
		note := strings.Contains(r.Text, "answers the delete with success and deletes nothing") && strings.Contains(r.Text, "deletes it once nothing uses it")
		if note == slices.Contains(multi, k.Type) {
			t.Errorf("%s: single-use note %v", k.Type, note)
		}
		if note {
			single++
		}
	}
	if single != 25 {
		t.Errorf("%d single-use types, want 25", single)
	}
}

// The write tool descriptions carry the warnings the credential tools need.
func TestCredential_Descriptions(t *testing.T) {
	tools := writes.CredentialTools(newPipeline(t).Schema())
	for _, tool := range tools {
		for _, w := range []string{"ExternalId", "at once"} {
			if !strings.Contains(tool.Description, w) {
				t.Errorf("%s: description misses %q", tool.Name, w)
			}
		}
	}
	// AC-G1.6, CR-9: every credential tool, reads and delete included.
	for _, tool := range append([]mcp.Tool{mcptools.CredentialGetAll(), mcptools.CredentialGetById(), mcptools.CredentialGetByName()}, tools...) {
		for _, w := range []string{"visible in the conversation transcript and to the model provider", "long-lived cloud secrets in the Alkira portal"} {
			if !strings.Contains(tool.Description, w) {
				t.Errorf("%s: description misses %q", tool.Name, w)
			}
		}
	}
	var upd map[string]any
	_ = json.Unmarshal(tools[1].RawInputSchema, &upd)
	cred := upd["properties"].(map[string]any)["credential"].(map[string]any)["properties"].(map[string]any)
	for _, typ := range []string{"chkpfw", "keypair", "ciscosdwan", "arubaedgeconnect", "meraki-sdwan-connector-instance"} {
		if cred[typ] != nil {
			t.Errorf("update schema offers %s", typ)
		}
	}
	for typ, w := range map[string]string{"pan": "userName cannot change", "ftntfw": "userName cannot change", "paninstance": "authCode cannot change"} {
		if d, _ := cred[typ].(map[string]any)["description"].(string); !strings.Contains(d, w) {
			t.Errorf("update of %s: description %q misses %q", typ, d, w)
		}
	}
	if !strings.Contains(tools[1].Description, "or null when the credential has none") {
		t.Errorf("update description: %s", tools[1].Description)
	}
	var create map[string]any
	_ = json.Unmarshal(tools[0].RawInputSchema, &create)
	if n := len(create["properties"].(map[string]any)["credential"].(map[string]any)["properties"].(map[string]any)); n != len(ak.CredentialKinds()) {
		t.Errorf("create schema has %d types", n)
	}
}

func TestCredential_WriteFamiliesOption(t *testing.T) {
	for _, c := range []struct {
		families []string
		want     bool
	}{{nil, true}, {[]string{"credential"}, true}, {[]string{"segment"}, false}} {
		srv := server.NewMCPServer("mcp-alkira", "test")
		var opts []handlers.WriteOption
		if c.families != nil {
			opts = append(opts, handlers.WithWriteFamilies(c.families...))
		}
		if err := RegisterWrite(srv, noClient, opts...); err != nil {
			t.Fatal(err)
		}
		got := false
		for _, n := range toolNames(t, srv) {
			got = got || n == "credential_create"
		}
		if got != c.want {
			t.Errorf("families %v: credential tools served = %v", c.families, got)
		}
	}
}

const credentialGoldenDir = "testdata/tools_list_credentials"

// The credential write tools are pinned. Regenerate with:
// go test ./registry -run Credential_ToolsGolden -update
func TestCredential_ToolsGolden(t *testing.T) {
	srv := server.NewMCPServer("mcp-alkira", "test")
	writes.RegisterCredentials(srv, noClient, newPipeline(t, handlers.WithClock(goldenClock)))
	var res struct {
		Tools []json.RawMessage `json:"tools"`
	}
	if err := json.Unmarshal(call(t, srv, "tools/list", nil), &res); err != nil {
		t.Fatal(err)
	}
	for _, raw := range res.Tools {
		var tool struct{ Name string }
		_ = json.Unmarshal(raw, &tool)
		var b bytes.Buffer
		if err := json.Indent(&b, raw, "", "  "); err != nil {
			t.Fatal(err)
		}
		b.WriteByte('\n')
		path := filepath.Join(credentialGoldenDir, tool.Name+".json")
		if *update {
			if err := os.MkdirAll(credentialGoldenDir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%v (run with -update to create it)", err)
		}
		if !bytes.Equal(b.Bytes(), want) {
			t.Errorf("%s differs from %s; run with -update if the change is intended", tool.Name, path)
		}
	}
}

// A lost create or update reports the backend text without any value of the
// credential body.
func TestCredential_LostResponseMasked(t *testing.T) {
	echo := [2]string{"503", `{"message":"upstream failed for {\"userName\":\"akadmin\",\"password\":\"` + f5Password + `\"}"}`}
	body := map[string]any{"f5-lb-instance": map[string]any{"userName": "akadmin", "password": f5Password}}
	for verb, args := range map[string]map[string]any{
		"create": {"name": "f5b", "credential": body},
		"update": {"id": "f-1", "credential": body},
	} {
		e := newCredEnv(t)
		seedCreds(e.portal)
		e.portal.fail["POST /api/credentials/f5-lb-instance"] = echo
		e.portal.fail["PUT /api/credentials/f5-lb-instance/f-1"] = echo
		if verb == "create" {
			e.portal.after = func(p *credPortal, r *http.Request) {
				if r.Method == "POST" {
					p.fail["GET /api/credentials/f5-lb-instance/meta"] = [2]string{"503", `{"message":"unavailable"}`}
				}
			}
		}
		r := e.call("credential_"+verb, args)
		mustRefuse(t, r, "outcome_unknown", "upstream failed for")
		for _, v := range []string{f5Password, "akadmin"} {
			if strings.Contains(r.Text+r.Refusal, v) {
				t.Errorf("%s: %s in output: %s", verb, v, r.Text)
			}
		}
	}
}

// The validators of credentials-java name a part of the refused password in
// their messages (F5LBInstanceCredentialsValidator.java), so an error on a
// masked field shows the field and its code only.
func TestCredential_ValidatorTextWithheld(t *testing.T) {
	for _, field := range []string{"password", ""} {
		for _, w := range f5Writes {
			e := newCredEnv(t)
			seedCreds(e.portal)
			e.portal.fail[w.request] = [2]string{"400", `{"code":"AK000002","message":"Validation failed","errors":[` +
				`{"field":"` + field + `","code":"constraint.invalid","message":"password is invalid as password contains the illegal sequence 'cret'."},` +
				`{"field":"userName","code":"constraint.size","message":"userName is too long"}]}`}
			r := e.call(w.tool, w.args)
			mustRefuse(t, r, "backend_error", "password: constraint.invalid; userName: userName is too long")
			if strings.Contains(r.Text, "'cret'") {
				t.Errorf("%s, field %q: password fragment in output: %s", w.tool, field, r.Text)
			}
		}
	}
}

// A delete code does not survive a secret rotation: the service sets
// createdAt again on every update.
func TestCredential_DeleteCodeStaleAfterRotation(t *testing.T) {
	e := newCredEnv(t)
	seedCreds(e.portal)
	e.portal.creds["f-1"]["createdAt"] = 1700000000001
	prev := e.call("credential_delete", map[string]any{"id": "f-1"})
	code := previewCode(t, prev)
	if strings.Contains(prev.Text, "1700000000001") || strings.Contains(prev.Text, "createdAt") {
		t.Errorf("preview shows createdAt: %s", prev.Text)
	}
	e.portal.creds["f-1"]["createdAt"] = 1700000000002
	mustRefuse(t, e.call("credential_delete", map[string]any{"id": "f-1", "confirmCode": code}), handlers.RefusalConfirmStale, "changed since the preview")
	if n := len(e.portal.requests("DELETE")); n != 0 {
		t.Fatalf("%d DELETEs", n)
	}
}

// MA-P.4: expired, tampered, other-tenant and other-family codes are refused with no DELETE.
func TestCredential_DeleteCodeRefusals(t *testing.T) {
	e := newCredEnv(t)
	seedCreds(e.portal)
	code := previewCode(t, e.call("credential_delete", map[string]any{"id": "f-1"}))
	tampered := []byte(code)
	tampered[len(tampered)-1] ^= 1
	mustRefuse(t, e.call("credential_delete", map[string]any{"id": "f-1", "confirmCode": string(tampered)}), handlers.RefusalConfirmMismatch, "does not match")
	signer, err := confirm.NewSigner(e.key, confirm.WithClock(func() time.Time { return e.now }))
	if err != nil {
		t.Fatal(err)
	}
	c, err := e.portal.client().CredentialMeta(t.Context(), "f5-lb-instance", "f-1")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(map[string]any{"credential": c, "createdAt": c.CreatedAt})
	state, _ := confirm.StateHash(b, nil)
	tenant := tenantID(e.portal.client())
	for name, args := range map[string][2]string{"other tenant": {"https://other.example/api#7", handlers.CredentialFamily}, "other family": {tenant, "segment"}} {
		other, _ := signer.Issue(args[0], args[1], "f-1", state)
		r := e.call("credential_delete", map[string]any{"id": "f-1", "confirmCode": other})
		if r.Code != handlers.RefusalConfirmMismatch {
			t.Errorf("%s: %+v", name, r)
		}
	}
	e.now = e.now.Add(confirm.Lifetime)
	mustRefuse(t, e.call("credential_delete", map[string]any{"id": "f-1", "confirmCode": code}), handlers.RefusalConfirmExpired, "expired")
	if n := len(e.portal.requests("DELETE")); n != 0 {
		t.Fatalf("%d DELETEs", n)
	}
	// The test signer issues codes the pipeline accepts.
	own, _ := signer.Issue(tenant, handlers.CredentialFamily, "f-1", state)
	mustOK(t, e.call("credential_delete", map[string]any{"id": "f-1", "confirmCode": own}))
}

// A credential Alkira shares with every tenant still reads after the DELETE
// answers not found, so the result does not call it deleted.
func TestCredential_DeleteShared(t *testing.T) {
	e := newCredEnv(t)
	seedCreds(e.portal)
	code := previewCode(t, e.call("credential_delete", map[string]any{"id": "f-1"}))
	e.portal.fail["DELETE /api/credentials/f5-lb-instance/f-1"] = [2]string{"404", `{"code":"AK000003","message":"not found"}`}
	r := e.call("credential_delete", map[string]any{"id": "f-1", "confirmCode": code})
	mustOK(t, r)
	if !strings.HasPrefix(r.Text, "Not deleted:") || !strings.Contains(r.Text, "This tenant does not own it") || strings.Contains(r.Text, "already deleted") {
		t.Fatalf("text: %s", r.Text)
	}
}

// CR-10: the DELETE answers not found and the credential no longer reads.
func TestCredential_DeleteAlreadyGone(t *testing.T) {
	e := newCredEnv(t)
	seedCreds(e.portal)
	code := previewCode(t, e.call("credential_delete", map[string]any{"id": "f-1"}))
	e.portal.fail["DELETE /api/credentials/f5-lb-instance/f-1"] = [2]string{"404", credNotFound}
	e.portal.after = func(p *credPortal, r *http.Request) {
		if r.Method == "DELETE" {
			delete(p.creds, "f-1")
		}
	}
	r := e.call("credential_delete", map[string]any{"id": "f-1", "confirmCode": code})
	mustOK(t, r)
	if !strings.Contains(r.Text, `credential "f5" (id f-1) was already deleted`) || strings.Contains(r.Text, "Not deleted") {
		t.Fatalf("text: %s", r.Text)
	}
	if got := e.portal.requests(""); got[len(got)-1].Path != "/api/credentials/f5-lb-instance/meta/f-1" {
		t.Errorf("last request %+v, want the metadata read", got[len(got)-1])
	}
}

// A delete is reported only when the confirming read answers not found.
func TestCredential_DeleteNotConfirmed(t *testing.T) {
	const path = "/api/credentials/f5-lb-instance/meta/f-1"
	e := newCredEnv(t)
	seedCreds(e.portal)
	code := previewCode(t, e.call("credential_delete", map[string]any{"id": "f-1"}))
	e.portal.after = func(p *credPortal, r *http.Request) {
		if r.Method == "DELETE" {
			p.fail["GET "+path] = [2]string{"403", `{"code":"AK000009","message":"no"}`}
		}
	}
	mustRefuse(t, e.call("credential_delete", map[string]any{"id": "f-1", "confirmCode": code}), "outcome_unknown", "delete outcome unknown")

	e = newCredEnv(t)
	seedCreds(e.portal)
	code = previewCode(t, e.call("credential_delete", map[string]any{"id": "f-1"}))
	e.portal.fail["DELETE /api/credentials/f5-lb-instance/f-1"] = [2]string{"503", `{"message":"usage check unavailable"}`}
	r := e.call("credential_delete", map[string]any{"id": "f-1", "confirmCode": code})
	mustRefuse(t, r, "backend_error", "Not deleted: ")
}

// CR-6: an update that leaves out an optional field the service would erase is
// refused with no PUT. null states that the credential has none, except for a
// field with a default, which null would reset.
func TestCredential_UpdateOmittedField(t *testing.T) {
	azure := map[string]any{"tenantId": azureTenant, "applicationId": "app", "secretKey": "azsecret", "subscriptionId": "sub", "environment": "AZURE_CHINA"}
	for _, c := range []struct {
		typ, field string
		body       map[string]any
		omit, null string // refusal text; "" when the PUT is sent
	}{
		{"cisco-ftdv-fw-instance", "ftdvNatId", map[string]any{"adminPassword": "Abc12", "fmcRegistrationKey": "reg1"}, "ftdvNatId", ""},
		{"akamai-prolexic", "bgpAuthenticationKey", map[string]any{}, "bgpAuthenticationKey", ""},
		{"paninstance", "authKey", map[string]any{}, "authKey", ""},
		{"azurevnet", "subscriptionId", azure, "subscriptionId", ""},
		{"azurevnet", "environment", azure, "environment", "null resets environment to AZURE"},
		{"pan", "licenseKey", map[string]any{"userName": "admin", "password": "pw"}, "", ""},
		{"paninstance", "authCode", map[string]any{"authKey": "key"}, "", ""},
		{"ftntfw", "alkiraAdminPassword", map[string]any{"userName": "admin", "password": "pw"}, "", ""},
	} {
		k, _ := ak.CredentialKindOf(c.typ)
		omitted := withFields(c.body, nil)
		delete(omitted, c.field)
		for name, v := range map[string]struct {
			body map[string]any
			want string
		}{"omitted": {omitted, c.omit}, "null": {withFields(omitted, map[string]any{c.field: nil}), c.null}} {
			t.Run(c.typ+"/"+c.field+"/"+name, func(t *testing.T) {
				e := newCredEnv(t)
				e.portal.add("t-1", k.Type, k.Enum, "cred", nil)
				r := e.call("credential_update", map[string]any{"id": "t-1", "credential": map[string]any{c.typ: v.body}})
				puts := 1
				if v.want == "" {
					mustOK(t, r)
				} else {
					puts = 0
					mustRefuse(t, r, "invalid_arguments", v.want)
				}
				if n := len(e.portal.requests("PUT")); n != puts {
					t.Errorf("%d PUTs, want %d", n, puts)
				}
			})
		}
	}
}

// The update schema takes null for an optional field, unless it has a default,
// and publishes no default; the create schema takes no null.
func TestCredential_NullAndDefaultInSchema(t *testing.T) {
	tools := writes.CredentialTools(newPipeline(t).Schema())
	for i, update := range []bool{false, true} {
		var s struct {
			Properties struct {
				Credential struct {
					Properties map[string]struct {
						Properties map[string]struct{ Type, Default any }
					}
				}
			}
		}
		if err := json.Unmarshal(tools[i].RawInputSchema, &s); err != nil {
			t.Fatal(err)
		}
		for typ, fields := range s.Properties.Credential.Properties {
			k, _ := ak.CredentialKindOf(typ)
			rules, err := k.Rules()
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range rules {
				_, null := fields.Properties[r.Name].Type.([]any)
				if want := update && !r.Required && !r.HasDefault; null != want {
					t.Errorf("%s %s.%s: type %v", tools[i].Name, typ, r.Name, fields.Properties[r.Name].Type)
				}
				if def := fields.Properties[r.Name].Default; (def != nil) != (r.HasDefault && !update) {
					t.Errorf("%s %s.%s: default %v", tools[i].Name, typ, r.Name, def)
				}
			}
		}
	}
}

// CR-8: the license rules of the two Fortinet instance types refuse a create with no POST.
func TestCredential_FortinetInstanceRules(t *testing.T) {
	e := newCredEnv(t)
	for _, c := range []struct {
		typ  string
		body map[string]any
		want string // "" when the create is sent
	}{
		{"ftntfw-instance", map[string]any{"licenseType": "BRING_YOUR_OWN"}, "licenseKey is required"},
		{"ftntfw-instance", map[string]any{"licenseType": "BRING_YOUR_OWN", "scheme": "POINT_BASED", "licenseKey": "k"}, "flexToken is required"},
		{"ftntfw-instance", map[string]any{"licenseType": "BRING_YOUR_OWN", "scheme": "POINT_BASED", "flexToken": "tok"}, ""},
		{"ftntfw-instance", map[string]any{"licenseType": "BRING_YOUR_OWN", "licenseKey": "lic"}, ""},
		{"ftntfw-instance", map[string]any{"licenseType": "PAY_AS_YOU_GO"}, ""},
		{"ftnt-sdwan-connector-instance", map[string]any{"userName": "admin", "password": "p", "licenseType": "BRING_YOUR_OWN"}, "licenseKey is required"},
		{"ftnt-sdwan-connector-instance", map[string]any{"userName": "admin", "password": "p", "licenseType": "BRING_YOUR_OWN", "licenseKey": "lic"}, ""},
		{"ftnt-sdwan-connector-instance", map[string]any{"userName": "admin", "password": "p", "licenseType": "PAY_AS_YOU_GO"}, ""},
	} {
		before := len(e.portal.requests("POST"))
		r := e.call("credential_create", map[string]any{"name": "n" + string(rune('a'+before)), "credential": map[string]any{c.typ: c.body}})
		sent := len(e.portal.requests("POST")) - before
		if c.want == "" {
			mustOK(t, r)
		} else {
			mustRefuse(t, r, "invalid_arguments", c.want)
		}
		if (sent == 1) != (c.want == "") {
			t.Errorf("%s %v: %d POSTs", c.typ, c.body, sent)
		}
	}
}

// The ExternalId warning belongs to role credentials; an AWS credential of
// unknown subtype gets it too.
func TestCredential_ExternalIdWarningForRoles(t *testing.T) {
	e := newCredEnv(t)
	seedCreds(e.portal)
	e.portal.add("a-3", "awsvpc", "AWSVPC", "aws-unknown", nil)
	for id, want := range map[string]bool{"a-1": true, "a-2": false, "a-3": true} {
		r := e.call("credential_delete", map[string]any{"id": id})
		mustOK(t, r)
		if strings.Contains(r.Text, "ExternalId") != want {
			t.Errorf("%s: ExternalId warning shown %v, want %v:\n%s", id, !want, want, r.Text)
		}
	}
}
