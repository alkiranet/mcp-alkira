package writes

import (
	ak "github.com/alkiranet/client-go/tenant"
	"github.com/alkiranet/mcp-alkira/handlers"
)

// ServiceBluecat is the BlueCat service write family (TPS /bluecat-services).
var ServiceBluecat = handlers.WriteFamily[ak.ServiceBluecatConfig]{
	Name:         "service_bluecat",
	Noun:         "BlueCat service",
	Descriptor:   ak.ServiceBluecatDescriptor(),
	ImplicitNote: serviceGroupNote,
	CreateNote: "Each instance is BDDS, with bddsOptions holding a BlueCat BDDS licence credential id, model and version, or EDGE, with edgeOptions holding a BlueCat Edge credential id and version; " +
		"the credentials are created in the Alkira portal or with credential_create (credential_get_all lists credentials), and the body carries no secret. " +
		"globalCidrListId names a global CIDR list tagged BLUECAT in the service's CXP. bddsAnycast and edgeAnycast take one anycast IP and one backup CXP each; a service with both instance types sets both or neither. " +
		"Service names are unique across every service type. billingTags is sent only while the tenant feature BILLING-TAGS is on. Billable once provisioned.",
	UpdateNote: "Instances are matched by id: keep every stored instance in a patch on instances, or remove one with remove.instances. cxp cannot change; segments cannot change once the service has left PENDING, nor the type or model of a provisioned instance. " +
		"Refused with no request while the service is FAILED, SCHEDULED or IN_PROGRESS, or while the network is FAILED and the service was provisioned before.",
	DeleteNote: "A service whose service group a policy, firewall zone or segment resource uses, or that is another BlueCat service's anycast backup, is refused by the backend with its reason.",
}
