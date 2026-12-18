package registry

import (
	"maps"
	"strings"
	"testing"

	"github.com/alkiranet/mcp-alkira/writes"
)

func init() {
	familySpecs = append(familySpecs, sdwanEdgeSpecs...)
	for name, k := range map[string]string{"connector_juniper_sdwan": "K47", "connector_meraki_sdwan": "K48",
		"connector_prisma_sdwan": "K49", "connector_akamai_prolexic": "K50"} {
		maps.Copy(scenarioRows, map[string]map[string]string{name: {
			scCRUD:              "TestFamilies_CreateRequestShape TestFamilies_UpdateMerge TestFamilies_DeleteWithCode; " + k + ".1-.6",
			scExternalDelete:    "TestFamilies_NotFound TestFamilies_DeleteWithCode",
			scRetryOn429:        "TestWrite_ErrorMapping; CG-W5 (client-go)",
			scImportNonexistent: "TestFamilies_NotFound TestSdwanEdge_FamilyCheck",
			scWaveCoalescing:    "MA-W13 (ST-03)",
			scRequestFailed:     "MA-W18 (ST-03); TestFamilies_InvalidArgumentsSendNothing",
			scPreflightBlocked:  "TestSdwanEdge_StateGuard TestSdwanEdge_FlagOff; MA-W13 (ST-03)",
			scMissingRequestID:  "MA-W12 (ST-03)",
			scTimeoutPartial:    "TestWrite_Outcomes; MA-W18 (ST-03)",
			scSoftDeleteOff:     "TestSdwanEdge_MarkedRow TestFamilies_DeletePreview",
		}})
	}
	scenarioRows["connector_akamai_prolexic"][scCRUD] = "TestFamilies_CreateRequestShape TestFamilies_UpdateMerge TestFamilies_DeleteWithCode TestSdwanEdge_AkamaiKeptFields; K50.1-.6"
}

const (
	merakiFlag = "RELEASE-CONNECTOR-CISCO-MERAKI-SDWAN"
	akamaiFlag = "AKAMAI-PRO-PHASE-1"
)

func juniperCreate(name string) map[string]any {
	return map[string]any{"name": name, "cxp": "USEAST-AZURE-1", "size": "SMALL", "version": "6.3.0",
		"instances":             []any{map[string]any{"hostName": "ssr1", "registrationKeyCredentialId": "cred-reg"}},
		"juniperSsrVrfMappings": []any{map[string]any{"segmentId": 1207}}}
}

// juniperSent is juniperCreate with the defaults the create sends.
func juniperSent(name string) map[string]any {
	return withFields(juniperCreate(name), map[string]any{"tunnelProtocol": "GRE", "availabilityZone": 1,
		"juniperSsrVrfMappings": []any{map[string]any{"segmentId": 1207, "juniperSsrVrfName": "default", "juniperSsrBgpAsn": 65000, "advertiseOnPremRoutes": true}}})
}

func merakiCreate(name string) map[string]any {
	return map[string]any{"name": name, "cxp": "USEAST-AZURE-1", "size": "SMALL",
		"instances":      []any{map[string]any{"hostName": "vmx1", "credentialId": "cred-mx1"}},
		"segmentOptions": []any{map[string]any{"segmentId": 1207, "merakiBgpAsn": 65020}}}
}

func prismaCreate(name string) map[string]any {
	return map[string]any{"name": name, "cxp": "USEAST-AWS-1", "size": "SMALL",
		"instances":              []any{map[string]any{"hostName": "ion1", "credentialId": "cred-ion1", "ionModel": "ion7108v", "version": "6.4.1"}},
		"prismaSDWANVRFMappings": []any{map[string]any{"segmentId": 1207, "gatewayBgpAsn": 65000, "vrfName": "vrf-a"}}}
}

func akamaiTunnels() []any {
	return []any{
		map[string]any{"ranTunnelDestinationIp": "198.51.100.1", "alkiraOverlayTunnelIp": "169.254.10.1", "akamaiOverlayTunnelIp": "169.254.10.2"},
		map[string]any{"ranTunnelDestinationIp": "198.51.100.2", "alkiraOverlayTunnelIp": "169.254.10.5", "akamaiOverlayTunnelIp": "169.254.10.6"},
		map[string]any{"ranTunnelDestinationIp": "198.51.100.3", "alkiraOverlayTunnelIp": "169.254.10.9", "akamaiOverlayTunnelIp": "169.254.10.10"},
	}
}

func akamaiCreate(name string) map[string]any {
	return map[string]any{"name": name, "cxp": "USEAST-AWS-1", "segments": []any{"seg-a"}, "size": "SMALL",
		"credentialId": "cred-akamai", "akamaiBgpAsn": 32787,
		"byoipOptions":         []any{map[string]any{"byoipId": 71, "routeAdvertisementEnabled": true}},
		"overlayConfiguration": []any{map[string]any{"alkiraPublicIp": "203.0.113.10", "tunnelIps": akamaiTunnels()}}}
}

// akamaiStored keeps an empty description: TPS never stores another one.
func akamaiStored() map[string]any {
	return withFields(jsonRoundTrip(akamaiCreate("c7")), map[string]any{"description": "", "implicitGroupId": 61007, "billingTags": []any{},
		"group": "ALK-INB-INT-GROUP", "enabled": true})
}

var sdwanEdgeSpecs = []familySpec{
	{
		name: "connector_juniper_sdwan", noun: "Juniper SD-WAN connector", f: family(writes.ConnectorJuniperSdwan), coll: "juniper-sdwan-connectors",
		connector: "JUNIPER_SDWAN_SSR", notFound: sdwanNotFound, create: juniperCreate,
		stored:   sdwanStored(juniperSent, "instances", map[string]any{"enabled": true, "lastEnabled": 1763600000}),
		readOnly: []string{"implicitGroupId", "lastEnabled", "state"},
		creates: []createCase{
			{nil, juniperCreate("j1"), juniperSent("j1"), nil},
			{nil, withFields(juniperCreate("j1"), map[string]any{"billingTags": []any{3}}), withFields(juniperSent("j1"), map[string]any{"billingTags": []any{3}}), nil},
		},
		invalid: map[string]toolCase{
			"trailing space": {},
			"ALK- prefix":    {"_create", map[string]any{"body": juniperCreate("ALK-j")}, "name must not start with ALK-"},
			"asn 65001":      {"_create", map[string]any{"body": withFields(juniperCreate("a"), map[string]any{"juniperSsrVrfMappings": []any{map[string]any{"segmentId": 1, "juniperSsrBgpAsn": 65001}}})}, "juniperSsrBgpAsn"},
			"two instances":  {"_create", map[string]any{"body": withFields(juniperCreate("a"), map[string]any{"instances": []any{juniperCreate("a")["instances"].([]any)[0], map[string]any{"hostName": "ssr2", "registrationKeyCredentialId": "r2"}}})}, "instances"},
		},
		inUse:    sdwanEdgeInUse(),
		previews: sdwanPreviews("Juniper SD-WAN connector", ""),
	},
	{
		name: "connector_meraki_sdwan", noun: "Meraki SD-WAN connector", f: family(writes.ConnectorMerakiSdwan), coll: "meraki-sdwan-connectors",
		connector: "MERAKI_SDWAN", notFound: sdwanNotFound, create: merakiCreate, flags: []string{merakiFlag},
		stored:   sdwanStored(merakiCreate, "instances", map[string]any{"enabled": true, "tunnelProtocol": "IPSEC"}),
		readOnly: []string{"implicitGroupId", "state"},
		creates: []createCase{
			{[]string{merakiFlag}, merakiCreate("m1"), merakiCreate("m1"), nil},
			{[]string{merakiFlag}, withFields(merakiCreate("m1"), map[string]any{"billingTags": []any{3}}), merakiCreate("m1"), nil},
			{[]string{merakiFlag, "BILLING-TAGS"}, withFields(merakiCreate("m1"), map[string]any{"billingTags": []any{3}}),
				withFields(merakiCreate("m1"), map[string]any{"billingTags": []any{3}}), []string{"BILLING-TAGS"}},
		},
		invalid: map[string]toolCase{
			"trailing space":  {},
			"ALK- prefix":     {"_create", map[string]any{"body": merakiCreate("ALK-m")}, "name must not start with ALK-"},
			"tunnel GRE":      {"_create", map[string]any{"body": withFields(merakiCreate("a"), map[string]any{"tunnelProtocol": "GRE"})}, "tunnelProtocol"},
			"same credential": {"_create", map[string]any{"body": withFields(merakiCreate("a"), map[string]any{"instances": []any{map[string]any{"hostName": "a", "credentialId": "c"}, map[string]any{"hostName": "b", "credentialId": "c"}}})}, "credentialId"},
			"wanIp":           {"_update", map[string]any{"id": "7", "patch": map[string]any{"instances": []any{map[string]any{"id": 5000, "wanIp": "10.0.0.1"}}}}, "wanIp is read-only"},
		},
		inUse:    sdwanEdgeInUse(),
		previews: sdwanPreviews("Meraki SD-WAN connector", ""),
	},
	{
		name: "connector_prisma_sdwan", noun: "Prisma SD-WAN connector", f: family(writes.ConnectorPrismaSdwan), coll: "prisma-sdwan-connectors",
		connector: "PRISMA_SDWAN", notFound: sdwanNotFound, create: prismaCreate, nameMax: 32,
		stored:   sdwanStored(func(n string) map[string]any { return withVRFDefaults(prismaCreate(n)) }, "instances", map[string]any{"enabled": true, "provisionState": "PENDING"}),
		readOnly: []string{"implicitGroupId", "provisionState", "state"},
		creates: []createCase{
			{nil, prismaCreate("p1"), withVRFDefaults(prismaCreate("p1")), nil},
			{[]string{}, withFields(prismaCreate("p1"), map[string]any{"scaleGroupId": "sg-1", "allowList": []any{"198.51.100.0/24"}}), withVRFDefaults(prismaCreate("p1")), nil},
			{[]string{"SCALE-GROUPS-FOR-USER-AND-SITES"}, withFields(prismaCreate("p1"), map[string]any{"scaleGroupId": "sg-1"}),
				withFields(withVRFDefaults(prismaCreate("p1")), map[string]any{"scaleGroupId": "sg-1"}), []string{"SCALE-GROUPS-FOR-USER-AND-SITES"}},
			{[]string{"RELEASE-CONNECTOR-PRISMA-SDWAN-ALLOW-LIST"}, withFields(prismaCreate("p1"), map[string]any{"allowList": []any{"198.51.100.0/24"}}),
				withFields(withVRFDefaults(prismaCreate("p1")), map[string]any{"allowList": []any{"198.51.100.0/24"}}), []string{"RELEASE-CONNECTOR-PRISMA-SDWAN-ALLOW-LIST"}},
		},
		invalid: withCases(noName("hyphen"), map[string]toolCase{
			"ALK- prefix":  {"_create", map[string]any{"body": prismaCreate("ALK-p")}, "name must not start with ALK-"},
			"GRE on Azure": {"_create", map[string]any{"body": withFields(prismaCreate("a"), map[string]any{"cxp": "USEAST-AZURE-1", "tunnelProtocol": "GRE"})}, "GRE"},
			"two asns": {"_create", map[string]any{"body": withFields(prismaCreate("a"), map[string]any{"prismaSDWANVRFMappings": []any{
				map[string]any{"segmentId": 1, "gatewayBgpAsn": 65000, "vrfName": "a"}, map[string]any{"segmentId": 2, "gatewayBgpAsn": 65001, "vrfName": "b"}}})}, "gatewayBgpAsn"},
		}),
		inUse:    sdwanEdgeInUse(),
		previews: sdwanPreviews("Prisma SD-WAN connector", ""),
	},
	{
		name: "connector_akamai_prolexic", noun: "Akamai Prolexic connector", f: family(writes.ConnectorAkamaiProlexic), coll: "akamai-prolexic-connectors",
		connector: "AKAMAI_PROLEXIC", notFound: sdwanNotFound, create: akamaiCreate, flags: []string{akamaiFlag}, keepsDescription: true,
		stored:   akamaiStored,
		readOnly: []string{"implicitGroupId", "group", "state"},
		creates: []createCase{
			{[]string{akamaiFlag}, akamaiCreate("a1"), akamaiCreate("a1"), nil},
		},
		invalid: map[string]toolCase{
			"trailing space": {},
			"ALK- prefix":    {"_create", map[string]any{"body": akamaiCreate("ALK-a")}, "name must not start with ALK-"},
			"two tunnels":    {"_create", map[string]any{"body": withFields(akamaiCreate("a"), map[string]any{"overlayConfiguration": []any{map[string]any{"alkiraPublicIp": "203.0.113.10", "tunnelIps": akamaiTunnels()[:2]}}})}, "tunnelIps"},
			"asn 65535":      {"_create", map[string]any{"body": withFields(akamaiCreate("a"), map[string]any{"akamaiBgpAsn": 65535})}, "akamaiBgpAsn"},
			"group":          {"_update", map[string]any{"id": "7", "patch": map[string]any{"group": "g"}}, "group is read-only"},
		},
		inUse: append(sdwanEdgeInUse(), inUseCase{
			fault{status: 400, body: `{"code":"AK000001","message":"Validation failed","errors":[{"code":"constraint.invalid","field":"id","message":"Cannot delete Akamai Prolexic Connector that is being used by Application(s)"}]}`},
			"being used by Application(s)"}),
		previews: sdwanPreviews("Akamai Prolexic connector", ""),
	},
}

func sdwanEdgeInUse() []inUseCase {
	return append(sdwanInUse(),
		inUseCase{fault{status: 400, body: `{"code":"AK000002","message":"connector c7 is being used by a policy"}`}, "is being used by a policy"},
		inUseCase{fault{status: 400, body: `{"code":"AK000002","message":"Cannot delete connector 'c7': it is matched by inter-CXP route policy 'p1'. Update or delete that policy first."}`}, "is matched by inter-CXP route policy"})
}

// sdwanEdgeUpdate sends a patch each family accepts on a pending connector.
func sdwanEdgeUpdate(e *writeEnv, s familySpec, id string) writeResult {
	return e.call(s.name+"_update", map[string]any{"id": id, "patch": map[string]any{"enabled": false}})
}

// MA-W5: the D13 guard reads the state from the GET /connectors row.
func TestSdwanEdge_StateGuard(t *testing.T) {
	for _, s := range sdwanEdgeSpecs {
		t.Run(s.name, func(t *testing.T) {
			e := newFamilyEnv(t, s)
			for i, state := range []string{"FAILED", "IN_PROGRESS", "SCHEDULED"} {
				o := s.stored()
				o["state"] = state
				s.put(e, 7+i, o)
				mustRefuse(t, sdwanEdgeUpdate(e, s, string(rune('7'+i))), "state_refused", "its state is "+state)
			}
			o := s.stored()
			o["state"] = "SUCCESS"
			s.put(e, 20, o)
			e.portal.networkState = "FAILED"
			mustRefuse(t, sdwanEdgeUpdate(e, s, "20"), "state_refused", "")
			if e.portal.count("PUT") != 0 {
				t.Fatal("PUT sent on a refused update")
			}
			s.put(e, 21, s.stored())
			mustOK(t, sdwanEdgeUpdate(e, s, "21"))
		})
	}
}

func TestSdwanEdge_MarkedRow(t *testing.T) {
	for _, s := range sdwanEdgeSpecs {
		t.Run(s.name, func(t *testing.T) {
			e := newFamilyEnv(t, s)
			s.put(e, 7, s.stored())
			e.portal.fail("GET", e.portal.base()+"/7", sdwanNotFound)
			mustRefuse(t, sdwanEdgeUpdate(e, s, "7"), "state_refused", "deletion pending provisioning")
			if e.portal.count("PUT") != 0 {
				t.Fatal("PUT sent")
			}
		})
	}
}

// An id whose GET /connectors row has another type is refused with no write.
func TestSdwanEdge_FamilyCheck(t *testing.T) {
	for _, s := range sdwanEdgeSpecs {
		t.Run(s.name, func(t *testing.T) {
			e := newFamilyEnv(t, s)
			e.portal.put(41, s.stored())
			e.portal.connectors = append(e.portal.connectors, map[string]any{"id": 41, "name": "c7", "type": "IP_SEC", "state": "PENDING", "previousState": "PENDING"})
			mustRefuse(t, sdwanEdgeUpdate(e, s, "41"), "family_mismatch", "")
			mustRefuse(t, e.call(s.name+"_delete", map[string]any{"id": "41"}), "family_mismatch", "")
			if e.portal.count("PUT")+e.portal.count("DELETE") != 0 {
				t.Fatal("write sent")
			}
		})
	}
}

// A family behind a portal route flag refuses create, update and delete
// with no write while the flag is off.
func TestSdwanEdge_FlagOff(t *testing.T) {
	for _, s := range sdwanEdgeSpecs {
		if s.flags == nil {
			continue
		}
		t.Run(s.name, func(t *testing.T) {
			flag := s.flags[0]
			s.flags = nil
			e := newFamilyEnv(t, s)
			s.put(e, 7, s.stored())
			for _, r := range []writeResult{
				e.call(s.name+"_create", map[string]any{"body": s.createBody("x1")}),
				sdwanEdgeUpdate(e, s, "7"),
				e.call(s.name+"_delete", map[string]any{"id": "7"}),
			} {
				if !r.IsError || !strings.Contains(r.Text, flag) {
					t.Fatalf("flag off: %s", r.Text)
				}
			}
			if n := e.portal.count("POST") + e.portal.count("PUT") + e.portal.count("DELETE"); n != 0 {
				t.Fatalf("%d writes with the flag off", n)
			}
		})
	}
}

// TPS keeps the stored description, and on a provisioned connector the
// fields of akamaiFrozen, answering 200; the update refuses such a patch
// before the PUT.
func TestSdwanEdge_AkamaiKeptFields(t *testing.T) {
	s := specNamed("connector_akamai_prolexic")
	e := newFamilyEnv(t, s)
	s.put(e, 7, s.stored())
	mustRefuse(t, e.call(s.name+"_update", map[string]any{"id": "7", "patch": map[string]any{"description": "x"}}), "update_refused", "description cannot change")
	mustOK(t, e.call(s.name+"_update", map[string]any{"id": "7", "patch": map[string]any{"size": "MEDIUM", "description": ""}}))
	put := sentBody(t, e, "PUT")
	if put["size"] != "MEDIUM" || put["name"] != "c7" || put["byoipOptions"] == nil || put["group"] != nil || put["implicitGroupId"] != nil {
		t.Fatalf("PUT body = %v", put)
	}

	o := s.stored()
	o["state"] = "SUCCESS"
	s.put(e, 8, o)
	mustRefuse(t, e.call(s.name+"_update", map[string]any{"id": "8", "patch": map[string]any{"size": "MEDIUM", "akamaiBgpAsn": 1}}), "update_refused",
		"size, akamaiBgpAsn cannot change on a provisioned Akamai Prolexic connector")
	if e.portal.count("PUT") != 1 {
		t.Fatalf("PUT count %d, want 1", e.portal.count("PUT"))
	}
	mustOK(t, e.call(s.name+"_update", map[string]any{"id": "8", "patch": map[string]any{"size": "SMALL", "name": "c8",
		"byoipOptions": []any{map[string]any{"byoipId": 72, "routeAdvertisementEnabled": false}}}}))
}

// The read tools return the backend body of each family's collection.
func TestSdwanEdge_Reads(t *testing.T) {
	for _, s := range sdwanEdgeSpecs {
		t.Run(s.name, func(t *testing.T) {
			e := newFamilyEnv(t, s)
			s.put(e, 7, s.stored())
			srv := newServer(providerFor(e.portal.client()))
			res := callTool(t, srv, s.name+"_get_by_id", map[string]any{"connectorId": "7"})
			if res.IsError || !strings.Contains(res.Content[0].Text, `"name":"c7"`) {
				t.Fatalf("get_by_id: %v", res.Content)
			}
			var got bool
			for _, r := range e.portal.requests() {
				got = got || r.Method == "GET" && r.Path == e.portal.base()+"/7"
			}
			if !got {
				t.Fatalf("no GET %s/7: %+v", e.portal.base(), e.portal.requests())
			}
		})
	}
}

// D3: a patch merges into the stored instance of the same id and keeps its
// other fields, and a patch that leaves a stored instance out is refused with
// no PUT.
func TestSdwanEdge_InstancesByID(t *testing.T) {
	for _, s := range sdwanEdgeSpecs {
		if s.name == "connector_akamai_prolexic" {
			continue // no instances
		}
		t.Run(s.name, func(t *testing.T) {
			e := newFamilyEnv(t, s)
			s.put(e, 7, s.stored())
			added := s.createBody("x")["instances"].([]any)[0].(map[string]any)
			added["hostName"] = "added"
			for k := range added {
				if strings.HasSuffix(strings.ToLower(k), "credentialid") {
					added[k] = "cred-added"
				}
			}
			r := e.call(s.name+"_update", map[string]any{"id": "7", "patch": map[string]any{"instances": []any{added}}})
			if !r.IsError || !strings.Contains(r.Text, "5000") || e.portal.count("PUT") != 0 {
				t.Fatalf("patch without stored instance 5000: %d PUT, %+v", e.portal.count("PUT"), r)
			}
			mustOK(t, e.call(s.name+"_update", map[string]any{"id": "7", "patch": map[string]any{"instances": []any{map[string]any{"id": 5000, "hostName": "renamed"}}}}))
			items := sentBody(t, e, "PUT")["instances"].([]any)
			want := s.stored()["instances"].([]any)[0].(map[string]any)
			got := items[0].(map[string]any)
			if len(items) != 1 || got["id"] != float64(5000) || got["hostName"] != "renamed" || got["name"] != nil {
				t.Fatalf("instances = %v", items)
			}
			for k, v := range want {
				if strings.HasSuffix(strings.ToLower(k), "credentialid") && got[k] != v {
					t.Errorf("%s = %v, want the stored %v", k, got[k], v)
				}
			}
		})
	}
}
