// Copyright (C) 2026 Alkira Inc. All Rights Reserved.

package tenant

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"regexp"
	"strings"
)

// Attachment peering types (TPS Defaults.TransitGatewayAttachmentPeeringType);
// an attachment without type is a transit gateway peering.
const (
	TgwAttachmentTypeTransitGateway = "AWS_TRANSIT_GATEWAY"
	TgwAttachmentTypeDirectConnect  = "AWS_DIRECT_CONNECT_GATEWAY"
)

// PeeringGatewayAwsTgwAttachmentConfig is the write model of an AWS TGW
// peering attachment (TPS model/peeringgateway/TransitGatewayAttachment.java).
// An update saves name, description and, for a Direct Connect gateway
// attachment, peerAllowedPrefixes (PeeringGatewayAttachmentServiceImpl.java:98-119);
// TPS refuses a changed type, awsTgwId, peerAwsAccountId or
// peerDirectConnectGatewayId and drops the other peer fields, so they are
// immutable here.
type PeeringGatewayAwsTgwAttachmentConfig struct {
	ID          json.Number `json:"id,omitempty" ak:"readonly"`
	Name        string      `json:"name" ak:"required,maxlen=256,charset=slug,src=TransitGatewayAttachment.java:39-43"`
	Description *string     `json:"description,omitempty" ak:"maxlen=512,charset=name,src=TransitGatewayAttachment.java:48-51"`
	// AwsTgwID is the id of the AWS TGW peering gateway the attachment belongs to.
	AwsTgwID  *int64  `json:"awsTgwId" ak:"required,immutable,min=1,src=TransitGatewayAttachment.java:59-60"`
	Type      *string `json:"type,omitempty" ak:"immutable,enum=AWS_TRANSIT_GATEWAY|AWS_DIRECT_CONNECT_GATEWAY,src=TransitGatewayAttachment.java:70"`
	Requestor *string `json:"requestor,omitempty" ak:"immutable,enum=CXP|PEER,default=CXP,src=peeringGateways/constants.js:18"`
	// PeerAwsAccountID is the 12-digit AWS account of the peer.
	PeerAwsAccountID string  `json:"peerAwsAccountId" ak:"required,immutable,maxlen=12,src=TransitGatewayAttachment.java:78-80"`
	PeerAwsRegion    *string `json:"peerAwsRegion,omitempty" ak:"immutable,trimmed,src=TransitGatewayAttachment.java:81"`
	PeerAwsTgwID     *string `json:"peerAwsTgwId,omitempty" ak:"immutable,trimmed,src=TransitGatewayAttachment.java:72-73"`
	// PeerDirectConnectGatewayID is a lower-case UUID.
	PeerDirectConnectGatewayID *string  `json:"peerDirectConnectGatewayId,omitempty" ak:"immutable,trimmed,src=TransitGatewayAttachment.java:74"`
	PeerAllowedPrefixes        []string `json:"peerAllowedPrefixes,omitempty" ak:"maxitems=200,trimmed,src=TransitGatewayAttachment.java:75-76"`

	InternalName              string          `json:"internalName,omitempty" ak:"readonly"`
	State                     string          `json:"state,omitempty" ak:"readonly"`
	AwsTgwPeeringAttachmentID string          `json:"awsTgwPeeringAttachmentId,omitempty" ak:"readonly"`
	ProposalDetails           json.RawMessage `json:"proposalDetails,omitempty" ak:"readonly"`
	// ProposalStatus is set by TPS; a PUT that carries it would overwrite
	// the stored status (PeeringGatewayAttachmentServiceImpl.java:110-112).
	ProposalStatus string `json:"proposalStatus,omitempty" ak:"readonly"`
	FailureReason  string `json:"failureReason,omitempty" ak:"readonly"`
}

var (
	awsAccountID = regexp.MustCompile(`^[0-9]{12}$`)
	lowerUUID    = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

// checkTgwAttachment applies the TPS rules that span fields
// (TransitGatewayAttachmentValidator.java:25-85): a transit gateway peering
// needs peerAwsTgwId and takes no Direct Connect fields; a Direct Connect
// gateway attachment needs peerDirectConnectGatewayId and at least one IPv4
// CIDR in peerAllowedPrefixes, and takes no peerAwsRegion.
func checkTgwAttachment(body map[string]any) error {
	str := func(k string) string { s, _ := body[k].(string); return s }
	prefixes, _ := body["peerAllowedPrefixes"].([]any)
	var errs []string
	if !awsAccountID.MatchString(str("peerAwsAccountId")) {
		errs = append(errs, "peerAwsAccountId must be a 12-digit number")
	}
	switch str("type") {
	case "", TgwAttachmentTypeTransitGateway:
		if str("peerAwsTgwId") == "" {
			errs = append(errs, "peerAwsTgwId is required for AWS Transit Gateway peering")
		}
		if str("peerDirectConnectGatewayId") != "" {
			errs = append(errs, "peerDirectConnectGatewayId is not allowed for AWS Transit Gateway peering")
		}
		if len(prefixes) > 0 {
			errs = append(errs, "peerAllowedPrefixes is not allowed for AWS Transit Gateway peering")
		}
	case TgwAttachmentTypeDirectConnect:
		if id := str("peerDirectConnectGatewayId"); !lowerUUID.MatchString(id) {
			errs = append(errs, "peerDirectConnectGatewayId must be a lower-case UUID for AWS Direct Connect Gateway peering")
		}
		if len(prefixes) == 0 {
			errs = append(errs, "peerAllowedPrefixes must hold at least one CIDR for AWS Direct Connect Gateway peering")
		}
		for _, p := range prefixes {
			s, _ := p.(string)
			if ip, _, err := net.ParseCIDR(s); err != nil || ip.To4() == nil {
				errs = append(errs, fmt.Sprintf("peerAllowedPrefixes: %q is not an IPv4 CIDR", s))
			}
		}
		if str("peerAwsRegion") != "" {
			errs = append(errs, "peerAwsRegion is not allowed for AWS Direct Connect Gateway peering")
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("%w: %s", ErrInvalidInput, strings.Join(errs, "; "))
	}
	return nil
}

// peeringGatewayAwsTgwAttachmentDescriptor: TPS /aws-tgw-peering-attachments,
// a plain list with no paging. The attachment is not staged: create sends
// the orchestrator request that builds the peering at once
// (TransitGatewayAttachmentServiceImpl.java:160-196), delete sends the
// orchestrator delete and sets DELETING (:490-538), and an update that
// changes the peerAllowedPrefixes of a Direct Connect gateway attachment
// sends the new proposal to AWS (:541-593). A GET by id of a missing id, or
// of an attachment of another type, answers 200 with an empty body
// (:314-322; AbstractPeeringGatewayAttachmentController.java:111). DELETE
// refuses an attachment an AWS TGW connector uses with 400 AK000002
// (:503-509). A duplicate name is refused with 400 constraint.invalid on
// field name (:624-629), a code TPS also gives other field errors, so no
// duplicate signature is set.
var peeringGatewayAwsTgwAttachmentDescriptor = Descriptor{
	Collection:    "aws-tgw-peering-attachments",
	FamilyType:    FamilyCheck{Field: "awsTgwId"},
	EmptyNotFound: true,
	InUse: []Signature{
		{Status: 400, Code: "AK000002", Message: "until associated connector"},
	},
	DocState:   DocStateMissingIsAdded,
	Uniqueness: Uniqueness{Key: "name", Scope: ScopeCollection},
	StateGuard: StateGuardNone,
	Service:    ServiceTPS,
	Paging:     PagingUnpaged,
	CrossCheck: checkTgwAttachment,
	Volatile:   []string{"failureReason", "awsTgwPeeringAttachmentId"},
	Flags: []FlagRule{
		{Flag: "TGW-CONNECTOR", Effect: FlagTypeAvailable, UISource: "src/views/peeringGateways/gatewayLanding.js:24|:84"},
	},
}

// PeeringGatewayAwsTgwAttachmentDescriptor returns the AWS TGW peering attachment write descriptor.
func PeeringGatewayAwsTgwAttachmentDescriptor() Descriptor {
	return peeringGatewayAwsTgwAttachmentDescriptor.clone()
}

// NewPeeringGatewayAwsTgwAttachmentCore returns the write core for AWS TGW peering attachments.
func NewPeeringGatewayAwsTgwAttachmentCore(ac *AlkiraClient) (*Core[PeeringGatewayAwsTgwAttachmentConfig], error) {
	return NewCore[PeeringGatewayAwsTgwAttachmentConfig](ac, peeringGatewayAwsTgwAttachmentDescriptor)
}

// CreatePeeringGatewayAwsTgwAttachment creates an AWS TGW peering
// attachment; TPS requests the peering from AWS at once.
func (ac *AlkiraClient) CreatePeeringGatewayAwsTgwAttachment(ctx context.Context, a *PeeringGatewayAwsTgwAttachmentConfig) (*PeeringGatewayAwsTgwAttachmentConfig, *WriteResult, error) {
	c, err := NewPeeringGatewayAwsTgwAttachmentCore(ac)
	if err != nil {
		return nil, nil, err
	}
	return c.Create(ctx, a, WriteOptions{})
}

// GetPeeringGatewayAwsTgwAttachment reads one AWS TGW peering attachment and its raw body.
func (ac *AlkiraClient) GetPeeringGatewayAwsTgwAttachment(ctx context.Context, id string) (*PeeringGatewayAwsTgwAttachmentConfig, []byte, error) {
	c, err := NewPeeringGatewayAwsTgwAttachmentCore(ac)
	if err != nil {
		return nil, nil, err
	}
	return c.Get(ctx, id)
}

// UpdatePeeringGatewayAwsTgwAttachment applies a merge patch to an AWS TGW peering attachment.
func (ac *AlkiraClient) UpdatePeeringGatewayAwsTgwAttachment(ctx context.Context, id string, patch json.RawMessage) (*PeeringGatewayAwsTgwAttachmentConfig, *WriteResult, error) {
	c, err := NewPeeringGatewayAwsTgwAttachmentCore(ac)
	if err != nil {
		return nil, nil, err
	}
	return c.Update(ctx, id, patch, ListEdits{})
}

// DeletePeeringGatewayAwsTgwAttachment deletes an AWS TGW peering
// attachment; TPS refuses it while an AWS TGW connector uses it.
func (ac *AlkiraClient) DeletePeeringGatewayAwsTgwAttachment(ctx context.Context, id string) (*WriteResult, error) {
	c, err := NewPeeringGatewayAwsTgwAttachmentCore(ac)
	if err != nil {
		return nil, err
	}
	return c.Delete(ctx, id)
}

// ListPeeringGatewayAwsTgwAttachments reads every AWS TGW peering attachment.
func (ac *AlkiraClient) ListPeeringGatewayAwsTgwAttachments(ctx context.Context) ([]PeeringGatewayAwsTgwAttachmentConfig, error) {
	c, err := NewPeeringGatewayAwsTgwAttachmentCore(ac)
	if err != nil {
		return nil, err
	}
	return c.ListPaged(ctx)
}
