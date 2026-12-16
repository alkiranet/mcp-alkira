package writes

import (
	ak "github.com/alkiranet/client-go/tenant"
	"github.com/alkiranet/mcp-alkira/handlers"
)

// ConnectorAzureVnetThirdParty is the Azure VNet third-party connector write
// family (TPS /azure-vnet-third-party-connectors).
var ConnectorAzureVnetThirdParty = handlers.WriteFamily[ak.ConnectorAzureVnetThirdPartyConfig]{
	Name:       "connector_azure_vnet_third_party",
	Noun:       "Azure VNet third-party connector",
	Descriptor: ak.ConnectorAzureVnetThirdPartyDescriptor(),
	Implicit:   func(name string) []string { return []string{name} },
	CreateNote: "Available only while the tenant feature RELEASE-CONNECTOR-AZURE-VNET-3RD-PARTY is on. Connector names are unique across every connector type and group, must not start with ALK- and hold letters, digits, - and _ only. " +
		"azureVnetThirdPartyConnectorAttachmentId names an ACTIVE CXP peering gateway attachment (peering_gateway_cxp_attachment_get_all) that no other connector uses; cxp and the single segment must be the CXP and segment of the attachment's peering gateway. " +
		"staticRoutes holds one prefix list id whose prefixes do not overlap another third-party connector's in the segment. size is SMALL, MEDIUM, LARGE, 2LARGE or 5LARGE. " +
		"billingTags is sent only while the tenant feature BILLING-TAGS is on; scaleGroupId only while SCALE-GROUPS-FOR-CLOUD-CONNECTORS and RELEASE-SCALE-GROUPS-FOR-ATH-BASED-CONNECTORS are on. Billable once provisioned.",
	UpdateNote: "Refused with no request while the connector is FAILED, SCHEDULED or IN_PROGRESS, or while the network is FAILED and the connector was provisioned before. azureVnetThirdPartyConnectorAttachmentId cannot change.",
	DeleteNote: "A connector used by segment resources, policies or other objects is refused as in use. The backend removes the connector's implicit group, named after the connector, with it. The attachment stays; delete it with peering_gateway_cxp_attachment_delete.",
}
