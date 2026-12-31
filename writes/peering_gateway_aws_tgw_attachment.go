package writes

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	ak "github.com/alkiranet/client-go/tenant"
	"github.com/alkiranet/mcp-alkira/handlers"
)

// PeeringGatewayAwsTgwAttachment is the AWS TGW peering attachment write
// family (TPS /aws-tgw-peering-attachments). No write of
// this family is staged.
var PeeringGatewayAwsTgwAttachment = handlers.WriteFamily[ak.PeeringGatewayAwsTgwAttachmentConfig]{
	Name:       "peering_gateway_aws_tgw_attachment",
	Effects:    handlers.AllLive,
	Noun:       "AWS TGW peering attachment",
	Descriptor: ak.PeeringGatewayAwsTgwAttachmentDescriptor(),
	Volatile:   []string{"state", "failureReason", "awsTgwPeeringAttachmentId"},
	AtOnce:     tgwAttachmentAtOnce,
	CreateNote: "awsTgwId is the id of an AWS TGW peering gateway (peering_gateway_aws_tgw_get_all lists them). The confirmed create acts in AWS at once: the backend requests the peering from AWS in the same call, nothing is saved as pending and no provision step follows; the peer accepts it on its side in AWS. " +
		"type AWS_TRANSIT_GATEWAY, the default, needs peerAwsTgwId and peerAwsRegion of the peer transit gateway and takes no Direct Connect fields; " +
		"AWS_DIRECT_CONNECT_GATEWAY needs peerDirectConnectGatewayId (a lower-case UUID) and at least one IPv4 CIDR in peerAllowedPrefixes, and takes no peerAwsRegion. peerAwsAccountId is the 12-digit peer account. " +
		"Names are unique across peering attachments of every type and hold letters, digits, - and _ only. Accepting or rejecting a peer's invitation is done in the Alkira portal; no tool does it. " +
		"Needs the tenant feature TGW-CONNECTOR.",
	UpdateNote: "name, description and, for a Direct Connect gateway attachment, peerAllowedPrefixes change. " +
		"An update of an AWS_TRANSIT_GATEWAY attachment is one call, applied at once inside Alkira. Every update of a Direct Connect gateway attachment, name and description included, takes two steps: the backend compares peerAllowedPrefixes with the live AWS association and sends AWS a new association proposal when they differ, so any update can change AWS routing at once with no provision step. The preview lists the prefixes the patch adds and removes. " +
		"type, awsTgwId, requestor and the peer account, region, transit gateway and Direct Connect gateway cannot change. Refused with no request while the attachment is DELETING or DELETED.",
	DeleteNote: "Refused by the backend while an AWS TGW connector uses the attachment, a connector marked for deletion included until its deletion is provisioned. " +
		"A rejected or failed attachment is refused too; the backend removes it on its own. The delete removes the peering in AWS at once, and for a Direct Connect gateway attachment its association; the attachment shows DELETING until AWS finishes.",
	UpdateCheck: refuseGoneState("AWS TGW peering attachment"),
	CreateConfirm: &handlers.CreateConfirm{System: "AWS", Preview: []string{
		"External system: AWS. The create requests the AWS peering at once; it takes effect in AWS with no provision step, and nothing is saved as pending. " +
			"A Direct Connect gateway attachment also proposes its peerAllowedPrefixes to AWS.",
		"Undo: delete the attachment with peering_gateway_aws_tgw_attachment_delete, which removes the peering in AWS.",
	}},
	UpdateConfirm: dxUpdateConfirm,
}

// tgwAttachmentAtOnce: TPS calls AWS on every create and delete, and on an
// update of a Direct Connect gateway attachment only
// (TransitGatewayAttachmentServiceImpl.java:554-591).
func tgwAttachmentAtOnce(verb string, stored []byte) string {
	var s struct {
		Type string `json:"type"`
	}
	if verb == "update" && json.Unmarshal(stored, &s) == nil && s.Type != ak.TgwAttachmentTypeDirectConnect {
		return handlers.InternalWrite(verb, stored)
	}
	return handlers.LiveWrite("AWS")(verb, stored)
}

// dxUpdateConfirm returns the preview lines of any update of a stored Direct
// Connect gateway attachment, or nil for another type. TPS compares the
// prefixes with the live AWS association, not with the stored list, and
// sends AWS a proposal when they differ, whatever the patch changes
// (TransitGatewayAttachmentServiceImpl.java:557-590).
func dxUpdateConfirm(patch, stored []byte) ([]string, error) {
	var p map[string]json.RawMessage
	if err := json.Unmarshal(patch, &p); err != nil {
		return nil, err
	}
	var s struct {
		Type     string   `json:"type"`
		Prefixes []string `json:"peerAllowedPrefixes"`
	}
	if err := json.Unmarshal(stored, &s); err != nil {
		return nil, err
	}
	if s.Type != ak.TgwAttachmentTypeDirectConnect {
		return nil, nil
	}
	next := s.Prefixes
	if raw, set := p["peerAllowedPrefixes"]; set {
		next = nil
		if err := json.Unmarshal(raw, &next); err != nil {
			return nil, fmt.Errorf("peerAllowedPrefixes: %w", err)
		}
	}
	return []string{
		"External system: AWS. The backend compares the allowed prefixes with the live AWS association of the Direct Connect gateway, so any update can send AWS a new association proposal at once, and AWS routing changes with no provision step.",
		"Prefixes added: " + listOrNone(setMinus(next, s.Prefixes)) + ".",
		"Prefixes removed: " + listOrNone(setMinus(s.Prefixes, next)) + ".",
	}, nil
}

// setMinus returns the items of a that b does not hold, in order of a.
func setMinus(a, b []string) []string {
	var out []string
	for _, x := range a {
		if !slices.Contains(b, x) && !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}

func listOrNone(l []string) string {
	if len(l) == 0 {
		return "none"
	}
	return strings.Join(l, ", ")
}
