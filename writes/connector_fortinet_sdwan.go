package writes

import (
	ak "github.com/alkiranet/client-go/tenant"
	"github.com/alkiranet/mcp-alkira/handlers"
)

// ConnectorFortinetSdwan is the Fortinet SD-WAN connector write family (TPS /ftnt-sdwan-connectors).
var ConnectorFortinetSdwan = handlers.WriteFamily[ak.ConnectorFortinetSdwanConfig]{
	Name:       "connector_fortinet_sdwan",
	Noun:       "Fortinet SD-WAN connector",
	Descriptor: ak.ConnectorFortinetSdwanDescriptor(),
	Implicit:   sdwanImplicit,
	CreateNote: sdwanCreateNote + sdwanInstanceVersionNote + " Each edge credentialId names a Fortinet SD-WAN instance credential, created in the Alkira portal or with credential_create (credential_get_all lists credentials), holding userName (admin), password, licenseType and, for BRING_YOUR_OWN, licenseKey; " +
		"create one per edge first: it is single-use, and the backend deletes it with its deployed edge or connector. The edge licenseType must match the credential's. " +
		"A BRING_YOUR_OWN edge needs serialNumber; the backend drops serialNumber on a PAY_AS_YOU_GO edge. An Azure CXP refuses GRE.",
	UpdateNote: sdwanUpdateNote("instances") + " The backend deletes the credential of a removed deployed edge, so an edge added back needs a new credential; a new hostName is a new edge with a new id and needs a new credential.",
	DeleteNote: sdwanDeleteNote + " The backend deletes the edge credentials of a deployed connector with it, so a new connector needs new ones; the credentials of a never-deployed connector stay until deleted, in the Alkira portal or with credential_delete.",
}
