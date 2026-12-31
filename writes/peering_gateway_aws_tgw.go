package writes

import (
	"encoding/json"
	"fmt"

	ak "github.com/alkiranet/client-go/tenant"
	"github.com/alkiranet/mcp-alkira/handlers"
)

// PeeringGatewayAwsTgw is the AWS TGW peering gateway write family (TPS
// /aws-tgws). TPS acts on AWS at once: no write of this family is staged.
var PeeringGatewayAwsTgw = handlers.WriteFamily[ak.PeeringGatewayAwsTgwConfig]{
	Name:       "peering_gateway_aws_tgw",
	Effects:    handlers.AllLive,
	Noun:       "AWS TGW peering gateway",
	Descriptor: ak.PeeringGatewayAwsTgwDescriptor(),
	Volatile:   []string{"state", "failureReason", "awsTgwId", "providerTransitGatewayId", "awsAccountId"},
	AtOnce:     handlers.LiveWrite("AWS"),
	CreateNote: "The confirmed create acts in AWS at once: the backend orders the AWS transit gateway in the same call, nothing is saved as pending and no provision step follows. The gateway starts in state REQUESTED and turns ACTIVE or FAILED; read it with peering_gateway_aws_tgw_get_by_id. " +
		"Names are unique across peering gateways of every type, CXP peering gateways included, and hold letters, digits, - and _ only. The CXP needs a provisioned connector or service. " +
		"Needs the tenant feature TGW-CONNECTOR.",
	UpdateNote: "Only description changes; the backend writes it to the AWS transit gateway at once. name, cxp, awsRegion and asn cannot change. " +
		"Refused with no request while the gateway is DELETING or DELETED.",
	DeleteNote: "Refused by the backend while the gateway has an attachment that is not DELETED: delete each attachment first with peering_gateway_aws_tgw_attachment_delete " +
		"(peering_gateway_aws_tgw_attachment_get_all with peeringGatewayId lists them), and an attachment an AWS TGW connector uses can be deleted only after that connector's deletion is provisioned. " +
		"The delete removes the AWS transit gateway at once; the gateway shows DELETING until AWS finishes.",
	UpdateCheck: refuseGoneState("AWS TGW peering gateway"),
	CreateConfirm: &handlers.CreateConfirm{System: "AWS", Preview: []string{
		"External system: AWS. The create orders the AWS transit gateway at once; it takes effect in AWS with no provision step, and nothing is saved as pending.",
		"Undo: delete the gateway with peering_gateway_aws_tgw_delete, which removes the AWS transit gateway.",
	}},
}

// refuseGoneState returns an UpdateCheck that refuses an update of an
// object in state DELETING or DELETED: TPS keeps such rows readable until
// its cleanup removes them, and a save on them reaches AWS for an object
// that is going away.
func refuseGoneState(noun string) func(patch []byte) func(stored []byte) error {
	return func([]byte) func(stored []byte) error {
		return func(stored []byte) error {
			var s struct {
				State string `json:"state"`
			}
			_ = json.Unmarshal(stored, &s)
			if s.State == "DELETING" || s.State == "DELETED" {
				return fmt.Errorf("Nothing was sent. The %s is %s; it cannot be updated.", noun, s.State)
			}
			return nil
		}
	}
}
