// Copyright (C) 2026 Alkira Inc. All Rights Reserved.

package tenant

import (
	"context"
	"encoding/json"
	"slices"
)

// ConnectorAkamaiProlexicConfig is the write model of an Akamai Prolexic
// connector (TPS model/AkamaiProlexicConnector.java; GET /connectors reports
// its type as AKAMAI_PROLEXIC). The fields follow the portal save body
// (karrawa akamaiConfig/AkamaiComponent.js:268-357); optional fields are
// pointers or omitempty slices, so a zero value is never sent. The
// connector holds no secret: credentialId names an akamai-prolexic
// credential holding the BGP authentication key.
//
// An update keeps the stored description and cxp whatever the body sends,
// and on a provisioned connector also the stored segments, size,
// billingTags, credentialId, akamaiBgpAsn and overlayConfiguration
// (AkamaiProlexicConnectorServiceImpl.java:119-136): the backend answers
// 200 and drops the change.
type ConnectorAkamaiProlexicConfig struct {
	ID          json.Number `json:"id,omitempty" ak:"readonly"`
	Name        string      `json:"name" ak:"required,maxlen=256,trimmed,charset=name,src=AkamaiProlexicConnector.java:50-54"`
	Description *string     `json:"description,omitempty" ak:"maxlen=512,charset=description,src=AkamaiProlexicConnector.java:56-58"`
	// CXP needs AKAMAI-PRO-PHASE-1 on for the tenant and this CXP
	// (AkamaiProlexicConnectorServiceImpl.java:89-91).
	CXP string `json:"cxp" ak:"required,immutable,maxlen=128,trimmed,src=AkamaiProlexicConnector.java:60-63|AkamaiProlexicConnectorServiceImpl.java:119-136"`
	// Segments names exactly one segment, which no other Akamai Prolexic
	// connector uses (AkamaiProlexicConnectorServiceImpl.java:110-118).
	Segments []string `json:"segments" ak:"required,minitems=1,maxitems=1,src=AkamaiProlexicConnector.java:65-72"`
	Size     string   `json:"size" ak:"required,enum=SMALL|MEDIUM|LARGE|2LARGE|5LARGE,src=AkamaiProlexicConnector.java:85-88"`
	// BillingTags is sent whatever the flags, as the portal does
	// (karrawa akamaiConfig/AkamaiComponent.js:349).
	BillingTags []int64 `json:"billingTags,omitempty"`
	Enabled     *bool   `json:"enabled,omitempty"`
	// CredentialID names an akamai-prolexic credential whose BGP
	// authentication key is set (AkamaiProlexicConnectorServiceImpl.java:93-102).
	CredentialID string `json:"credentialId" ak:"required,trimmed,src=AkamaiProlexicConnector.java:98-100"`
	AkamaiBgpAsn *int64 `json:"akamaiBgpAsn,omitempty" ak:"required,range=1..65534,src=AkamaiProlexicConnector.java:102-104"`
	// ByoipOptions names the BYOIP prefixes the connector advertises.
	ByoipOptions []ConnectorAkamaiProlexicByoipOptionConfig `json:"byoipOptions" ak:"required,minitems=1,maxitems=10,distinct=byoipId,src=AkamaiProlexicConnector.java:108-111"`
	// OverlayConfiguration holds one or two overlays of three GRE tunnels each.
	OverlayConfiguration []ConnectorAkamaiProlexicOverlayConfig `json:"overlayConfiguration" ak:"required,minitems=1,maxitems=2,src=AkamaiProlexicConnector.java:113-118"`

	// Group is ALK-INB-INT-GROUP, set by the backend
	// (AkamaiProlexicConnectorServiceImpl.java:108, :124).
	Group           *string `json:"group,omitempty" ak:"readonly"`
	GroupID         *int64  `json:"groupId,omitempty" ak:"readonly"`
	ImplicitGroupID *int64  `json:"implicitGroupId,omitempty" ak:"readonly"`
	// State and PreviousState come from the GET /connectors row.
	State         string `json:"state,omitempty" ak:"readonly"`
	PreviousState string `json:"previousState,omitempty" ak:"readonly"`
}

// ConnectorAkamaiProlexicByoipOptionConfig is one byoipOptions entry (TPS
// model/BYOIPOption.java:14-21).
type ConnectorAkamaiProlexicByoipOptionConfig struct {
	ByoipID                   *int64 `json:"byoipId,omitempty" ak:"required,src=BYOIPOption.java:16-17"`
	RouteAdvertisementEnabled *bool  `json:"routeAdvertisementEnabled,omitempty"`
}

// ConnectorAkamaiProlexicOverlayConfig is one overlayConfiguration entry
// (AkamaiProlexicOverlayConfiguration.java:23-46); every address is an IP
// address without prefix length.
type ConnectorAkamaiProlexicOverlayConfig struct {
	AlkiraPublicIP string                                   `json:"alkiraPublicIp" ak:"required,trimmed,src=AkamaiProlexicOverlayConfiguration.java:25-26"`
	TunnelIps      []ConnectorAkamaiProlexicTunnelIpsConfig `json:"tunnelIps" ak:"required,minitems=3,maxitems=3,src=AkamaiProlexicOverlayConfiguration.java:28-31"`
}

// ConnectorAkamaiProlexicTunnelIpsConfig is one tunnelIps entry
// (AkamaiProlexicOverlayConfiguration.java:37-46).
type ConnectorAkamaiProlexicTunnelIpsConfig struct {
	RanTunnelDestinationIP string `json:"ranTunnelDestinationIp" ak:"required,trimmed,src=AkamaiProlexicOverlayConfiguration.java:38-39"`
	AlkiraOverlayTunnelIP  string `json:"alkiraOverlayTunnelIp" ak:"required,trimmed,src=AkamaiProlexicOverlayConfiguration.java:41-42"`
	AkamaiOverlayTunnelIP  string `json:"akamaiOverlayTunnelIp" ak:"required,trimmed,src=AkamaiProlexicOverlayConfiguration.java:44-45"`
}

// connectorAkamaiProlexicDescriptor: GET, PUT and DELETE answer a missing id
// with 404 AK000003, as every connector does. overlayConfiguration
// identifies the family in the GET body and AKAMAI_PROLEXIC in the GET
// /connectors row, which also carries the state the D13 guard reads. The
// portal serves the add and edit pages only while AKAMAI-PRO-PHASE-1 is on,
// and saves without ?async=true (karrawa src/_api/akamai.js:3-14). A DELETE
// while an internet application uses the connector and a D13 state refusal
// both answer constraint.invalid (AkamaiProlexicConnectorServiceImpl.java:253,
// ProvisionedEntityValidatorImpl.java:57), so the message tells them apart. byoipIds
// is not modelled: the portal never sends it, and an update resends a
// stored one.
var connectorAkamaiProlexicDescriptor = Descriptor{
	Collection:    "akamai-prolexic-connectors",
	FamilyType:    FamilyCheck{Field: "overlayConfiguration"},
	ConnectorType: "AKAMAI_PROLEXIC",
	InUse: slices.Concat(sdwanInUse, connectorPolicyInUse, []Signature{
		{Status: 400, Code: "AK000001", FieldCode: "constraint.invalid", Message: "being used by Application"},
	}),
	Duplicate:          sdwanDuplicate,
	Provisionable:      true,
	MarkedRowLifecycle: true,
	DocState:           DocStatePlainGet,
	Uniqueness:         Uniqueness{Key: "name", Scope: ScopeConnectorsGroups},
	StateGuard:         StateGuardD13,
	Service:            ServiceTPS,
	CrossCheck:         checkConnectorName,
	Flags: []FlagRule{
		{Flag: "AKAMAI-PRO-PHASE-1", Effect: FlagTypeAvailable, UISource: "src/views/network/provision/objectConfig/index.js:256-258"},
	},
}

// ConnectorAkamaiProlexicDescriptor returns the Akamai Prolexic connector write descriptor.
func ConnectorAkamaiProlexicDescriptor() Descriptor { return connectorAkamaiProlexicDescriptor.clone() }

// NewConnectorAkamaiProlexicCore returns the write core for Akamai Prolexic connectors.
func NewConnectorAkamaiProlexicCore(ac *AlkiraClient) (*Core[ConnectorAkamaiProlexicConfig], error) {
	return NewCore[ConnectorAkamaiProlexicConfig](ac, connectorAkamaiProlexicDescriptor)
}

// CreateConnectorAkamaiProlexic creates an Akamai Prolexic connector.
func (ac *AlkiraClient) CreateConnectorAkamaiProlexic(ctx context.Context, c *ConnectorAkamaiProlexicConfig) (*ConnectorAkamaiProlexicConfig, *WriteResult, error) {
	core, err := NewConnectorAkamaiProlexicCore(ac)
	if err != nil {
		return nil, nil, err
	}
	return core.Create(ctx, c, WriteOptions{})
}

// GetConnectorAkamaiProlexic reads one Akamai Prolexic connector and its raw body.
func (ac *AlkiraClient) GetConnectorAkamaiProlexic(ctx context.Context, id string) (*ConnectorAkamaiProlexicConfig, []byte, error) {
	core, err := NewConnectorAkamaiProlexicCore(ac)
	if err != nil {
		return nil, nil, err
	}
	return core.Get(ctx, id)
}

// UpdateConnectorAkamaiProlexic applies a merge patch to an Akamai Prolexic connector.
func (ac *AlkiraClient) UpdateConnectorAkamaiProlexic(ctx context.Context, id string, patch json.RawMessage) (*ConnectorAkamaiProlexicConfig, *WriteResult, error) {
	core, err := NewConnectorAkamaiProlexicCore(ac)
	if err != nil {
		return nil, nil, err
	}
	return core.Update(ctx, id, patch, ListEdits{})
}

// DeleteConnectorAkamaiProlexic deletes an Akamai Prolexic connector; a
// deployed one is marked for deletion until the next provision.
func (ac *AlkiraClient) DeleteConnectorAkamaiProlexic(ctx context.Context, id string) (*WriteResult, error) {
	core, err := NewConnectorAkamaiProlexicCore(ac)
	if err != nil {
		return nil, err
	}
	return core.Delete(ctx, id)
}

// ListConnectorAkamaiProlexicPaged reads every Akamai Prolexic connector through paged reads.
func (ac *AlkiraClient) ListConnectorAkamaiProlexicPaged(ctx context.Context) ([]ConnectorAkamaiProlexicConfig, error) {
	core, err := NewConnectorAkamaiProlexicCore(ac)
	if err != nil {
		return nil, err
	}
	return core.ListPaged(ctx)
}
