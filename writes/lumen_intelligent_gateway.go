package writes

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	ak "github.com/alkiranet/client-go/tenant"
	"github.com/alkiranet/mcp-alkira/handlers"
)

// LumenIntelligentGateway is the Lumen Intelligent Gateway write family (TPS
// /lumen-intelligent-gateways). Its writes are not staged: the backend
// orders, changes and deletes the gateway in Lumen while it answers. The
// create places a billable order, so it takes two steps as delete does, and
// client-go sends its POST once.
var LumenIntelligentGateway = handlers.WriteFamily[ak.LumenIntelligentGatewayConfig]{
	Name:       "lumen_intelligent_gateway",
	Effects:    handlers.AllLive,
	Noun:       "Lumen Intelligent Gateway",
	Descriptor: ak.LumenIntelligentGatewayDescriptor(),
	// The backend poller moves state and sets nativeId after a create.
	Volatile:          []string{"state", "nativeId"},
	AtOnce:            handlers.LiveWrite("Lumen"),
	InUse:             lumenGatewayInUse,
	CreateDestructive: true,
	DeleteNow:         "asks Lumen to delete the gateway at once and cannot be undone; the gateway shows state DELETING until Lumen finishes.",
	ProvisionNote:     "no effect; the gateway is not provisioned from the portal.",
	CreateNote: "This places a billable order with Lumen at once, under the Lumen billing account billingAccountNumber (lumen_intelligent_gateway_billing_accounts) or, when it is left out, the tenant's default Lumen billing account; nothing is staged and no provision is needed. " +
		"The preview names the billing account, the tier and what is billed. " +
		"The order is sent once and never resent: if its response is lost the outcome is unknown, so read lumen_intelligent_gateway_get_by_name before creating it again. " +
		"name is 1 to 32 of A-Z a-z 0-9 _ ' - and space, and cannot change later. tier sets the bandwidth the gateway's connectors share. billingAccountNumber cannot change after create.",
	UpdateNote: "The backend sends a tier or description change to Lumen at once; nothing is staged. name and billingAccountNumber cannot change. " +
		"The gateway must be PROVISIONED in Lumen. A lower tier is refused while the gateway's connectors use more bandwidth than it allows.",
	DeleteNote: "The backend refuses the delete while a connector or a Lumen interface uses the gateway, " +
		"and for a gateway created in Lumen Connect (external true).",
	CreateConfirm: &handlers.CreateConfirm{
		System:  "Lumen",
		Resolve: lumenGatewayResolve,
		Preview: []string{
			"Region: none; a gateway has no region of its own. Its connectors attach AWS CXPs to it through Lumen on-ramp regions.",
			"Billable: yes. The create places an order with Lumen under this billing account.",
			"Live at once: yes. The backend sends the order to Lumen while it answers; nothing is staged and no provision is needed, and the order cannot be withdrawn by this tool once sent. Deleting the gateway later is a separate Lumen order.",
			"Sent once: the order is never resent. If its response is lost, read lumen_intelligent_gateway_get_by_name before creating it again.",
		},
		Created: lumenGatewayCreated,
		Lost: "The create of Lumen Intelligent Gateway %[1]q was sent, but its response was lost, so the outcome is unknown: Lumen may have taken the billable order. " +
			"Do not create it again. Read it with lumen_intelligent_gateway_get_by_name and name %[1]q first; a gateway in state PENDING is still being confirmed with Lumen. " +
			"If no gateway of that name is listed, the order may still be going through: wait, look the name up again, and do not send the create again until a later lookup or the portal confirms it is absent.",
	},
}

// lumenGatewayResolve names the billing account the order bills to and the
// tier. The account is bound to the code, so a change of the tenant default
// between preview and create refuses the code.
func lumenGatewayResolve(ctx context.Context, client *ak.AlkiraClient, body []byte) ([]string, string, error) {
	var b ak.LumenIntelligentGatewayConfig
	if err := json.Unmarshal(body, &b); err != nil {
		return nil, "", err
	}
	var account, line string
	if b.BillingAccountNumber != nil {
		account = *b.BillingAccountNumber
		if strings.TrimSpace(account) == "" {
			return nil, "", fmt.Errorf("billingAccountNumber is blank; name an account, or leave it out to use the tenant's default Lumen billing account")
		}
		line = fmt.Sprintf("%s (from billingAccountNumber; the backend refuses an account that is not one of this tenant's Lumen billing accounts)", account)
	} else {
		def, err := client.LumenDefaultBillingAccount(ctx)
		switch {
		case err != nil:
			return nil, "", fmt.Errorf("the tenant's default Lumen billing account could not be read (%v); set billingAccountNumber in the body to name the account", err)
		case def == "":
			return nil, "", fmt.Errorf("the tenant has no default Lumen billing account; set billingAccountNumber in the body, or choose a default in the portal settings")
		}
		account = def
		line = fmt.Sprintf("%s (the tenant's default Lumen billing account, since billingAccountNumber is left out)", def)
	}
	return []string{
		"Billing account: " + line + ".",
		"Tier (size): " + b.Tier + ".",
	}, "billingAccount=" + account, nil
}

// lumenGatewayCreated reads the state of the created gateway: on a Lumen
// timeout the backend answers with the gateway PENDING and no native id and
// keeps checking with Lumen (LumenIntelligentGatewayServiceImpl.java:302-309).
func lumenGatewayCreated(body []byte) string {
	var g ak.LumenIntelligentGatewayConfig
	if json.Unmarshal(body, &g) != nil {
		return ""
	}
	state := g.State
	if state == "" {
		state = "none"
	}
	if g.NativeID == "" {
		return fmt.Sprintf("Lumen has not confirmed the order yet (state %s); the backend keeps checking with Lumen. Read it with lumen_intelligent_gateway_get_by_id; do not create it again.", state)
	}
	return fmt.Sprintf("Lumen took the order (Lumen id %s, state %s).", g.NativeID, state)
}

// lumenGatewayInUse names the connectors the stored gateway lists.
func lumenGatewayInUse(raw []byte) string {
	var g ak.LumenIntelligentGatewayConfig
	if json.Unmarshal(raw, &g) != nil || len(g.ConnectorIDs) == 0 {
		return ""
	}
	ids := make([]string, len(g.ConnectorIDs))
	for i, id := range g.ConnectorIDs {
		ids[i] = fmt.Sprint(id)
	}
	return "Lumen Intelligent Gateway connectors with ids " + strings.Join(ids, ", ")
}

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
