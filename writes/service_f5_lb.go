package writes

import (
	"encoding/json"

	ak "github.com/alkiranet/client-go/tenant"
	"github.com/alkiranet/mcp-alkira/handlers"
)

// F5LBService is the F5 load balancer service write family (TPS /f5-lb-services).
var F5LBService = handlers.WriteFamily[ak.F5LBServiceConfig]{
	Name:         "service_f5_lb",
	Noun:         "F5 load balancer service",
	Descriptor:   ak.F5LBServiceDescriptor(),
	ImplicitNote: f5ServiceGroupsNote,
	InUseRead:    f5VServerEndpointUsers,
	CreateNote: "Each instance references an F5 instance credential and, for BRING_YOUR_OWN, an F5 registration credential, created in the Alkira portal or with credential_create (credential_get_all lists credentials); " +
		"globalCidrListId names a global CIDR list tagged F5LB in the service's CXP. Billable once provisioned. " +
		f5FlagNote,
	UpdateNote: "Instances are matched by id: keep every stored instance in a patch on instances, or remove one with remove.instances. " +
		f5InstanceCredentialNote + " " +
		"cxp, globalCidrListId and each instance's credentials, licenseType and deployment.type cannot change. " +
		"Refused with no request while the service is FAILED, SCHEDULED or IN_PROGRESS, or while the network is FAILED and the service was provisioned before. " +
		f5FlagNote,
	DeleteNote: "A service with vServer endpoints, or whose service group a policy uses, is refused by the backend with its reason. The backend deletes each instance's F5 instance credential with the service, so a new service needs new instance credentials; a deployed service keeps them until the deletion is provisioned from the Alkira portal.",
}

// f5FlagNote names the tenant features behind the ILB and BGP fields
// (F5LBServiceLogicImpl.java:912-958).
const f5FlagNote = "ilbServiceGroupName and segmentOptions lbType take effect only while a tenant feature is on: RELEASE-SERVICE-F5LB-AWS-VXLAN-ELB-ILB-SNAT on an AWS CXP, RELEASE-SERVICE-F5LB-ILB on other CXPs; with it off the backend drops the value, and the result lists it as not kept. " +
	"segmentOptions elbBgpOptions is refused unless the tenant feature RELEASE-SERVICE-F5LB-BGP is on, and on an AWS CXP with tunnelProtocol VXLAN; with that feature on, an instance availabilityZone is refused unless a segment sets elbBgpOptions."

// f5InstanceCredentialNote is the credential side effect of removing an F5
// instance (TPS ServiceLogicImpl.java:970-987).
const f5InstanceCredentialNote = "The F5 instance credential is used by its instance only: removing an instance not deployed yet deletes it at once, so re-adding the instance needs a new credential, created in the Alkira portal or with credential_create; " +
	"a deployed instance is marked for deletion and keeps its credential until the next provision removes it."

// serviceGroupNote names the service group, with its implicit group, that
// the backend deletes with an F5 or Infoblox service.
func serviceGroupNote(_ string, raw []byte) string {
	var s struct {
		ServiceGroupName string `json:"serviceGroupName"`
	}
	if json.Unmarshal(raw, &s) != nil || s.ServiceGroupName == "" {
		return ""
	}
	return `its service group "` + s.ServiceGroupName + `"`
}

// f5ServiceGroupsNote adds the ILB service group an F5 service with an ILB
// segment holds (F5LBServiceLogicImpl.java:1310-1324).
func f5ServiceGroupsNote(name string, raw []byte) string {
	var s struct {
		ILB string `json:"ilbServiceGroupName"`
	}
	note := serviceGroupNote(name, raw)
	if json.Unmarshal(raw, &s) == nil && s.ILB != "" && note != "" {
		note += ` and its ILB service group "` + s.ILB + `"`
	}
	return note
}
