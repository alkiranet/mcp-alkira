package writes

import (
	ak "github.com/alkiranet/client-go/tenant"
	"github.com/alkiranet/mcp-alkira/handlers"
)

// ConnectorArubaEdge is the Aruba EdgeConnect connector write family (TPS /aruba-edge-connectors).
var ConnectorArubaEdge = handlers.WriteFamily[ak.ConnectorArubaEdgeConfig]{
	Name:       "connector_aruba_edge",
	Noun:       "Aruba EdgeConnect connector",
	Descriptor: ak.ConnectorArubaEdgeDescriptor(),
	Implicit:   sdwanImplicit,
	// lastEnabled moves without a user edit.
	Volatile: []string{"lastEnabled"},
	CreateNote: sdwanCreateNote + sdwanVersionNote + " Each instance credentialId names an Aruba EdgeConnect instance credential holding the account key; create it first, in the Alkira portal or with credential_create (credential_get_all lists credentials). " +
		"tunnelProtocol defaults to GRE, which an Azure CXP refuses: set IPSEC there. More than one arubaEdgeVRFMappings entry needs version 9 or later. " +
		"scaleGroupId is sent only while the tenant feature SCALE-GROUPS-FOR-USER-AND-SITES is on.",
	UpdateNote: sdwanUpdateNote("instances") + sdwanVRFImmutableNote + " After an instance is provisioned its accountName, credentialId, hostName and siteTag cannot change; tunnelProtocol cannot change once the connector is provisioned.",
	DeleteNote: sdwanDeleteNote,
}
