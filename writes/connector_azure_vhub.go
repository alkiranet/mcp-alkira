package writes

import (
	ak "github.com/alkiranet/client-go/tenant"
	"github.com/alkiranet/mcp-alkira/handlers"
)

// ConnectorAzureVhub is the Azure vHub connector write family (TPS /azure-vhub-connectors).
var ConnectorAzureVhub = handlers.WriteFamily[ak.ConnectorAzureVhubConfig]{
	Name:       "connector_azure_vhub",
	Noun:       "Azure vHub connector",
	Descriptor: ak.ConnectorAzureVhubDescriptor(),
	Implicit:   func(name string) []string { return []string{name} },
	Volatile:   []string{"lastEnabled"},
	CreateNote: "Available only while the tenant feature RELEASE-CONNECTOR-AZURE-VHUB is on. Connector names are unique across every connector type and group and must not start with ALK-. segments holds exactly one segment name, and every connector of one Virtual Hub uses the same segment. " +
		"virtualHubId is the Azure resource id of a Virtual WAN hub that has a VPN gateway; one connector per hub. credentialId is the id of a stored Azure VNet credential with access to the hub's subscription; create it first, in the Alkira portal or with credential_create (credential_get_all lists credentials). " +
		"The backend reads the hub's VPN gateway from Azure while it saves, and refuses the create when the gateway lacks free VPN connections or APIPA addresses. " +
		"vhubRouting.importFromCXPOptions.routeImportMode is ADVERTISE_DEFAULT_ROUTE or ADVERTISE_CUSTOM_PREFIX; the latter needs prefixListIds. " +
		"billingTags is sent only while the tenant feature BILLING-TAGS is on, scaleGroupId only while SCALE-GROUPS-FOR-CLOUD-CONNECTORS is on. Billable once provisioned.",
	UpdateNote: "Refused with no request while the connector is FAILED, SCHEDULED or IN_PROGRESS, or while the network is FAILED and the connector was provisioned before. " +
		"cxp, credentialId, virtualHubId, scaleGroupId and segments cannot change; size can change to SMALL, MEDIUM, LARGE, 2LARGE, 5LARGE or 10LARGE only.",
	DeleteNote: "A connector used by segment resources, policies or other objects is refused as in use. The backend removes the connector's implicit group, named after the connector, with it; the VPN sites and connections on the hub are removed when the deletion is provisioned.",
}
