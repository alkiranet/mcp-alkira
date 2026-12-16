package writes

import (
	ak "github.com/alkiranet/client-go/tenant"
	"github.com/alkiranet/mcp-alkira/handlers"
)

// ConnectorLumenIntelligentGateway is the Lumen Intelligent Gateway
// connector write family (TPS /lumen-intelligent-gateway-connectors): a
// staged connector, saved as pending and provisioned from the portal.
var ConnectorLumenIntelligentGateway = handlers.WriteFamily[ak.ConnectorLumenIntelligentGatewayConfig]{
	Name:       "connector_lumen_intelligent_gateway",
	Noun:       "Lumen Intelligent Gateway connector",
	Descriptor: ak.ConnectorLumenIntelligentGatewayDescriptor(),
	Implicit:   func(name string) []string { return []string{name} },
	// lastEnabled moves without a user edit.
	Volatile: []string{"lastEnabled"},
	CreateNote: "Connector names are unique across every connector type and group, connectors marked for deletion included. cxp is an AWS CXP. " +
		"lumenIntelligentGatewayId is the id of a PROVISIONED Lumen Intelligent Gateway (lumen_intelligent_gateway_get_all); a gateway serves one segment. " +
		"loopbackPrefix is a free /26 from lumen_intelligent_gateway_loopback_subnets, reserved at save. segmentOptions holds exactly one segment. " +
		"Each instance takes an onRampRegion from lumen_intelligent_gateway_on_ramp_regions for the CXP, one not used by another connector of the gateway on that CXP; instance names and onRampRegions are unique in the connector. " +
		"size is the bandwidth of each instance (SMALL 100, MEDIUM 500, LARGE 1000, 2LARGE 2000, 5LARGE 5000, 10LARGE 10000 Mbps); the connectors of a gateway together must fit its tier. " +
		"billingTags is sent only while the tenant feature BILLING-TAGS is on, scaleGroupId only while SCALE-GROUPS-FOR-USER-AND-SITES is on.",
	UpdateNote: "Refused with no request while the connector is FAILED, SCHEDULED or IN_PROGRESS, or while the network is FAILED and the connector was provisioned before. An id of another connector type is refused. " +
		"cxp, lumenIntelligentGatewayId, loopbackPrefix and the segment cannot change, nor scaleGroupId once the connector is provisioned. An instances patch must list the id of every stored instance; an instance without an id is added as a new one. " +
		"An instance's onRampRegion cannot change once the instance left PENDING.",
	DeleteNote: "A connector used by segment resources or other objects is refused as in use. The backend removes the connector's implicit group, named after the connector, with it, and releases the loopback prefix.",
}
