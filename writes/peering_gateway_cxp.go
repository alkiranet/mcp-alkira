package writes

import (
	"context"
	"fmt"
	"strings"

	ak "github.com/alkiranet/client-go/tenant"
	"github.com/alkiranet/mcp-alkira/handlers"
)

// PeeringGatewayCxp is the CXP peering gateway write family (TPS
// /cxp-peering-gateways). The backend acts on a create and a delete at
// once: no provision stages them.
var PeeringGatewayCxp = handlers.WriteFamily[ak.PeeringGatewayCxpConfig]{
	Name:       "peering_gateway_cxp",
	Effects:    handlers.Effects{Create: handlers.EffectLive, Update: handlers.EffectInternal, Delete: handlers.EffectLive},
	Noun:       "CXP peering gateway",
	Descriptor: ak.PeeringGatewayCxpDescriptor(),
	InUseRead:  peeringGatewayCxpUsers,
	AtOnce:     cxpGatewayAtOnce,
	CreateNote: "Available only while the tenant feature ATH-ON-AWS-CXP or RELEASE-CONNECTOR-AZURE-VNET-3RD-PARTY is on. The create is not staged for a provision: the backend reserves a /25 from the segment's IP blocks and starts building the gateway at once; state moves from REQUESTED to ACTIVE. " +
		"Names are unique across every peering gateway and hold letters, digits and - only. cloudProvider is AZURE; cloudRegion is an Azure region served by a CXP of the network, and cxp a CXP of the network. " +
		"The backend limits the gateways per network and per segment and CXP.",
	UpdateNote:    "Only name and description change; cxp, cloudProvider, cloudRegion, segment and scaleGroupId cannot change. The update is applied at once inside Alkira.",
	DeleteNote:    "Refused by the backend while Azure VNet connectors or third-party connector attachments use the gateway. The delete is not staged: the backend starts removing the gateway at once (state DELETING), with no provision.",
	ProvisionNote: "no effect; the gateway is removed without a provision.",
	CreateConfirm: &handlers.CreateConfirm{System: "Azure", Preview: []string{
		"External system: Azure transit hub. The create reserves a /25 from the segment's IP blocks and requests the gateway build at once; it takes effect with no provision step, and nothing is saved as pending.",
		"Undo: delete the gateway with peering_gateway_cxp_delete, which starts the teardown of the transit hub.",
	}},
}

// cxpGatewayAtOnce: an update only saves the row; a create and a delete
// build and remove the Azure transit hub
// (CXPPeeringGatewayServiceImpl.java:573-596).
func cxpGatewayAtOnce(verb string, stored []byte) string {
	if verb == "update" {
		return handlers.InternalWrite(verb, stored)
	}
	return handlers.LiveWrite("Azure")(verb, stored)
}

// peeringGatewayCxpUsers names the attachments and Azure VNet connectors
// that use gateway id; TPS refuses the delete while any exists
// (CXPPeeringGatewayServiceImpl.java:513-525).
func peeringGatewayCxpUsers(ctx context.Context, client *ak.AlkiraClient, id string) (string, error) {
	var users []string
	atts, err := client.ListPeeringGatewayCxpAttachments(ctx, id)
	if err != nil {
		return "", err
	}
	for _, a := range atts {
		users = append(users, fmt.Sprintf("attachment %q (id %s)", a.Name, a.ID))
	}
	vnets, err := client.ListConnectorAzureVnetPaged(ctx)
	if err != nil {
		return "", err
	}
	for _, c := range vnets {
		if c.CXPPeeringGatewayID != nil && fmt.Sprint(*c.CXPPeeringGatewayID) == id {
			users = append(users, fmt.Sprintf("Azure VNet connector %q (id %s)", c.Name, c.ID))
		}
	}
	return strings.Join(users, ", "), nil
}

// PeeringGatewayCxpAttachment is the CXP peering gateway attachment write
// family (TPS /azure-vnet-third-party-connector-attachments). Attachments
// are saved and deleted at once; no provision applies.
var PeeringGatewayCxpAttachment = handlers.WriteFamily[ak.PeeringGatewayCxpAttachmentConfig]{
	Name:       "peering_gateway_cxp_attachment",
	Effects:    handlers.AllInternal,
	Noun:       "CXP peering gateway attachment",
	Descriptor: ak.PeeringGatewayCxpAttachmentDescriptor(),
	InUseRead:  peeringGatewayCxpAttachmentUsers,
	AtOnce:     handlers.InternalWrite,
	CreateNote: "Available only while the tenant feature RELEASE-CONNECTOR-AZURE-VNET-3RD-PARTY is on. Saved at once; no provision step applies. Records a customer VNet that peers with a CXP peering gateway; the attachment starts REQUESTED and turns ACTIVE once the VNet owner completes the peering on the Azure side. " +
		"Names are unique among attachments and hold letters, digits, - and _ only. vnetId is the Azure resource id of the VNet and is unique among attachments. A gateway holds at most 50 attachments.",
	UpdateNote:    "Applies at once. cxpPeeringGatewayId cannot change; vnetId changes only while the attachment is REQUESTED.",
	DeleteNote:    "Refused by the backend while a third-party connector uses the attachment, and unless the attachment is REQUESTED, REJECTED or READY_TO_DELETE. The delete is not staged: the backend removes the attachment at once.",
	ProvisionNote: "no effect; attachments are not provisioned.",
}

// peeringGatewayCxpAttachmentUsers names the third-party connectors that use
// attachment id (AzureVNETThirdPartyConnectorAttachmentServiceImpl.java:238-246).
func peeringGatewayCxpAttachmentUsers(ctx context.Context, client *ak.AlkiraClient, id string) (string, error) {
	core, err := ak.NewConnectorAzureVnetThirdPartyCore(client)
	if err != nil {
		return "", err
	}
	conns, err := core.ListPaged(ctx)
	if err != nil {
		return "", err
	}
	var users []string
	for _, c := range conns {
		if c.AzureVnetThirdPartyConnectorAttachmentID != nil && fmt.Sprint(*c.AzureVnetThirdPartyConnectorAttachmentID) == id {
			users = append(users, fmt.Sprintf("Azure VNet third-party connector %q (id %s)", c.Name, c.ID))
		}
	}
	return strings.Join(users, ", "), nil
}
