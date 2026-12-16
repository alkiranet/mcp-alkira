// Copyright (C) 2026 Alkira Inc. All Rights Reserved.

package tenant

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
)

// PeeringGatewayCxpConfig is the write model of a CXP peering gateway (TPS
// model/cpg/CXPPeeringGateway.java). The portal form sends name,
// description, cxp, cloudProvider, cloudRegion and segment (karrawa
// peeringGateways/cxpPeeringGatewayManagement/AddCXPPeeringGateway.js).
// The create is not staged: TPS reserves a /25 from the segment and asks
// for the transit hub at once (CXPPeeringGatewayServiceImpl.java:194-345);
// state then moves from REQUESTED to ACTIVE without a provision.
type PeeringGatewayCxpConfig struct {
	ID          json.Number `json:"id,omitempty" ak:"readonly"`
	Name        string      `json:"name" ak:"required,maxlen=256,charset=hyphen,src=CXPPeeringGateway.java:63-67"`
	Description *string     `json:"description,omitempty" ak:"maxlen=512,charset=name,src=CXPPeeringGateway.java:69-72"`
	// CXP, CloudProvider, CloudRegion and Segment cannot change
	// (CXPPeeringGatewayServiceImpl.java:691-711).
	CXP           string `json:"cxp" ak:"required,immutable,src=CXPPeeringGateway.java:74-75"`
	CloudProvider string `json:"cloudProvider,omitempty" ak:"immutable,default=AZURE,enum=AZURE,src=CXPPeeringGateway.java:77-78|CXPPeeringGatewayServiceImpl.java:275-277"`
	// CloudRegion is one of GET /cxp-peering-gateway-regions?cloudProvider=AZURE.
	CloudRegion string `json:"cloudRegion" ak:"required,immutable,src=CXPPeeringGateway.java:80-82"`
	Segment     string `json:"segment" ak:"required,immutable,src=CXPPeeringGateway.java:84-85"`
	// ScaleGroupID is the scale group bucket of the gateway; TPS keeps it in
	// step with the connectors that use the gateway.
	ScaleGroupID *string `json:"scaleGroupId,omitempty" ak:"immutable,src=CXPPeeringGateway.java:99-103"`

	CXPPeeringGatewayID *string         `json:"cxpPeeringGatewayId,omitempty" ak:"readonly"`
	AthID               *string         `json:"athId,omitempty" ak:"readonly"`
	SegmentID           *int64          `json:"segmentId,omitempty" ak:"readonly"`
	State               string          `json:"state,omitempty" ak:"readonly"`
	Metadata            json.RawMessage `json:"metadata,omitempty" ak:"readonly"`
	AutoCreated         *bool           `json:"autoCreated,omitempty" ak:"readonly"`
}

// peeringGatewayCxpDescriptor: TPS answers a GET of a missing id with 200
// and no body (CXPPeeringGatewayServiceImpl.java:426-432). The path serves
// every peering gateway type with no type check, so cloudProvider AZURE
// identifies the family before a write. A DELETE is refused with 400
// constraint.invalid while Azure VNet connectors or third-party attachments
// use the gateway (:502-525); the delete starts the teardown of the transit
// hub (state DELETING) without a provision. TPS checks no tenant feature on
// this path; the flag rule is the portal's.
var peeringGatewayCxpDescriptor = Descriptor{
	Collection:    "cxp-peering-gateways",
	FamilyType:    FamilyCheck{Field: "cloudProvider", Value: "AZURE"},
	EmptyNotFound: true,
	InUse:         []Signature{{Status: 400, Code: "AK000001", FieldCode: "constraint.invalid"}},
	DocState:      DocStatePlainGet,
	Uniqueness:    Uniqueness{Key: "name", Scope: ScopeCollection},
	Service:       ServiceTPS,
	Flags: []FlagRule{
		{AnyOf: []string{"ATH-ON-AWS-CXP", "RELEASE-CONNECTOR-AZURE-VNET-3RD-PARTY"}, Effect: FlagTypeAvailable, UISource: "src/views/peeringGateways/gatewayLanding.js:21-23"},
	},
}

// PeeringGatewayCxpDescriptor returns the CXP peering gateway write descriptor.
func PeeringGatewayCxpDescriptor() Descriptor { return peeringGatewayCxpDescriptor.clone() }

// NewPeeringGatewayCxpCore returns the write core for CXP peering gateways.
func NewPeeringGatewayCxpCore(ac *AlkiraClient) (*Core[PeeringGatewayCxpConfig], error) {
	return NewCore[PeeringGatewayCxpConfig](ac, peeringGatewayCxpDescriptor)
}

// CreatePeeringGatewayCxp creates a CXP peering gateway.
func (ac *AlkiraClient) CreatePeeringGatewayCxp(ctx context.Context, g *PeeringGatewayCxpConfig) (*PeeringGatewayCxpConfig, *WriteResult, error) {
	core, err := NewPeeringGatewayCxpCore(ac)
	if err != nil {
		return nil, nil, err
	}
	return core.Create(ctx, g, WriteOptions{})
}

// GetPeeringGatewayCxp reads one CXP peering gateway and its raw body.
func (ac *AlkiraClient) GetPeeringGatewayCxp(ctx context.Context, id string) (*PeeringGatewayCxpConfig, []byte, error) {
	core, err := NewPeeringGatewayCxpCore(ac)
	if err != nil {
		return nil, nil, err
	}
	return core.Get(ctx, id)
}

// UpdatePeeringGatewayCxp applies a merge patch to a CXP peering gateway;
// TPS changes name and description only.
func (ac *AlkiraClient) UpdatePeeringGatewayCxp(ctx context.Context, id string, patch json.RawMessage) (*PeeringGatewayCxpConfig, *WriteResult, error) {
	core, err := NewPeeringGatewayCxpCore(ac)
	if err != nil {
		return nil, nil, err
	}
	return core.Update(ctx, id, patch, ListEdits{})
}

// DeletePeeringGatewayCxp deletes a CXP peering gateway.
func (ac *AlkiraClient) DeletePeeringGatewayCxp(ctx context.Context, id string) (*WriteResult, error) {
	core, err := NewPeeringGatewayCxpCore(ac)
	if err != nil {
		return nil, err
	}
	return core.Delete(ctx, id)
}

// PeeringGatewayCxpAttachmentConfig is the read and write model of an Azure
// VNet third-party connector attachment to a CXP peering gateway (TPS
// model/azurevnetthirdparty/AzureVNETThirdPartyConnectorAttachment.java).
// It records a customer VNet that peers with the gateway; the customer
// completes the peering on the Azure side, and the attachment turns ACTIVE.
type PeeringGatewayCxpAttachmentConfig struct {
	ID          json.Number `json:"id,omitempty" ak:"readonly"`
	Name        string      `json:"name" ak:"required,maxlen=256,charset=slug,src=AzureVNETThirdPartyConnectorAttachment.java:41-45"`
	Description *string     `json:"description,omitempty" ak:"maxlen=512,charset=description,src=AzureVNETThirdPartyConnectorAttachment.java:50-53"`
	// CXPPeeringGatewayID cannot change (AzureVNETThirdPartyConnectorAttachmentServiceImpl.java:281-284).
	CXPPeeringGatewayID *int64 `json:"cxpPeeringGatewayId" ak:"required,immutable,src=AzureVNETThirdPartyConnectorAttachment.java:59-60"`
	// VNetID is the Azure resource id of the VNet, unique across attachments;
	// it changes only while the attachment is REQUESTED (:286-292, :331-346).
	VNetID string `json:"vnetId" ak:"required,src=AzureVNETThirdPartyConnectorAttachment.java:62-63"`

	InternalName string `json:"internalName,omitempty" ak:"readonly"`
	State        string `json:"state,omitempty" ak:"readonly"`
}

// peeringGatewayCxpAttachmentDescriptor: a GET of a missing id answers 200
// with no body; a GET of another attachment type's id answers the same
// (AzureVNETThirdPartyConnectorAttachmentServiceImpl.java:122-132). A
// DELETE is refused with 400 constraint.invalid while a third-party
// connector uses the attachment, and with 409 unless it is READY_TO_DELETE,
// REJECTED or REQUESTED (:224-262). Attachments are saved and deleted at
// once; no provision applies. Names are unique among attachments (:319-329)
// and the collection is not paged.
var peeringGatewayCxpAttachmentDescriptor = Descriptor{
	Collection:     "azure-vnet-third-party-connector-attachments",
	FamilyType:     FamilyCheck{Field: "cxpPeeringGatewayId"},
	EmptyNotFound:  true,
	DeleteNotFound: []Signature{{Status: 404, Code: "AK000003"}},
	InUse:          []Signature{{Status: 400, Code: "AK000001", FieldCode: "constraint.invalid"}},
	DocState:       DocStatePlainGet,
	Uniqueness:     Uniqueness{Key: "name", Scope: ScopeCollection},
	Paging:         PagingUnpaged,
	Service:        ServiceTPS,
	Flags: []FlagRule{
		{Flag: "RELEASE-CONNECTOR-AZURE-VNET-3RD-PARTY", Effect: FlagTypeAvailable, UISource: "src/views/peeringGateways/cxpPeeringGatewayManagement/index.js:23-24|:39-43"},
	},
}

// PeeringGatewayCxpAttachmentDescriptor returns the CXP peering gateway attachment write descriptor.
func PeeringGatewayCxpAttachmentDescriptor() Descriptor {
	return peeringGatewayCxpAttachmentDescriptor.clone()
}

// NewPeeringGatewayCxpAttachment returns the read API of CXP peering gateway
// attachments. The collection is not paged; it takes peeringGatewayId
// and name filters.
func NewPeeringGatewayCxpAttachment(ac *AlkiraClient) *AlkiraApi[PeeringGatewayCxpAttachmentConfig] {
	uri := fmt.Sprintf("%s/tenantnetworks/%s/azure-vnet-third-party-connector-attachments", ac.URI, ac.TenantNetworkId)
	return &AlkiraApi[PeeringGatewayCxpAttachmentConfig]{ac, uri, PaginationOff}
}

// ListPeeringGatewayCxpAttachments reads the attachments of one CXP peering
// gateway, or every attachment when gatewayID is empty. TPS filters on the
// peeringGatewayId parameter (AbstractPeeringGatewayAttachmentController.java:119).
func (ac *AlkiraClient) ListPeeringGatewayCxpAttachments(ctx context.Context, gatewayID string) ([]PeeringGatewayCxpAttachmentConfig, error) {
	ctx, cancel := withWriteDeadline(ctx)
	defer cancel()
	var filter url.Values
	if gatewayID != "" {
		filter = url.Values{"peeringGatewayId": {gatewayID}}
	}
	rows, err := ac.listPagedWith(ctx, peeringGatewayCxpAttachmentDescriptor.collectionURI(ac), PagingUnpaged, filter)
	if err != nil {
		return nil, err
	}
	out := make([]PeeringGatewayCxpAttachmentConfig, len(rows))
	for i, r := range rows {
		if err := json.Unmarshal(r, &out[i]); err != nil {
			return nil, fmt.Errorf("GET %s: %w", peeringGatewayCxpAttachmentDescriptor.Collection, err)
		}
	}
	return out, nil
}

// NewPeeringGatewayCxpAttachmentCore returns the write core for CXP peering gateway attachments.
func NewPeeringGatewayCxpAttachmentCore(ac *AlkiraClient) (*Core[PeeringGatewayCxpAttachmentConfig], error) {
	return NewCore[PeeringGatewayCxpAttachmentConfig](ac, peeringGatewayCxpAttachmentDescriptor)
}

// CreatePeeringGatewayCxpAttachment creates a CXP peering gateway attachment.
func (ac *AlkiraClient) CreatePeeringGatewayCxpAttachment(ctx context.Context, a *PeeringGatewayCxpAttachmentConfig) (*PeeringGatewayCxpAttachmentConfig, *WriteResult, error) {
	core, err := NewPeeringGatewayCxpAttachmentCore(ac)
	if err != nil {
		return nil, nil, err
	}
	return core.Create(ctx, a, WriteOptions{})
}

// GetPeeringGatewayCxpAttachment reads one CXP peering gateway attachment and its raw body.
func (ac *AlkiraClient) GetPeeringGatewayCxpAttachment(ctx context.Context, id string) (*PeeringGatewayCxpAttachmentConfig, []byte, error) {
	core, err := NewPeeringGatewayCxpAttachmentCore(ac)
	if err != nil {
		return nil, nil, err
	}
	return core.Get(ctx, id)
}

// UpdatePeeringGatewayCxpAttachment applies a merge patch to a CXP peering gateway attachment.
func (ac *AlkiraClient) UpdatePeeringGatewayCxpAttachment(ctx context.Context, id string, patch json.RawMessage) (*PeeringGatewayCxpAttachmentConfig, *WriteResult, error) {
	core, err := NewPeeringGatewayCxpAttachmentCore(ac)
	if err != nil {
		return nil, nil, err
	}
	return core.Update(ctx, id, patch, ListEdits{})
}

// DeletePeeringGatewayCxpAttachment deletes a CXP peering gateway attachment.
func (ac *AlkiraClient) DeletePeeringGatewayCxpAttachment(ctx context.Context, id string) (*WriteResult, error) {
	core, err := NewPeeringGatewayCxpAttachmentCore(ac)
	if err != nil {
		return nil, err
	}
	return core.Delete(ctx, id)
}
