package registry

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	ak "github.com/alkiranet/client-go/tenant"
	"github.com/alkiranet/mcp-alkira/handlers"
	"github.com/hashicorp/go-retryablehttp"
	"github.com/mark3labs/mcp-go/server"
)

const (
	maskRefused = " is ***, the mask tool output shows, not a secret; "
	omitKeeps   = "omit it to keep the stored value"
)

// secretInput is one secret field of a write type: its rule and the rules
// from the top level down to it.
type secretInput struct {
	path []ak.FieldRule
}

func (s secretInput) field() ak.FieldRule { return s.path[len(s.path)-1] }

// value returns input that sets the field to v and nothing else, with one
// element in each list and one entry in each map on the way, and the field's
// path as an error names it. With ids, each element carries an id.
func (s secretInput) value(v any, ids bool) (map[string]any, string) {
	name, out := "", v
	for i, r := range slices.Backward(s.path) {
		if i < len(s.path)-1 {
			switch kind(r.Type) {
			case reflect.Slice:
				if ids {
					out.(map[string]any)["id"] = 5
				}
				out, name = []any{out}, "[0]."+name
			case reflect.Map:
				out, name = map[string]any{"entry": out}, ".entry."+name
			default:
				name = "." + name
			}
		}
		out, name = map[string]any{r.Name: out}, r.Name+name
	}
	return out.(map[string]any), name
}

func kind(t reflect.Type) reflect.Kind {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t.Kind()
}

func isList(t reflect.Type) bool { return kind(t) == reflect.Slice }

// secretInputs returns the fields of rules that output masks and a caller
// could set.
func secretInputs(rules []ak.FieldRule, path []ak.FieldRule) []secretInput {
	var out []secretInput
	for _, r := range rules {
		at := append(slices.Clone(path), r)
		switch {
		case r.ReadOnly:
		case r.Secret, r.Masked, slices.ContainsFunc(handlers.SecretKeys(), func(k string) bool { return strings.EqualFold(k, r.Name) }):
			out = append(out, secretInput{at})
		default:
			out = append(out, secretInputs(r.Fields, at)...)
		}
	}
	return out
}

// AK-79680: no write tool sends the mask of tool output as a secret. Every
// secret field of every served write tool is refused by name with no request,
// and the text says that omitting the field keeps the stored value only where
// it does.
func TestWrite_SecretMaskRefused(t *testing.T) {
	var requests atomic.Int32
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(backend.Close)
	hc := retryablehttp.NewClient()
	hc.RetryMax, hc.Logger = 0, nil
	srv := server.NewMCPServer("mcp-alkira", "test")
	if err := RegisterWrite(srv, providerFor(&ak.AlkiraClient{Client: hc, URI: backend.URL + "/api", HostHeader: uniqueHost(), TenantNetworkId: "7", Authorization: "api-key test"})); err != nil {
		t.Fatal(err)
	}
	untested := toolNames(t, srv)
	served := func(name string) {
		i := slices.Index(untested, name)
		if i < 0 {
			t.Fatalf("%s is not served", name)
		}
		untested = slices.Delete(untested, i, i+1)
	}
	refused := func(tool string, args map[string]any, field string, keeps bool) {
		t.Helper()
		r := callWrite(t, srv, tool, args)
		if !r.IsError || r.Code != "invalid_arguments" || !strings.Contains(r.Text, field+maskRefused) {
			t.Errorf("%s %s: isError=%v code=%q text=%q", tool, field, r.IsError, r.Code, r.Text)
		} else if strings.Contains(r.Text, omitKeeps) != keeps {
			t.Errorf("%s %s: says omitting keeps the value: %v, want %v: %s", tool, field, !keeps, keeps, r.Text)
		}
		if n := requests.Swap(0); n != 0 {
			t.Errorf("%s %s: %d requests sent", tool, field, n)
		}
	}

	families := 0
	for _, f := range writeFamilies {
		served(f.Name + "_create")
		served(f.Name + "_update")
		served(f.Name + "_delete")
		secrets := secretInputs(f.rules(), nil)
		if len(secrets) > 0 {
			families++
		}
		id := "7"
		if r := callWrite(t, srv, f.Name+"_update", map[string]any{"id": id}); strings.Contains(r.Text, "id must be a UUID") {
			id = "7f000000-0000-4000-8000-000000000007"
		}
		for _, s := range secrets {
			if s.field().Set {
				t.Errorf("%s: secret list %s changes through add, which this test and validateInput do not cover", f.Name, s.field().Name)
			}
			values := []any{"***", "***\n", " *** "}
			if isList(s.field().Type) {
				values = append(values, []any{"***"}, []any{"real-key", "***"})
			}
			nested := slices.ContainsFunc(s.path[:len(s.path)-1], func(r ak.FieldRule) bool { return isList(r.Type) || kind(r.Type) == reflect.Map })
			for _, v := range values {
				body, name := s.value(v, false)
				refused(f.Name+"_create", map[string]any{"body": body}, name, false)
				patch, name := s.value(v, false)
				refused(f.Name+"_update", map[string]any{"id": id, "patch": patch}, name, !nested)
				if nested {
					patch, name := s.value(v, true)
					refused(f.Name+"_update", map[string]any{"id": id, "patch": patch}, name, idMatched(f.Descriptor, s))
				}
			}
		}
	}
	if families < 7 {
		t.Errorf("%d families with secret fields, want at least 7", families)
	}

	served("credential_create")
	served("credential_update")
	served("credential_delete")
	kept := []string{"ftntfw.alkiraAdminPassword", "pan.licenseKey", "paninstance.authCode"}
	for _, k := range ak.CredentialKinds() {
		rules, err := k.Rules()
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range secretInputs(rules, nil) {
			for _, v := range []string{"***", "***\n", " *** "} {
				body, name := s.value(v, false)
				cred := map[string]any{k.Type: body}
				refused("credential_create", map[string]any{"name": "c", "credential": cred}, "credential."+k.Type+": "+name, false)
				if k.Update {
					refused("credential_update", map[string]any{"id": "c-1", "credential": cred}, "credential."+k.Type+": "+name, slices.Contains(kept, k.Type+"."+name))
				}
			}
		}
	}

	served("tenant_network_validate") // takes no secret
	if len(untested) > 0 {
		t.Errorf("write tools with no mask check in this test: %v", untested)
	}
}

// idMatched reports whether s is below lists only and an update merges each by
// element id.
func idMatched(d ak.Descriptor, s secretInput) bool {
	path := ""
	for _, r := range s.path[:len(s.path)-1] {
		path = strings.TrimPrefix(path+"."+r.Name, ".")
		if kind(r.Type) == reflect.Map {
			return false
		}
		if isList(r.Type) {
			if !slices.Contains(d.IDMatchedArrays, path) {
				return false
			}
			path += "[]"
		}
	}
	return true
}

// A value with asterisks that is not the whole mask is a real secret.
func TestWrite_SecretWithAsterisksSent(t *testing.T) {
	for _, secret := range []string{"****", "**", "a***b", "***x"} {
		s := specNamed("connector_versa_sdwan")
		e := newFamilyEnv(t, s)
		mustOK(t, s.createCall(t, e, withFields(versaCreate("v1"), map[string]any{"localPublicSharedKey": secret})))
		if got := sentBody(t, e, "POST")["localPublicSharedKey"]; got != secret {
			t.Errorf("sent key %v, want %q", got, secret)
		}
		c := newCredEnv(t)
		c.portal.add("p-1", "api-key", "API_KEY", "key1", nil)
		mustOK(t, c.call("credential_update", map[string]any{"id": "p-1", "credential": map[string]any{"api-key": map[string]any{"apiKey": secret}}}))
		if puts := c.portal.requests("PUT"); len(puts) != 1 || !strings.Contains(puts[0].Body, `"apiKey":"`+secret+`"`) {
			t.Errorf("PUTs %+v, want apiKey %q", puts, secret)
		}
	}
}

// The advice for a listed Cisco edge holds: an edge sent with its id and
// without cloudInitFile keeps the stored file. A new edge needs a real one.
func TestSdwan_CiscoCloudInitMaskRefused(t *testing.T) {
	s := specNamed("connector_cisco_sdwan")
	e := newFamilyEnv(t, s)
	s.put(e, 7, s.stored())
	edges := func(edge map[string]any) map[string]any {
		return map[string]any{"id": "7", "patch": map[string]any{"ciscoEdgeInfo": []any{map[string]any{"id": 5000, "hostName": "renamed"}, edge}}}
	}
	mustRefuse(t, e.call(s.name+"_update", edges(map[string]any{"id": 5001, "cloudInitFile": "***"})), "invalid_arguments",
		"ciscoEdgeInfo[1].cloudInitFile"+maskRefused+omitKeeps+", or send the real secret")
	r := e.call(s.name+"_update", edges(map[string]any{"credentialId": "c2", "hostName": "edge2", "cloudInitFile": "***"}))
	mustRefuse(t, r, "invalid_arguments", "ciscoEdgeInfo[1].cloudInitFile"+maskRefused+"send the real secret")
	if n := len(e.portal.requests()); n != 0 {
		t.Fatalf("%d requests sent", n)
	}
	mustOK(t, e.call(s.name+"_update", edges(map[string]any{"credentialId": "c2", "hostName": "edge2", "cloudInitFile": "#c2"})))
	edge := sentBody(t, e, "PUT")["ciscoEdgeInfo"].([]any)[0].(map[string]any)
	if edge["cloudInitFile"] != "#cloud-config" || edge["hostName"] != "renamed" {
		t.Fatalf("PUT edge = %v", edge)
	}
}
