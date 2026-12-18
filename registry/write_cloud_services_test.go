package registry

import (
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	ak "github.com/alkiranet/client-go/tenant"
	"github.com/alkiranet/mcp-alkira/handlers"
	"github.com/alkiranet/mcp-alkira/internal/confirm"
	"github.com/alkiranet/mcp-alkira/writes"
)

func init() {
	familySpecs = append(familySpecs, cloudServiceSpecs...)
	rows := func(k, guard, soft string) map[string]string {
		return map[string]string{
			scCRUD:              "TestFamilies_CreateRequestShape TestFamilies_UpdateMerge TestFamilies_DeleteWithCode; " + k,
			scExternalDelete:    "TestFamilies_NotFound TestFamilies_DeleteWithCode",
			scRetryOn429:        "TestWrite_ErrorMapping; CG-W5 (client-go)",
			scImportNonexistent: "TestFamilies_NotFound",
			scWaveCoalescing:    "MA-W13 (ST-03)",
			scRequestFailed:     "MA-W18 (ST-03); TestFamilies_InvalidArgumentsSendNothing",
			scPreflightBlocked:  guard + "; MA-W13 (ST-03)",
			scMissingRequestID:  "MA-W12 (ST-03)",
			scTimeoutPartial:    "TestWrite_Outcomes; MA-W18 (ST-03)",
			scSoftDeleteOff:     soft,
		}
	}
	connector := rows("cloud-services", "TestFamilies_StateGuard (GET /connectors row state)", "TestFamilies_DeletePreview")
	direct := rows("cloud-services", "no state guard: TPS saves and deletes at once", "TestFamilies_DeletePreview (no provision applies)")
	maps.Copy(scenarioRows, map[string]map[string]string{
		"connector_azure_vhub":             connector,
		"connector_azure_vnet_third_party": connector,
		"peering_gateway_cxp":              direct,
		"peering_gateway_cxp_attachment":   direct,
		"service_bluecat":                  rows("cloud-services", "TestFamilies_StateGuard (GET /services row state)", "TestFamilies_DeletePreview"),
		"service_f5_vserver_endpoint":      rows("cloud-services", "no state guard: TPS runs no state check on an endpoint", "TestFamilies_DocState TestFamilies_DeletePreview"),
	})
}

const vhubResource = "/subscriptions/sub-1/resourceGroups/rg-1/providers/Microsoft.Network/virtualHubs/hub-1"

func vhubBody(name string) map[string]any {
	return map[string]any{"name": name, "cxp": "USEAST-AZURE-1", "credentialId": "cred-az", "virtualHubId": vhubResource, "segments": []any{"seg"},
		"vhubRouting": map[string]any{"importFromCXPOptions": map[string]any{"routeImportMode": "ADVERTISE_DEFAULT_ROUTE"}}}
}

func vnet3pBody(name string) map[string]any {
	return map[string]any{"name": name, "cxp": "USEAST-AZURE-1", "segments": []any{"seg"}, "azureVnetThirdPartyConnectorAttachmentId": 41, "staticRoutes": []any{11}}
}

func cpgBody(name string) map[string]any {
	return map[string]any{"name": name, "cxp": "USEAST-AZURE-1", "cloudRegion": "eastus", "segment": "seg"}
}

func cpgAttachBody(name string) map[string]any {
	return map[string]any{"name": name, "cxpPeeringGatewayId": 21, "vnetId": "/subscriptions/sub-2/resourceGroups/rg-2/providers/Microsoft.Network/virtualNetworks/vnet-2"}
}

func bluecatBody(name string) map[string]any {
	return map[string]any{"name": name, "cxp": "USEAST-AZURE-1", "segments": []any{"seg"}, "globalCidrListId": 353, "serviceGroupName": "sg",
		"instances": []any{map[string]any{"type": "BDDS", "bddsOptions": map[string]any{"licenseCredentialId": "c1", "model": "cBDDS50", "version": "9.6.0"}}}}
}

func vserverBody(name string) map[string]any {
	return map[string]any{"name": name, "type": "ELB", "fqdnPrefix": "app1", "portRanges": []any{"443"}, "segment": "seg", "protocol": "TCP",
		"f5ServiceId": 7, "f5ServiceInstanceIds": []any{11}, "snat": "AUTOMAP"}
}

var connNotFound = fault{status: 404, body: `{"code":"AK000003","message":"Could not find connector with id : 404"}`}

// The fake portal soft-deletes an object whose state is not PENDING; CXP
// peering gateways and attachments are hard-deleted, so their stored bodies
// carry no state.
var cloudServiceSpecs = []familySpec{
	{
		name: "connector_azure_vhub", noun: "Azure vHub connector", f: family(writes.ConnectorAzureVhub), coll: "azure-vhub-connectors", connector: "AZURE_VHUB",
		flags: []string{"RELEASE-CONNECTOR-AZURE-VHUB"}, notFound: connNotFound,
		stored: func() map[string]any {
			return withFields(vhubBody("vh7"), map[string]any{"description": "seven", "enabled": true, "size": "SMALL", "billingTags": []any{},
				"implicitGroupId": 62, "primary": true, "segmentIds": []any{3}, "subscriptionId": "sub-1", "resourceGroupName": "rg-1",
				"virtualWanId": "vwan-1", "virtualHubName": "hub-1", "vpnGatewayId": "vpngw-1", "asn": 65515, "lastEnabled": 1763600000})
		},
		create:   vhubBody,
		readOnly: []string{"implicitGroupId", "primary", "segmentIds", "subscriptionId", "resourceGroupName", "virtualWanId", "virtualHubName", "vpnGatewayId", "asn", "lastEnabled"},
		creates: []createCase{
			{[]string{"RELEASE-CONNECTOR-AZURE-VHUB"}, vhubBody("vh1"), withFields(vhubBody("vh1"), map[string]any{"enabled": true, "size": "SMALL"}), nil},
		},
		invalid: map[string]toolCase{
			"trailing space": {},
			"custom prefix": {"_create", map[string]any{"body": withFields(vhubBody("vh1"), map[string]any{"vhubRouting": map[string]any{
				"importFromCXPOptions": map[string]any{"routeImportMode": "ADVERTISE_CUSTOM_PREFIX"}}})}, "prefixListIds"},
			"read-only": {"_update", map[string]any{"id": "7", "patch": map[string]any{"vpnGatewayId": "x"}}, "vpnGatewayId is read-only"},
		},
		previews: []previewCase{
			{"PENDING", []string{`Delete preview for Azure vHub connector "vh7" (id 7).`, "Deployed: no, never deployed (state PENDING).", `Also deleted with it: "vh7".`}},
		},
	},
	{
		name: "connector_azure_vnet_third_party", noun: "Azure VNet third-party connector", f: family(writes.ConnectorAzureVnetThirdParty),
		coll: "azure-vnet-third-party-connectors", connector: "AZURE_VNET_THIRD_PARTY", flags: []string{"RELEASE-CONNECTOR-AZURE-VNET-3RD-PARTY"},
		notFound: connNotFound, invalid: noName("slug"),
		stored: func() map[string]any {
			return withFields(vnet3pBody("tp7"), map[string]any{"description": "seven", "enabled": true, "size": "SMALL", "billingTags": []any{},
				"implicitGroupId": 62, "segmentIds": []any{3}, "cxpPeeringGatewayId": 21, "vnetId": "/subscriptions/sub-2/vnet-2", "primary": true,
				"staticRouteValues": []any{"10.20.0.0/16"}})
		},
		create:   vnet3pBody,
		readOnly: []string{"implicitGroupId", "segmentIds", "cxpPeeringGatewayId", "vnetId", "primary", "staticRouteValues"},
		creates: []createCase{
			{[]string{"RELEASE-CONNECTOR-AZURE-VNET-3RD-PARTY"}, vnet3pBody("tp1"), withFields(vnet3pBody("tp1"), map[string]any{"enabled": true, "size": "SMALL"}), nil},
		},
		previews: []previewCase{
			{"PENDING", []string{`Delete preview for Azure VNet third-party connector "tp7" (id 7).`, `Also deleted with it: "tp7".`}},
		},
	},
	{
		name: "peering_gateway_cxp", noun: "CXP peering gateway", f: family(writes.PeeringGatewayCxp), coll: "cxp-peering-gateways", flags: []string{"ATH-ON-AWS-CXP"},
		notFound: fault{status: 200, body: ""}, invalid: noName("hyphen"),
		stored: func() map[string]any {
			return withFields(cpgBody("cpg7"), map[string]any{"description": "seven", "cloudProvider": "AZURE", "cxpPeeringGatewayId": "ath-7",
				"athId": "ath-7", "segmentId": 3})
		},
		create:   cpgBody,
		readOnly: []string{"cxpPeeringGatewayId", "athId", "segmentId"},
		creates: []createCase{
			{[]string{"ATH-ON-AWS-CXP"}, cpgBody("cpg1"), withFields(cpgBody("cpg1"), map[string]any{"cloudProvider": "AZURE"}), nil},
		},
		inUse: []inUseCase{{fault{status: 400, body: `{"code":"AK000001","message":"Validation failed","errors":[{"code":"constraint.invalid","field":"cpg","message":"CXP peering gateway cpg7 is associated with attachments"}]}`},
			"is associated with attachments"}},
		previews: []previewCase{
			{"", []string{`Delete preview for CXP peering gateway "cpg7" (id 7).`}},
		},
		twoStepCreate: true,
	},
	{
		name: "peering_gateway_cxp_attachment", noun: "CXP peering gateway attachment", f: family(writes.PeeringGatewayCxpAttachment),
		coll: "azure-vnet-third-party-connector-attachments", flags: []string{"RELEASE-CONNECTOR-AZURE-VNET-3RD-PARTY"},
		notFound: fault{status: 200, body: ""}, invalid: noName("slug"),
		stored: func() map[string]any {
			return withFields(cpgAttachBody("att7"), map[string]any{"description": "seven", "internalName": "pga-7"})
		},
		create:   cpgAttachBody,
		readOnly: []string{"internalName"},
		creates:  []createCase{{[]string{"RELEASE-CONNECTOR-AZURE-VNET-3RD-PARTY"}, cpgAttachBody("att1"), cpgAttachBody("att1"), nil}},
		inUse: []inUseCase{{fault{status: 400, body: `{"code":"AK000001","message":"Validation failed","errors":[{"code":"constraint.invalid","field":"attachment","message":"Attachment att7 is used by connector tp7"}]}`},
			"is used by connector"}},
		previews: []previewCase{
			{"", []string{`Delete preview for CXP peering gateway attachment "att7" (id 7).`}},
		},
	},
	{
		name: "service_bluecat", noun: "BlueCat service", f: family(writes.ServiceBluecat), coll: "bluecat-services", service: "BLUECAT",
		notFound: fault{status: 404, body: svcNotFound},
		invalid: map[string]toolCase{
			"trailing space": {},
			"leading space":  {},
			"charset":        {"_create", map[string]any{"body": map[string]any{"name": "a/b"}}, "outside the name character set"},
		},
		stored: func() map[string]any {
			return map[string]any{"name": "bc7", "description": "seven", "state": "PENDING", "size": "SMALL", "cxp": "USEAST-AZURE-1", "segments": []any{"seg"},
				"billingTags": []any{}, "globalCidrListId": 353, "bddsAnycast": map[string]any{"ips": []any{}, "backupCxps": []any{}},
				"serviceGroupName": "sg7", "serviceGroupId": 425, "serviceGroupImplicitGroupId": 61, "licenseType": "BRING_YOUR_OWN",
				"instances": []any{map[string]any{"id": 10, "name": "bdds1", "state": "PENDING", "type": "BDDS",
					"bddsOptions": map[string]any{"licenseCredentialId": "c1", "model": "cBDDS50", "version": "9.6.0"}}}}
		},
		create:   bluecatBody,
		readOnly: []string{"state", "size", "serviceGroupId", "serviceGroupImplicitGroupId", "licenseType"},
		creates:  []createCase{{nil, bluecatBody("bc1"), bluecatBody("bc1"), nil}},
		inUse: []inUseCase{
			{fault{status: 409, body: svcInUse}, "is still referred externally"},
			{fault{status: 400, body: `{"code":"AK000001","message":"Validation failed","errors":[{"code":"constraint.invalid","field":"segments","message":"Bluecat Service 'bc7' cannot be deleted because it is being used as a backup service by Bluecat Service(s) 'bc8 on CXP US-WEST'"}]}`},
				"being used as a backup service"},
			{fault{status: 400, body: `{"code":"AK000002","message":"service with name 'bc7' is associated with segment resources"}`}, "is associated with segment resources"},
		},
		previews: []previewCase{
			{"PENDING", []string{`Delete preview for BlueCat service "bc7" (id 7).`, "Deployed: no, never deployed (state PENDING).",
				`Also deleted with it: its service group "sg7".`}},
		},
	},
	{
		name: "service_f5_vserver_endpoint", noun: "F5 vServer endpoint", f: family(writes.ServiceF5VServerEndpoint), coll: "f5-vserver-endpoints",
		notFound: fault{status: 404, body: `{"code":"AK000003","message":"F5vServerEndPoint with id 404 not found"}`}, invalid: noName("hyphen"),
		stored: func() map[string]any {
			return withFields(vserverBody("vs7"), map[string]any{"description": "seven", "internalName": "f5-elb-7", "f5SegmentId": 3, "state": "PENDING"})
		},
		create:   vserverBody,
		readOnly: []string{"internalName", "f5SegmentId", "state"},
		creates:  []createCase{{nil, vserverBody("vs1"), vserverBody("vs1"), nil}},
		inUse:    []inUseCase{{fault{status: 409, body: `{"code":"AK000001","message":"vServer endpoint vs7 is still referred externally"}`}, "is still referred externally"}},
		previews: []previewCase{
			{"", []string{`Delete preview for F5 vServer endpoint "vs7" (id 7).`}},
		},
	},
}

// The delete preview of a CXP peering gateway, an attachment and an F5 load
// balancer service names the objects that use it, read from their
// collections; a failed read leaves the general in-use line.
func TestCloudServices_DeletePreviewNamesUsers(t *testing.T) {
	page := func(rows string) fault {
		return fault{status: 200, body: `{"data":[` + rows + `],"pagination":{"hits":1}}`}
	}
	for _, c := range []struct {
		family  string
		answers map[string]fault
		want    []string
	}{
		{"peering_gateway_cxp", map[string]fault{
			"azure-vnet-third-party-connector-attachments": {status: 200, body: `[{"id":41,"name":"att-1","cxpPeeringGatewayId":7}]`},
			"azurevnetconnectors":                          page(`{"id":31,"name":"az-1","cxpPeeringGatewayId":7},{"id":32,"name":"az-2","cxpPeeringGatewayId":9}`),
		}, []string{`In use by: attachment "att-1" (id 41), Azure VNet connector "az-1" (id 31).`}},
		{"peering_gateway_cxp_attachment", map[string]fault{
			"azure-vnet-third-party-connectors": page(`{"id":31,"name":"tp-1","azureVnetThirdPartyConnectorAttachmentId":7}`),
		}, []string{`In use by: Azure VNet third-party connector "tp-1" (id 31).`}},
		{"service_f5_lb", map[string]fault{
			"f5-vserver-endpoints": page(`{"id":61,"name":"vs-1","f5ServiceId":7}`),
		}, []string{`In use by: vServer endpoint "vs-1" (id 61).`}},
		{"service_f5_lb", map[string]fault{
			"f5-vserver-endpoints": {status: 500, body: `{"code":"AK000500","message":"unavailable"}`},
		}, []string{"In use: the backend checks some uses"}},
	} {
		t.Run(c.family, func(t *testing.T) {
			s := specNamed(c.family)
			e := newFamilyEnv(t, s)
			s.put(e, 7, s.stored())
			for coll, f := range c.answers {
				e.portal.fail("GET", "/api/tenantnetworks/7/"+coll, f)
			}
			r := e.call(s.name+"_delete", map[string]any{"id": "7"})
			for _, w := range c.want {
				if !strings.Contains(r.Text, w) {
					t.Errorf("preview lacks %q:\n%s", w, r.Text)
				}
			}
			if e.portal.count("DELETE") != 0 {
				t.Fatal("DELETE sent")
			}
		})
	}
}

// cxpCreateCode signs a create code with the key and clock of e, over the
// body as the pipeline hashes it.
func cxpCreateCode(t *testing.T, e *writeEnv, tenant, tool, name string, body map[string]any) string {
	t.Helper()
	b, _ := json.Marshal(body)
	state, err := confirm.StateHash(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	code, _ := e.signer().Issue(tenant, tool, name, state)
	return code
}

// TestCloudServices_CxpGatewayCreateConfirm: LW-1 to LW-3 for the CXP
// peering gateway create. Without confirmCode it sends no POST and returns a
// preview that names the external system; a missing, expired, tampered,
// other-tenant, other-tool, other-name or other-body code is refused with no
// POST; a valid code sends one POST, and the same code again is refused by
// the duplicate-name guard with no POST.
func TestCloudServices_CxpGatewayCreateConfirm(t *testing.T) {
	gatewayCreateConfirm(t, specNamed("peering_gateway_cxp"), "peering_gateway_cxp_attachment_create", "Azure transit hub", map[string]any{"cloudRegion": "westus"})
}

// TestReadonlyWrites_GatewayCreateConfirmMatrix: LW-1 to LW-3 for the AWS TGW
// peering gateway create.
func TestReadonlyWrites_GatewayCreateConfirmMatrix(t *testing.T) {
	gatewayCreateConfirm(t, tgwGatewaySpec, "peering_gateway_aws_tgw_attachment_create", "AWS", map[string]any{"awsRegion": "us-west-2"})
}

func gatewayCreateConfirm(t *testing.T, s familySpec, otherTool, system string, otherBody map[string]any) {
	tool := s.name + "_create"
	e := newFamilyEnv(t, s)
	body := s.createBody("cpg1")

	r := e.call(tool, map[string]any{"body": body})
	code := previewCode(t, r)
	for _, want := range []string{"Create preview for " + s.nounText() + ` "cpg1". Nothing was sent.`, "External system: " + system, "at once", "no provision step", "expires: "} {
		if !strings.Contains(r.Text, want) {
			t.Errorf("preview lacks %q:\n%s", want, r.Text)
		}
	}
	if e.portal.count("POST") != 0 {
		t.Fatal("preview sent a POST")
	}

	tenant := tenantID(e.portal.client())
	tampered := []byte(code)
	tampered[len(tampered)-1] ^= 1
	refusals := map[string]struct {
		args       map[string]any
		code, text string
	}{
		"empty code":   {map[string]any{"body": body, "confirmCode": ""}, "invalid_arguments", "confirmCode must be a non-empty string"},
		"tampered":     {map[string]any{"body": body, "confirmCode": string(tampered)}, handlers.RefusalConfirmMismatch, "does not match this request"},
		"other tenant": {map[string]any{"body": body, "confirmCode": cxpCreateCode(t, e, "https://other.example/api#7", tool, "cpg1", body)}, handlers.RefusalConfirmMismatch, "does not match this request"},
		"other tool":   {map[string]any{"body": body, "confirmCode": cxpCreateCode(t, e, tenant, otherTool, "cpg1", body)}, handlers.RefusalConfirmMismatch, "does not match this request"},
		"delete code":  {map[string]any{"body": body, "confirmCode": cxpCreateCode(t, e, tenant, s.name, "cpg1", body)}, handlers.RefusalConfirmMismatch, "does not match this request"},
		"other name":   {map[string]any{"body": s.createBody("cpg2"), "confirmCode": code}, handlers.RefusalConfirmMismatch, "does not match this request"},
		"other body":   {map[string]any{"body": withFields(body, otherBody), "confirmCode": code}, handlers.RefusalConfirmStale, "does not match this request"},
	}
	for name, c := range refusals {
		t.Run(name, func(t *testing.T) {
			mustRefuse(t, e.call(tool, c.args), c.code, c.text)
			if e.portal.count("POST") != 0 {
				t.Fatal("POST sent")
			}
		})
	}

	e.now = e.now.Add(confirm.Lifetime)
	mustRefuse(t, e.call(tool, map[string]any{"body": body, "confirmCode": code}), handlers.RefusalConfirmExpired, "confirmation code expired")
	if e.portal.count("POST") != 0 {
		t.Fatal("expired code sent a POST")
	}

	code = previewCode(t, e.call(tool, map[string]any{"body": body}))
	r = e.call(tool, map[string]any{"body": body, "confirmCode": code})
	mustOK(t, r)
	if !strings.Contains(r.Text, "Created "+s.nounText()+` "cpg1"`) || e.portal.count("POST") != 1 {
		t.Fatalf("create: %d POST, %s", e.portal.count("POST"), r.Text)
	}
	mustRefuse(t, e.call(tool, map[string]any{"body": body, "confirmCode": code}), "duplicate", `named "cpg1" already exists`)
	if e.portal.count("POST") != 1 {
		t.Fatalf("reused code: %d POST", e.portal.count("POST"))
	}
}

// TestCloudServices_CxpGatewayUpdateOneCall: LW-5. A CXP peering gateway
// update makes no external call, so it takes no confirmation step: one call,
// one PUT.
func TestCloudServices_CxpGatewayUpdateOneCall(t *testing.T) {
	s := specNamed("peering_gateway_cxp")
	e := newFamilyEnv(t, s)
	s.put(e, 7, s.stored())
	for i, patch := range []map[string]any{{"description": "edited"}, {"name": "cpg8"}} {
		r := e.call("peering_gateway_cxp_update", map[string]any{"id": "7", "patch": patch})
		mustOK(t, r)
		if strings.Contains(r.Text, "confirmCode") || e.portal.count("PUT") != i+1 {
			t.Fatalf("patch %v: %d PUT, %s", patch, e.portal.count("PUT"), r.Text)
		}
	}
	mustRefuse(t, e.call("peering_gateway_cxp_update", map[string]any{"id": "7", "patch": map[string]any{"description": "x"}, "confirmCode": "c"}),
		"invalid_arguments", "confirmCode")
	if e.portal.count("PUT") != 2 {
		t.Fatal("PUT sent with an unknown argument")
	}
}

// CG-P.4: with every tenant feature off, a family behind a portal flag
// refuses create, update and delete with no request.
func TestCloudServices_FlagOff(t *testing.T) {
	want := map[string]string{
		"connector_azure_vhub":             "RELEASE-CONNECTOR-AZURE-VHUB",
		"connector_azure_vnet_third_party": "RELEASE-CONNECTOR-AZURE-VNET-3RD-PARTY",
		"peering_gateway_cxp":              "one of the tenant features ATH-ON-AWS-CXP, RELEASE-CONNECTOR-AZURE-VNET-3RD-PARTY",
		"peering_gateway_cxp_attachment":   "RELEASE-CONNECTOR-AZURE-VNET-3RD-PARTY",
		"service_bluecat":                  "", // no portal flag
		"service_f5_vserver_endpoint":      "", // no portal flag
	}
	for _, s := range cloudServiceSpecs {
		flag, ok := want[s.name]
		if !ok {
			t.Errorf("%s: no flag-off case", s.name)
		}
		if flag == "" {
			continue
		}
		t.Run(s.name, func(t *testing.T) {
			s.flags = nil
			e := newFamilyEnv(t, s)
			s.put(e, 7, s.stored())
			for _, r := range []writeResult{
				e.call(s.name+"_create", map[string]any{"body": s.createBody("x1")}),
				e.call(s.name+"_update", map[string]any{"id": "7", "patch": map[string]any{"description": "x"}}),
				e.call(s.name+"_delete", map[string]any{"id": "7"}),
			} {
				mustRefuse(t, r, "not_enabled", flag)
			}
			if n := e.portal.count("POST") + e.portal.count("PUT") + e.portal.count("DELETE"); n != 0 {
				t.Fatalf("%d writes with the flag off", n)
			}
		})
	}
}

// secretName matches property names that can hold a secret value; an id of a
// stored credential is not one.
var secretName = regexp.MustCompile(`(?i)(password|passwd|passphrase|secret|token|psk|credentials?$|(auth|api|access|shared|private|license|registration|pre_?shared|bgp)_?key$)`)

// The models of the live-write and cloud families hold no secret, so a
// property named like one is a field its struct tag does not protect.
func TestCloudServices_NoInlineSecrets(t *testing.T) {
	families := []string{"peering_gateway_aws_tgw", "peering_gateway_aws_tgw_attachment", "zta_profile"}
	for _, s := range cloudServiceSpecs {
		families = append(families, s.name)
	}
	schemas := toolSchemas(t, allWriteServer(t))
	var walk func(path string, s map[string]any)
	walk = func(path string, s map[string]any) {
		props, _ := s["properties"].(map[string]any)
		for name, v := range props {
			if secretName.MatchString(name) {
				t.Errorf("%s.%s looks like a secret", path, name)
			}
			if sub, ok := v.(map[string]any); ok {
				walk(path+"."+name, sub)
			}
		}
		for _, k := range []string{"items", "additionalProperties"} {
			if sub, ok := s[k].(map[string]any); ok {
				walk(path, sub)
			}
		}
	}
	for _, f := range families {
		for _, verb := range []string{"_create", "_update"} {
			tool, ok := schemas[f+verb]
			if !ok {
				t.Fatalf("%s%s is not served", f, verb)
			}
			walk(f+verb, tool.Schema)
		}
	}
	for name, want := range map[string]bool{"peerAuthKey": true, "bgpMd5Password": true, "sharedSecret": true, "credentialId": false, "confirmCode": false} {
		if secretName.MatchString(name) != want {
			t.Errorf("secretName(%s) = %v", name, !want)
		}
	}
}

// The CXP peering gateway and attachment reads need the tenant features
// their writes need: without them, or when the features cannot be read, no
// request is sent. The MCP write kill switch does not stop a read.
func TestCloudServices_GatedReads(t *testing.T) {
	reads := map[string]map[string]any{
		"peering_gateway_cxp_get_all":                {},
		"peering_gateway_cxp_get_by_id":              {"peeringGatewayId": "7"},
		"peering_gateway_cxp_get_by_name":            {"peeringGatewayName": "x"},
		"peering_gateway_cxp_attachment_get_all":     {},
		"peering_gateway_cxp_attachment_get_by_id":   {"attachmentId": "7"},
		"peering_gateway_cxp_attachment_get_by_name": {"attachmentName": "x"},
	}
	const ath, azure3p = `["ATH-ON-AWS-CXP"]`, `["RELEASE-CONNECTOR-AZURE-VNET-3RD-PARTY","` + ak.WriteDisabledFlag + `"]`
	for tool, args := range reads {
		attachment := strings.Contains(tool, "attachment")
		for flags, want := range map[string]string{
			`[]`: "not_enabled", ath: "not_enabled", azure3p: "", "not json": "flags_unavailable",
		} {
			if flags == ath && !attachment {
				want = ""
			}
			client, seen := fakePortal(t, map[string]string{
				"/api/tenantenabledfeatures":                                           flags,
				"/api/tenantnetworks/7/cxp-peering-gateways":                           `[]`,
				"/api/tenantnetworks/7/cxp-peering-gateways/7":                         `{"id":7}`,
				"/api/tenantnetworks/7/azure-vnet-third-party-connector-attachments":   `[]`,
				"/api/tenantnetworks/7/azure-vnet-third-party-connector-attachments/7": `{"id":7}`,
			})
			res := callWrite(t, newServer(providerFor(client)), tool, args)
			paths := slices.DeleteFunc(seen.get(), func(p string) bool { return p == "/api/tenantenabledfeatures" })
			if want == "" {
				if res.IsError || len(paths) != 1 {
					t.Errorf("%s with %s: %+v, requests %v", tool, flags, res, paths)
				}
				continue
			}
			if res.Code != want || len(paths) != 0 {
				t.Errorf("%s with %s: %+v, requests %v, want %s and no request", tool, flags, res, paths, want)
			}
		}
	}
}

// The backend ignores an empty destinationEndpoints and answers success.
func TestCloudServices_F5EndpointClearRefused(t *testing.T) {
	s := specNamed("service_f5_vserver_endpoint")
	e := newFamilyEnv(t, s)
	s.put(e, 7, withFields(s.stored(), map[string]any{"destinationEndpoints": map[string]any{"portRanges": []any{"443"}, "ipAddresses": []any{"10.0.0.4"}}}))
	r := e.call(s.name+"_update", map[string]any{"id": "7", "patch": map[string]any{"destinationEndpoints": nil}})
	mustRefuse(t, r, "invalid_arguments", "destinationEndpoints cannot be cleared once set")
	if e.portal.count("PUT") != 0 {
		t.Fatal("PUT sent")
	}
}
