package registry

import (
	"context"
	"encoding/json"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	ak "github.com/alkiranet/client-go/tenant"
	"github.com/alkiranet/mcp-alkira/handlers"
	"github.com/alkiranet/mcp-alkira/internal/testfamily"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

func TestFamilies_EffectsDeclaredExactlyForUnprovisioned(t *testing.T) {
	for _, f := range writeFamilies {
		if f.Descriptor.Provisionable != f.effects.IsZero() {
			t.Errorf("write family %s: Provisionable %v but Effects %+v", f.Name, f.Descriptor.Provisionable, f.effects)
		}
	}
}

// The declared effect must say what the write result already tells the model.
// billing_tag and connector_ipsec_tunnel_profile have no AtOnce sentence, so
// their effect is checked only to be a valid unprovisioned one.
func TestFamilies_EffectsMatchResultText(t *testing.T) {
	for _, f := range writeFamilies {
		if f.Descriptor.Provisionable {
			continue
		}
		for _, verb := range []string{"create", "update", "delete"} {
			eff := f.effects.Of(verb)
			if eff != handlers.EffectLive && eff != handlers.EffectInternal {
				t.Errorf("%s_%s: effect %q", f.Name, verb, eff)
				continue
			}
			if f.atOnce == nil {
				if eff != handlers.EffectInternal {
					t.Errorf("%s_%s: %q declared but the family has no result sentence", f.Name, verb, eff)
				}
				continue
			}
			text := f.atOnce(verb)
			switch eff {
			case handlers.EffectLive:
				if !strings.Contains(text, "took effect in") {
					t.Errorf("%s_%s: live, result says %q", f.Name, verb, text)
				}
			case handlers.EffectInternal:
				if !strings.HasPrefix(text, "It was applied at once inside Alkira") {
					t.Errorf("%s_%s: internal, result says %q", f.Name, verb, text)
				}
			}
		}
	}
}

func TestFamilies_OnlyLumenGatewayBillable(t *testing.T) {
	for _, f := range writeFamilies {
		if f.billable != (f.Name == "lumen_intelligent_gateway") {
			t.Errorf("%s: billable %v", f.Name, f.billable)
		}
	}
}

func TestEffects_Of(t *testing.T) {
	e := handlers.Effects{Create: handlers.EffectLive, Update: handlers.EffectInternal, Delete: handlers.EffectStaged}
	for verb, want := range map[string]handlers.Effect{"create": handlers.EffectLive, "update": handlers.EffectInternal, "delete": handlers.EffectStaged, "get": ""} {
		if got := e.Of(verb); got != want {
			t.Errorf("Of(%q) = %q, want %q", verb, got, want)
		}
	}
	if e.IsZero() || !(handlers.Effects{}).IsZero() {
		t.Error("IsZero wrong")
	}
}

// listTools decodes the tools/list answer of srv.
func listTools(t *testing.T, srv *server.MCPServer) []mcp.Tool {
	t.Helper()
	var res struct {
		Tools []mcp.Tool `json:"tools"`
	}
	if err := json.Unmarshal(call(t, srv, "tools/list", nil), &res); err != nil {
		t.Fatal(err)
	}
	return res.Tools
}

func mustPipeline(t *testing.T) *handlers.WritePipeline {
	t.Helper()
	return newPipeline(t, handlers.WithConfirmKey(make([]byte, 32)))
}

// allTools returns every tool Register and RegisterWrite serve.
func allTools(t *testing.T) []mcp.Tool {
	t.Helper()
	srv := server.NewMCPServer("mcp-alkira", "test")
	if err := Register(srv, noClient); err != nil {
		t.Fatal(err)
	}
	if err := RegisterWrite(srv, noClient, handlers.WithConfirmKey(make([]byte, 32))); err != nil {
		t.Fatal(err)
	}
	return listTools(t, srv)
}

func TestToolMeta_Pinned(t *testing.T) {
	m, err := ToolMeta(allTools(t))
	if err != nil {
		t.Fatal(err)
	}
	ref := func(read, arg string) *ObjectRef { return &ObjectRef{IDArg: "id", ReadTool: read, ReadIDArg: arg} }
	for name, want := range map[string]Meta{
		"group_create":                               {Family: "group", Verb: "create", Effect: "staged"},
		"group_delete":                               {Family: "group", Verb: "delete", Effect: "staged", TwoStep: true, ObjectRef: ref("group_get_by_id", "groupId")},
		"billing_tag_create":                         {Family: "billing_tag", Verb: "create", Effect: "internal"},
		"billing_tag_update":                         {Family: "billing_tag", Verb: "update", Effect: "internal", ObjectRef: ref("billing_tag_get_by_id", "tagId")},
		"lumen_intelligent_gateway_create":           {Family: "lumen_intelligent_gateway", Verb: "create", Effect: "live", Billable: true, TwoStep: true},
		"lumen_intelligent_gateway_update":           {Family: "lumen_intelligent_gateway", Verb: "update", Effect: "live", ObjectRef: ref("lumen_intelligent_gateway_get_by_id", "lumenIntelligentGatewayId")},
		"connector_lumen_intelligent_gateway_create": {Family: "connector_lumen_intelligent_gateway", Verb: "create", Effect: "staged"},
		"peering_gateway_cxp_create":                 {Family: "peering_gateway_cxp", Verb: "create", Effect: "live", TwoStep: true},
		"peering_gateway_cxp_update":                 {Family: "peering_gateway_cxp", Verb: "update", Effect: "internal", ObjectRef: ref("peering_gateway_cxp_get_by_id", "peeringGatewayId")},
		"peering_gateway_aws_tgw_attachment_update":  {Family: "peering_gateway_aws_tgw_attachment", Verb: "update", Effect: "live", TwoStep: true, ObjectRef: ref("peering_gateway_aws_tgw_attachment_get_by_id", "attachmentId")},
		"azure_vnm_update":                           {Family: "azure_vnm", Verb: "update", Effect: "live", TwoStep: true, ObjectRef: ref("azure_vnm_get_by_id", "id")},
		"credential_create":                          {Family: "credential", Verb: "create", Effect: "internal"},
		"credential_update":                          {Family: "credential", Verb: "update", Effect: "internal", ObjectRef: ref("credential_get_by_id", "id")},
		"credential_delete":                          {Family: "credential", Verb: "delete", Effect: "internal", TwoStep: true, ObjectRef: ref("credential_get_by_id", "id")},
		"tenant_network_validate":                    {Effect: "read"},
		"group_get_by_id":                            {Effect: "read"},
	} {
		got, ok := m[name]
		if !ok {
			t.Errorf("%s: no metadata", name)
			continue
		}
		if got.SecretFields == nil {
			t.Errorf("%s: SecretFields is nil", name)
		}
		got.SecretFields = nil
		if got.ObjectRef != nil {
			r := *got.ObjectRef
			r.RestPath, r.TypeFrom, r.TypeSegments = "", nil, nil
			got.ObjectRef = &r
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s = %+v %+v, want %+v %+v", name, got, got.ObjectRef, want, want.ObjectRef)
		}
	}
	for name, want := range map[string]string{
		"group_delete":                         "/tenantnetworks/{tenantNetworkId}/groups/{id}",
		"billing_tag_update":                   "/tags/{id}",
		"connector_azure_express_route_update": "/v1/tenantnetworks/{tenantNetworkId}/azure-express-route-connectors/{id}",
		"credential_delete":                    "/credentials/{type}/meta/{id}",
		"credential_update":                    "/credentials/{type}/meta/{id}",
	} {
		if r := m[name].ObjectRef; r == nil || r.RestPath != want {
			t.Errorf("%s objectRef = %+v, want restPath %q", name, r, want)
		}
	}
	del, upd := m["credential_delete"].ObjectRef, m["credential_update"].ObjectRef
	if del == nil || upd == nil {
		t.Fatal("credential objectRef missing")
	}
	if del.TypeFrom == nil || *del.TypeFrom != (TypeFrom{Arg: "type"}) {
		t.Errorf("credential_delete typeFrom = %+v", del.TypeFrom)
	}
	if upd.TypeFrom == nil || *upd.TypeFrom != (TypeFrom{SingleKeyOf: "credential"}) {
		t.Errorf("credential_update typeFrom = %+v", upd.TypeFrom)
	}
	if !reflect.DeepEqual(upd.TypeSegments, del.TypeSegments) {
		t.Errorf("typeSegments differ: update %v, delete %v", upd.TypeSegments, del.TypeSegments)
	}
	if r := m["group_delete"].ObjectRef; r.TypeFrom != nil || r.TypeSegments != nil {
		t.Errorf("group_delete has type fields: %+v", r)
	}
}

// credentialSegments is the URL segment of every credential type, by schema key.
var credentialSegments = map[string]string{
	"akamai-prolexic": "akamai-prolexic", "api-key": "api-key", "arubaedgeconnect": "arubaedgeconnect",
	"awsvpc": "awsvpc", "azurevnet": "azurevnet", "bluecat-bdds-instance-license": "bluecat-bdds-instance-license",
	"bluecat-edge-instance": "bluecat-edge-instance", "chkpfw": "chkpfw", "chkpfw-instance": "chkpfw-instance",
	"chkpfw-management-server": "chkpfw-management-server", "cisco-ftdv-fw": "cisco-ftdv-fw",
	"cisco-ftdv-fw-instance": "cisco-ftdv-fw-instance", "ciscosdwan": "ciscosdwan", "f5-lb-instance": "f5-lb-instance",
	"f5-lb-registration": "f5-lb-registration", "ftnt-sdwan-connector-instance": "ftnt-sdwan-connector-instance",
	"ftntfw": "ftntfw", "ftntfw-instance": "ftntfw-instance", "gcpvpc": "gcpvpc", "infoblox": "infoblox",
	"infoblox-grid-master": "infoblox-grid-master", "infoblox-instance": "infoblox-instance",
	"infoblox-join-token": "infoblox-join-token", "keypair": "keypair", "ldap": "ldap",
	"meraki-sdwan-connector-instance": "meraki-sdwan-connector-instance", "ocivcn": "ocivcn", "pan": "pan",
	"paninstance": "paninstance", "pan-masterkey": "pan-masterkey", "pan-registration": "pan-registration",
	"prisma-sdwan-connector-instance": "prisma-sdwan-connector-instance",
	"vmware-sdwan-connector-instance": "vmware-sdwan-connector-instance",
}

// restPath must name the URL the write pipeline's own pre-GET sends.
func TestRestPath_MatchesPipelineGET(t *testing.T) {
	tools := allTools(t)
	m, err := ToolMeta(tools)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]mcp.Tool{}
	for _, tl := range tools {
		byName[tl.Name] = tl
	}
	specs := map[string]familySpec{}
	for _, s := range familySpecs {
		specs[s.name] = s
	}
	for _, f := range writeFamilies {
		if f.Name == testfamily.Family.Name {
			continue
		}
		t.Run(f.Name, func(t *testing.T) {
			s, ok := specs[f.Name]
			if !ok {
				s = familySpec{name: f.Name, f: f, coll: f.Descriptor.Collection, notFound: fault{status: 404, body: `{"code":"AK000003","message":"not found"}`}}
				for _, r := range f.Descriptor.Flags {
					if r.Effect == ak.FlagTypeAvailable {
						s.flags = append(append(s.flags, r.Flag), r.AnyOf...)
					}
				}
			}
			id := "7"
			if p, _ := byName[f.Name+"_update"].InputSchema.Properties["id"].(map[string]any); p["pattern"] != "^[0-9]+$" {
				id = "00000000-0000-4000-8000-000000000007"
			}
			e := newFamilyEnv(t, s)
			if s.stored != nil {
				s.put(e, 7, s.stored())
			}
			field := "description"
			patch, _ := byName[f.Name+"_update"].InputSchema.Properties["patch"].(map[string]any)
			if props, _ := patch["properties"].(map[string]any); props[field] == nil {
				field = "name"
			}
			r := e.call(f.Name+"_update", map[string]any{"id": id, "patch": map[string]any{field: "x"}})
			want := "/api" + strings.NewReplacer("{tenantNetworkId}", "7", "{id}", id).Replace(restPath(f.Descriptor))
			var gets []string
			for _, req := range e.portal.requests() {
				if req.Method == "GET" {
					gets = append(gets, req.Path)
				}
			}
			if !slices.Contains(gets, want) {
				t.Errorf("restPath %s not among the GETs %v (result %.200q)", want, gets, r.Text)
			}
		})
	}

	segs := m["credential_update"].ObjectRef.TypeSegments
	seg := func(key string) string {
		if s, ok := segs[key]; ok {
			return s
		}
		return key
	}
	var delTypes []string
	updBodies := map[string]map[string]any{}
	for _, tl := range tools {
		switch tl.Name {
		case "credential_update":
			cred, _ := tl.InputSchema.Properties["credential"].(map[string]any)
			props, _ := cred["properties"].(map[string]any)
			for k, v := range props {
				updBodies[k] = fillCredential(v.(map[string]any))
			}
		case "credential_delete":
			typ, _ := tl.InputSchema.Properties["type"].(map[string]any)
			enum, _ := typ["enum"].([]any)
			for _, v := range enum {
				delTypes = append(delTypes, v.(string))
			}
		}
	}
	if len(updBodies) == 0 || len(delTypes) == 0 {
		t.Fatalf("credential kinds: update %d, delete %v", len(updBodies), delTypes)
	}
	for _, k := range delTypes {
		if _, ok := credentialSegments[k]; !ok {
			t.Errorf("credential type %s missing from credentialSegments", k)
		}
	}
	firstCredPath := func(p *credPortal) string {
		for _, r := range p.requests("") {
			if strings.HasPrefix(r.Path, "/api/credentials/") {
				return r.Path
			}
		}
		return ""
	}
	check := func(tool, key string, args map[string]any) {
		e := newCredEnv(t)
		r := e.call(tool, args)
		path := firstCredPath(e.portal)
		want := "/api/credentials/" + credentialSegments[key] + "/"
		if !strings.HasPrefix(path, want) {
			t.Errorf("%s %s: first credentials path %q, want prefix %q (result %q)", tool, key, path, want, r.Text)
		}
		if got := seg(key); got != credentialSegments[key] {
			t.Errorf("typeSegments[%s] = %q, want %q", key, got, credentialSegments[key])
		}
	}
	for k, body := range updBodies {
		check("credential_update", k, map[string]any{"id": "9", "expires": 1999999999, "credential": map[string]any{k: body}})
	}
	for _, k := range delTypes {
		check("credential_delete", k, map[string]any{"id": "9", "type": k})
	}
}

// fillCredential returns a credential body that sets every property of
// schema: an enum's first value, else a string every pattern accepts.
func fillCredential(schema map[string]any) map[string]any {
	body := map[string]any{}
	props, _ := schema["properties"].(map[string]any)
	for name, p := range props {
		if enum, ok := p.(map[string]any)["enum"].([]any); ok {
			body[name] = enum[0]
			continue
		}
		body[name] = "Abc123def456GHI7"
	}
	return body
}

// Fails when a family or tool set is added without the facts ToolMeta needs.
func TestToolMeta_EveryWriteToolComplete(t *testing.T) {
	tools := allTools(t)
	m, err := ToolMeta(tools)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]mcp.Tool{}
	for _, tl := range tools {
		byName[tl.Name] = tl
	}
	if len(m) != len(tools) {
		t.Fatalf("%d metas for %d tools", len(m), len(tools))
	}
	noReadTool := map[string]bool{}
	for _, f := range writeFamilies {
		noReadTool[f.Name] = f.noReadTool
	}
	placeholder := regexp.MustCompile(`\{[^}]*\}`)
	writes := 0
	for _, tl := range tools {
		got := m[tl.Name]
		if got.SecretFields == nil {
			t.Errorf("%s: SecretFields nil", tl.Name)
		}
		if isReadOnly(tl) {
			if got.Family != "" || got.Verb != "" || got.Effect != handlers.EffectRead || got.ObjectRef != nil || got.TwoStep || got.Billable {
				t.Errorf("read tool %s: %+v", tl.Name, got)
			}
			continue
		}
		if tl.Name == "tenant_network_validate" {
			if got.Family != "" || got.Verb != "" || got.Effect != handlers.EffectRead || got.ObjectRef != nil || got.TwoStep {
				t.Errorf("tenant_network_validate: %+v", got)
			}
			continue
		}
		writes++
		if got.Family == "" || tl.Name != got.Family+"_"+got.Verb || !slices.Contains([]string{"create", "update", "delete"}, got.Verb) {
			t.Errorf("%s: family %q verb %q", tl.Name, got.Family, got.Verb)
		}
		if !slices.Contains([]handlers.Effect{handlers.EffectStaged, handlers.EffectInternal, handlers.EffectLive}, got.Effect) {
			t.Errorf("%s: effect %q", tl.Name, got.Effect)
		}
		if _, ok := tl.InputSchema.Properties["confirmCode"]; got.TwoStep != ok {
			t.Errorf("%s: twoStep %v, confirmCode property %v", tl.Name, got.TwoStep, ok)
		}
		if got.Billable && got.Verb != "create" {
			t.Errorf("%s: billable on %s", tl.Name, got.Verb)
		}
		r := got.ObjectRef
		if got.Verb == "create" {
			if r != nil {
				t.Errorf("%s: objectRef %+v on create", tl.Name, r)
			}
			continue
		}
		if r == nil {
			t.Errorf("%s: no objectRef", tl.Name)
			continue
		}
		if _, ok := tl.InputSchema.Properties[r.IDArg]; !ok {
			t.Errorf("%s: idArg %q is not a property", tl.Name, r.IDArg)
		}
		read, ok := byName[r.ReadTool]
		if noReadTool[got.Family] {
			if r.ReadTool != "" || r.ReadIDArg != "" {
				t.Errorf("%s: family without read tools has readTool %q readIdArg %q", tl.Name, r.ReadTool, r.ReadIDArg)
			}
		} else if !ok || !isReadOnly(read) {
			t.Errorf("%s: readTool %q is not a registered read tool", tl.Name, r.ReadTool)
		} else if !slices.Equal(read.InputSchema.Required, []string{r.ReadIDArg}) {
			t.Errorf("%s: readTool %s requires %v, readIdArg %q", tl.Name, r.ReadTool, read.InputSchema.Required, r.ReadIDArg)
		}
		if !strings.HasPrefix(r.RestPath, "/") || strings.Count(r.RestPath, "{id}") != 1 {
			t.Errorf("%s: restPath %q", tl.Name, r.RestPath)
		}
		for _, p := range placeholder.FindAllString(r.RestPath, -1) {
			if p != "{id}" && p != "{tenantNetworkId}" && (p != "{type}" || got.Family != "credential") {
				t.Errorf("%s: restPath %q has %s", tl.Name, r.RestPath, p)
			}
		}
		hasType := strings.Contains(r.RestPath, "{type}")
		if (r.TypeFrom != nil) != hasType {
			t.Errorf("%s: typeFrom %+v with restPath %q", tl.Name, r.TypeFrom, r.RestPath)
		}
		if !hasType && r.TypeSegments != nil {
			t.Errorf("%s: typeSegments without {type}", tl.Name)
		}
		if r.TypeFrom != nil {
			arg := r.TypeFrom.Arg + r.TypeFrom.SingleKeyOf
			if (r.TypeFrom.Arg == "") == (r.TypeFrom.SingleKeyOf == "") {
				t.Errorf("%s: typeFrom %+v sets not exactly one source", tl.Name, r.TypeFrom)
			} else if _, ok := tl.InputSchema.Properties[arg]; !ok {
				t.Errorf("%s: typeFrom %q is not a property", tl.Name, arg)
			}
		}
	}
	if writes < 3*len(writeFamilies) {
		t.Errorf("%d write tools for %d families", writes, len(writeFamilies))
	}
}

func TestToolMeta_RefusesUnprovisionedFamilyWithoutEffects(t *testing.T) {
	f := testfamily.Family
	f.Name, f.Descriptor.Provisionable, f.Effects = "widget_at_once", false, handlers.Effects{}
	saved := writeFamilies
	t.Cleanup(func() { writeFamilies = saved })
	w := family(f)
	w.noReadTool = true
	writeFamilies = append(slices.Clone(saved), w)
	srv := server.NewMCPServer("t", "0")
	w.register(srv, noClient, mustPipeline(t))
	_, err := ToolMeta(listTools(t, srv))
	if err == nil || !strings.Contains(err.Error(), "write family widget_at_once") {
		t.Fatalf("err = %v", err)
	}
}

func TestToolMeta_RefusesProvisionedFamilyWithEffects(t *testing.T) {
	f := testfamily.Family
	f.Name, f.Descriptor.Provisionable, f.Effects = "widget_staged", true, handlers.AllLive
	saved := writeFamilies
	t.Cleanup(func() { writeFamilies = saved })
	w := family(f)
	w.noReadTool = true
	writeFamilies = append(slices.Clone(saved), w)
	srv := server.NewMCPServer("t", "0")
	w.register(srv, noClient, mustPipeline(t))
	_, err := ToolMeta(listTools(t, srv))
	if err == nil || !strings.Contains(err.Error(), "write family widget_staged") {
		t.Fatalf("err = %v", err)
	}
}

func TestToolMeta_UnknownWriteToolRefused(t *testing.T) {
	_, err := ToolMeta([]mcp.Tool{mcp.NewTool("frobnicate_widget"), mcp.NewTool("group_frobnicate")})
	if err == nil || !strings.Contains(err.Error(), "frobnicate_widget") || !strings.Contains(err.Error(), "group_frobnicate") {
		t.Fatalf("err = %v", err)
	}
}

func TestToolMeta_SecretFieldsPinned(t *testing.T) {
	m, err := ToolMeta(allTools(t))
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string][]string{
		"group_create":                 {},
		"billing_tag_create":           {},
		"connector_ipsec_create":       {"/body/sites/*/presharedKeys"},
		"connector_ipsec_update":       {},
		"connector_ipsec_adv_create":   {"/body/gateways/*/tunnels/*/preSharedKey"},
		"connector_cisco_sdwan_update": {"/patch/ciscoEdgeInfo/*/cloudInitFile"},
		"connector_versa_sdwan_create": {"/body/localPublicSharedKey", "/body/remotePublicSharedKey"},
		"service_zscaler_create":       {"/body/ipsecConfiguration/preSharedKey"},
		"health_probe_create":          {"/body/parameters/uri"},
		"health_probe_update":          {"/patch/parameters/uri"},
		"group_delete":                 {},
	} {
		if got := m[name].SecretFields; !slices.Equal(got, want) {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if !slices.Contains(m["credential_create"].SecretFields, "/credential/awsvpc/ec2SecretKey") ||
		!slices.Contains(m["credential_update"].SecretFields, "/credential/awsvpc/ec2SecretKey") {
		t.Error("credential secrets missing")
	}
}

// schemaAt returns the schema node path names in tool, "*" standing for the
// items of an array or the additionalProperties of a map.
func schemaAt(tool mcp.Tool, path string) (map[string]any, bool) {
	segs := strings.Split(strings.TrimPrefix(path, "/"), "/")
	node, ok := tool.InputSchema.Properties[segs[0]].(map[string]any)
	for _, seg := range segs[1:] {
		if !ok {
			return nil, false
		}
		if seg == "*" {
			if items, isMap := node["items"].(map[string]any); isMap {
				node = items
				continue
			}
			node, ok = node["additionalProperties"].(map[string]any)
			continue
		}
		props, _ := node["properties"].(map[string]any)
		node, ok = props[seg].(map[string]any)
	}
	return node, ok
}

func TestToolMeta_SecretFieldsResolveInSchema(t *testing.T) {
	tools := allTools(t)
	m, err := ToolMeta(tools)
	if err != nil {
		t.Fatal(err)
	}
	listed := 0
	for _, tl := range tools {
		got := m[tl.Name].SecretFields
		if !slices.IsSorted(got) || len(slices.Compact(slices.Clone(got))) != len(got) {
			t.Errorf("%s: secretFields %q not sorted and distinct", tl.Name, got)
		}
		for _, p := range got {
			listed++
			if !strings.HasPrefix(p, "/") || strings.HasSuffix(p, "/") || strings.HasSuffix(p, "/*") {
				t.Errorf("%s: malformed secret path %q", tl.Name, p)
				continue
			}
			if _, ok := schemaAt(tl, p); !ok {
				t.Errorf("%s: secret path %q is not in the input schema", tl.Name, p)
			}
		}
	}
	if listed == 0 {
		t.Fatal("no secret path listed for any tool")
	}
}

// secretRule is one secret field of a rule tree: its path below the
// argument, and whether a create must take it (write-only or masked).
type secretRule struct {
	path  string
	input bool
}

// secretRules lists the secret rules of rules below prefix: Secret,
// WriteOnly, Masked or a URL key, arrays and maps adding "/*". It does not
// descend below a secret rule, whose whole value is secret.
func secretRules(rules []ak.FieldRule, urlKeys []string, prefix string) []secretRule {
	var out []secretRule
	for _, r := range rules {
		p := prefix + "/" + r.Name
		url := slices.ContainsFunc(urlKeys, func(k string) bool { return strings.EqualFold(k, r.Name) })
		if r.Secret || r.WriteOnly || r.Masked || url {
			out = append(out, secretRule{path: p, input: r.WriteOnly || r.Masked || url})
			continue
		}
		for t := r.Type; t != nil; {
			switch t.Kind() {
			case reflect.Pointer:
				t = t.Elem()
				continue
			case reflect.Slice, reflect.Array:
				if t.Elem().Kind() != reflect.Uint8 {
					p += "/*"
					t = t.Elem()
					continue
				}
			case reflect.Map:
				p += "/*"
				t = t.Elem()
				continue
			}
			break
		}
		out = append(out, secretRules(r.Fields, urlKeys, p)...)
	}
	return out
}

// covered reports whether path or one of its ancestors is in list.
func covered(list []string, path string) bool {
	for p := path; p != ""; p = p[:max(strings.LastIndex(p, "/"), 0)] {
		if slices.Contains(list, p) {
			return true
		}
	}
	return false
}

func TestToolMeta_EveryWriteOnlyOrMaskedRuleListed(t *testing.T) {
	tools := allTools(t)
	m, err := ToolMeta(tools)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]mcp.Tool{}
	for _, tl := range tools {
		byName[tl.Name] = tl
	}
	// check asserts that every secret rule a tool's arg takes is listed, and
	// that a create body takes every write-only, masked and URL field.
	check := func(tool, arg string, rules []secretRule, mustTake bool) {
		tl, ok := byName[tool]
		if !ok {
			t.Errorf("%s: not registered", tool)
			return
		}
		got := m[tool].SecretFields
		for _, r := range rules {
			p := arg + r.path
			_, inSchema := schemaAt(tl, p)
			if mustTake && r.input && !inSchema {
				t.Errorf("%s: write-only or masked field %s is not in the schema", tool, p)
			}
			if inSchema && !covered(got, p) {
				t.Errorf("%s: secret field %s not in secretFields %q", tool, p, got)
			}
		}
	}
	seen := 0
	for _, f := range writeFamilies {
		rules := secretRules(f.rules(), f.urlKeys, "")
		seen += len(rules)
		check(f.Name+"_create", "/body", rules, true)
		for _, arg := range []string{"/patch", "/add", "/remove"} {
			check(f.Name+"_update", arg, rules, false)
		}
	}
	for _, k := range ak.CredentialKinds() {
		kr, err := k.Rules()
		if err != nil {
			t.Fatalf("credential type %s: %v", k.Type, err)
		}
		rules := secretRules(kr, nil, "")
		seen += len(rules)
		check("credential_create", "/credential/"+k.Type, rules, true)
		check("credential_update", "/credential/"+k.Type, rules, false)
	}
	if seen == 0 {
		t.Fatal("no secret rule found in any family")
	}
}

func TestSecretPaths_Branches(t *testing.T) {
	obj := func(props map[string]any) map[string]any {
		return map[string]any{"type": "object", "properties": props}
	}
	node := obj(map[string]any{
		"token": map[string]any{"type": "string"},
		"tags":  map[string]any{"type": "object", "additionalProperties": obj(map[string]any{"pin": map[string]any{"type": "string"}})},
		"probe": obj(map[string]any{"URI": map[string]any{"type": "string"}}),
	})
	rules := []ak.FieldRule{
		{Name: "token", Secret: true},
		{Name: "tags", Fields: []ak.FieldRule{{Name: "pin", Masked: true}}},
		{Name: "probe", Fields: []ak.FieldRule{{Name: "URI"}}},
	}
	got, err := secretPaths(node, rules, []string{"uri"}, "/body")
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(got)
	if want := []string{"/body/probe/URI", "/body/tags/*/pin", "/body/token"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if _, err := secretPaths(obj(map[string]any{"stray": map[string]any{}}), rules, nil, "/body"); err == nil || !strings.Contains(err.Error(), "/body/stray") {
		t.Errorf("err = %v", err)
	}
	if got := sortedPaths(nil); got == nil || len(got) != 0 {
		t.Errorf("sortedPaths(nil) = %#v", got)
	}
}

// inProcessTools returns srv's tools/list answer as HandleMessage returns it,
// without a JSON round trip, the way an embedding program reads it.
func inProcessTools(t *testing.T, srv *server.MCPServer) []mcp.Tool {
	t.Helper()
	resp, ok := srv.HandleMessage(context.Background(), json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)).(mcp.JSONRPCResponse)
	if !ok {
		t.Fatal("tools/list did not answer with a result")
	}
	res, ok := resp.Result.(mcp.ListToolsResult)
	if !ok {
		t.Fatalf("tools/list result is %T", resp.Result)
	}
	return res.Tools
}

func TestToolMeta_InProcessToolsMatchDecoded(t *testing.T) {
	srv := server.NewMCPServer("mcp-alkira", "test")
	if err := Register(srv, noClient); err != nil {
		t.Fatal(err)
	}
	if err := RegisterWrite(srv, noClient, handlers.WithConfirmKey(make([]byte, 32))); err != nil {
		t.Fatal(err)
	}
	in, err := ToolMeta(inProcessTools(t, srv))
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := ToolMeta(allTools(t))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(in, decoded) {
		for name, m := range decoded {
			if !reflect.DeepEqual(in[name], m) {
				t.Errorf("%s: in-process %+v, decoded %+v", name, in[name], m)
			}
		}
	}
	if len(in["connector_ipsec_create"].SecretFields) == 0 {
		t.Error("connector_ipsec_create: no secretFields in-process")
	}
}

func TestToolMeta_RawSchemaErrors(t *testing.T) {
	ann := mcp.ToolAnnotation{ReadOnlyHint: mcp.ToBoolPtr(false)}
	bad := mcp.NewToolWithRawSchema("group_create", "", json.RawMessage(`{"type":`))
	bad.Annotations = ann
	both := mcp.NewToolWithRawSchema("group_update", "", json.RawMessage(`{"type":"object","properties":{"id":{"type":"string"}}}`))
	both.InputSchema.Properties = map[string]any{"id": map[string]any{"type": "string"}}
	both.Annotations = ann
	_, err := ToolMeta([]mcp.Tool{bad, both})
	if err == nil || !strings.Contains(err.Error(), "group_create") || !strings.Contains(err.Error(), "group_update") {
		t.Fatalf("err = %v", err)
	}
}

func TestToolMeta_WriteToolWithoutValueArgumentRefused(t *testing.T) {
	ann := mcp.ToolAnnotation{ReadOnlyHint: mcp.ToBoolPtr(false)}
	tl := func(name, schema string) mcp.Tool {
		x := mcp.NewToolWithRawSchema(name, "", json.RawMessage(schema))
		x.Annotations = ann
		return x
	}
	_, err := ToolMeta([]mcp.Tool{
		tl("group_create", `{"type":"object","properties":{}}`),
		tl("group_update", `{"type":"object","properties":{"id":{"type":"string"}}}`),
		tl("credential_create", `{"type":"object","properties":{"name":{"type":"string"}}}`),
		tl("credential_update", `{"type":"object","properties":{"id":{"type":"string"}}}`),
	})
	for _, name := range []string{"group_create", "group_update", "credential_create", "credential_update"} {
		if err == nil || !strings.Contains(err.Error(), "write tool "+name+":") {
			t.Errorf("%s not refused: %v", name, err)
		}
	}
}

func TestToolMeta_RefusesFamilyWithoutReadTool(t *testing.T) {
	f := testfamily.Family
	f.Name = "widget_unread"
	saved := writeFamilies
	t.Cleanup(func() { writeFamilies = saved })
	writeFamilies = append(slices.Clone(saved), family(f))
	srv := server.NewMCPServer("t", "0")
	family(f).register(srv, noClient, mustPipeline(t))
	tools := listTools(t, srv)
	_, err := ToolMeta(tools)
	for _, name := range []string{"widget_unread_update", "widget_unread_delete"} {
		if err == nil || !strings.Contains(err.Error(), "write tool "+name+": read tool widget_unread_get_by_id") {
			t.Errorf("%s not refused: %v", name, err)
		}
	}

	twoArgs := mcp.NewTool("widget_unread_get_by_id", mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithString("a", mcp.Required()), mcp.WithString("b", mcp.Required()))
	_, err = ToolMeta(append(tools, twoArgs))
	if err == nil || !strings.Contains(err.Error(), "write tool widget_unread_update: read tool widget_unread_get_by_id") {
		t.Errorf("two required arguments not refused: %v", err)
	}
}

func TestToolMeta_UnknownArgumentRefused(t *testing.T) {
	tools := allTools(t)
	for _, name := range []string{"group_create", "group_update", "group_delete", "credential_create", "credential_update", "credential_delete"} {
		t.Run(name, func(t *testing.T) {
			changed := slices.Clone(tools)
			i := slices.IndexFunc(changed, func(x mcp.Tool) bool { return x.Name == name })
			props := map[string]any{"stray": map[string]any{"type": "string"}}
			for k, v := range changed[i].InputSchema.Properties {
				props[k] = v
			}
			changed[i].InputSchema.Properties = props
			_, err := ToolMeta(changed)
			if err == nil || !strings.Contains(err.Error(), "write tool "+name+": argument stray") {
				t.Errorf("err = %v", err)
			}
		})
	}
}

func TestSecretValuePaths_Combinators(t *testing.T) {
	str := map[string]any{"type": "string"}
	rules := []ak.FieldRule{{Name: "v"}}
	ok := map[string]any{"type": "object", "properties": map[string]any{
		"v": map[string]any{"oneOf": []any{str, map[string]any{"type": "null"}}},
	}}
	if _, err := secretPaths(ok, rules, nil, "/body"); err != nil {
		t.Errorf("scalar oneOf refused: %v", err)
	}
	for _, comb := range []string{"oneOf", "anyOf", "allOf"} {
		for name, branch := range map[string]map[string]any{
			"properties":           {"type": "object", "properties": map[string]any{"psk": str}},
			"items":                {"type": "array", "items": str},
			"additionalProperties": {"type": "object", "additionalProperties": str},
		} {
			node := map[string]any{"type": "object", "properties": map[string]any{
				"v": map[string]any{comb: []any{str, branch}},
			}}
			if _, err := secretPaths(node, rules, nil, "/body"); err == nil || !strings.Contains(err.Error(), "/body/v") {
				t.Errorf("%s branch with %s: err = %v", comb, name, err)
			}
		}
	}
}

func TestToolMeta_ReadOnlyWriteToolRefused(t *testing.T) {
	var tools []mcp.Tool
	for _, name := range []string{"group_create", "group_update", "group_delete", "credential_create", "credential_update", "credential_delete"} {
		tools = append(tools, mcp.NewTool(name, mcp.WithReadOnlyHintAnnotation(true)))
	}
	_, err := ToolMeta(append(tools, mcp.NewTool("group_get_by_id", mcp.WithReadOnlyHintAnnotation(true))))
	for _, tl := range tools {
		if err == nil || !strings.Contains(err.Error(), "write tool "+tl.Name+": annotated read-only") {
			t.Errorf("%s not refused: %v", tl.Name, err)
		}
	}
}
