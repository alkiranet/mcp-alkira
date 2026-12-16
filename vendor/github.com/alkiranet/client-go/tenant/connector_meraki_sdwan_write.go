// Copyright (C) 2026 Alkira Inc. All Rights Reserved.

package tenant

import (
	"context"
	"encoding/json"
	"slices"
)

// ConnectorMerakiSdwanConfig is the write model of a Cisco Meraki SD-WAN
// connector (TPS model/merakisdwan/MerakiSDWANConnector.java; GET
// /connectors reports its type as MERAKI_SDWAN). The fields follow the
// portal save body (karrawa merakiSdwanConfig/add/utils.js:77-121);
// optional fields are pointers or omitempty slices, so a zero value is
// never sent. The connector holds no secret: each instance names a
// meraki-sdwan-connector-instance credential holding the Meraki auth token.
type ConnectorMerakiSdwanConfig struct {
	ID          json.Number `json:"id,omitempty" ak:"readonly"`
	Name        string      `json:"name" ak:"required,maxlen=256,trimmed,charset=name,src=MerakiSDWANConnector.java:69-73"`
	Description *string     `json:"description,omitempty" ak:"maxlen=512,charset=description,src=MerakiSDWANConnector.java:75-77"`
	// CXP must be an Azure CXP (MerakiSDWANConnectorServiceImpl.java:564-570)
	// and cannot change after the connector is provisioned (:579-581).
	CXP   string  `json:"cxp" ak:"required,maxlen=128,trimmed,src=MerakiSDWANConnector.java:79-82"`
	Group *string `json:"group,omitempty" ak:"maxlen=256,trimmed,charset=name,src=MerakiSDWANConnector.java:84-87"`
	Size  string  `json:"size" ak:"required,enum=SMALL|MEDIUM|LARGE,src=MerakiSDWANConnector.java:97-101"`
	// Version is the Azure Marketplace plan version; left out, the backend
	// takes the stored version or the inventory's first image of the CXP and
	// size (MerakiSDWANConnectorServiceImpl.java:133-135, :594-599). It
	// cannot change after the connector is provisioned (:576-578).
	Version     *string `json:"version,omitempty" ak:"src=MerakiSDWANConnector.java:103-104"`
	BillingTags []int64 `json:"billingTags,omitempty" ak:"flag=BILLING-TAGS"`
	// TunnelProtocol is IPSEC, the only protocol the vMX supports
	// (MerakiSDWANConnectorValidator.java:22-27), and cannot change after the
	// connector is provisioned (MerakiSDWANConnectorServiceImpl.java:573-575).
	TunnelProtocol *string `json:"tunnelProtocol,omitempty" ak:"enum=IPSEC,src=MerakiSDWANConnector.java:121-122"`
	Enabled        *bool   `json:"enabled,omitempty"`
	// Instances are the vMX appliances. Each credentialId names a single-use
	// token, so no two instances share one (MerakiSDWANConnectorValidator.java:28-30).
	Instances []ConnectorMerakiSdwanInstanceConfig `json:"instances" ak:"required,minitems=1,distinct=hostName|credentialId,src=MerakiSDWANConnector.java:109-113|MerakiSDWANConnectorValidator.java:28-30"`
	// SegmentOptions holds exactly one segment; its id cannot change after
	// the connector is provisioned (MerakiSDWANConnectorServiceImpl.java:582-586).
	SegmentOptions []ConnectorMerakiSdwanSegmentOptionConfig `json:"segmentOptions" ak:"required,minitems=1,maxitems=1,src=MerakiSDWANConnector.java:115-119"`

	GroupID         *int64 `json:"groupId,omitempty" ak:"readonly"`
	ImplicitGroupID *int64 `json:"implicitGroupId,omitempty" ak:"readonly"`
	// State and PreviousState come from the GET /connectors row.
	State         string `json:"state,omitempty" ak:"readonly"`
	PreviousState string `json:"previousState,omitempty" ak:"readonly"`
}

// ConnectorMerakiSdwanInstanceConfig is one vMX appliance
// (MerakiSDWANConnectorInstance.java:23-44). The backend names it
// <connector>-<hostName> (MerakiSDWANConnectorServiceImpl.java:191). The
// host name cannot change after the instance is provisioned (:223-226); a
// changed credentialId replaces the token, as the portal does for a new
// token (karrawa merakiSdwanConfig/add/utils.js:20-24).
type ConnectorMerakiSdwanInstanceConfig struct {
	ID           json.Number `json:"id,omitempty"`
	Name         *string     `json:"name,omitempty" ak:"readonly"`
	HostName     string      `json:"hostName" ak:"required,maxlen=32,charset=hyphen,src=MerakiSDWANConnectorInstance.java:30-33"`
	CredentialID string      `json:"credentialId" ak:"required,trimmed,src=MerakiSDWANConnectorInstance.java:35-36"`
	// Az and WanIP come from the deployed vMX.
	Az    *int64  `json:"az,omitempty" ak:"readonly"`
	WanIP *string `json:"wanIp,omitempty" ak:"readonly"`
}

// ConnectorMerakiSdwanSegmentOptionConfig is the segmentOptions entry
// (MerakiSDWANSegmentOption.java:22-39). merakiBgpAsn must differ from the
// segment's ASN (MerakiSDWANConnectorServiceImpl.java:115-121).
type ConnectorMerakiSdwanSegmentOptionConfig struct {
	SegmentID             *int64 `json:"segmentId,omitempty" ak:"required,src=MerakiSDWANSegmentOption.java:24-25"`
	MerakiBgpAsn          *int64 `json:"merakiBgpAsn,omitempty" ak:"required,range=1..4294967295,src=MerakiSDWANSegmentOption.java:27-30"`
	AdvertiseOnPremRoutes *bool  `json:"advertiseOnPremRoutes,omitempty"`
	DisableInternetExit   *bool  `json:"disableInternetExit,omitempty"`
}

// connectorMerakiSdwanDescriptor: GET, PUT and DELETE answer a missing id
// with 404 AK000003, as every connector does. segmentOptions identifies the
// family in the GET body and MERAKI_SDWAN in the GET /connectors row, which
// also carries the state the D13 guard reads. Instances merge by id. The
// portal serves the add and edit pages only while
// RELEASE-CONNECTOR-CISCO-MERAKI-SDWAN is on, and saves without
// ?async=true (karrawa src/_api/merakiSdwan.js:14-35).
var connectorMerakiSdwanDescriptor = Descriptor{
	Collection:         "meraki-sdwan-connectors",
	FamilyType:         FamilyCheck{Field: "segmentOptions"},
	ConnectorType:      "MERAKI_SDWAN",
	InUse:              slices.Concat(sdwanInUse, connectorPolicyInUse),
	Duplicate:          sdwanDuplicate,
	Provisionable:      true,
	MarkedRowLifecycle: true,
	DocState:           DocStatePlainGet,
	Uniqueness:         Uniqueness{Key: "name", Scope: ScopeConnectorsGroups},
	IDMatchedArrays:    []string{"instances"},
	StateGuard:         StateGuardD13,
	Service:            ServiceTPS,
	CrossCheck:         checkConnectorName,
	Flags: []FlagRule{
		{Flag: "RELEASE-CONNECTOR-CISCO-MERAKI-SDWAN", Effect: FlagTypeAvailable, UISource: "src/views/network/provision/objectConfig/index.js:279-281"},
		{Flag: "BILLING-TAGS", Effect: FlagIncludeField, Field: "billingTags", UISource: "src/views/network/provision/objectConfig/merakiSdwanConfig/add/index.js:37|:108"},
	},
}

// ConnectorMerakiSdwanDescriptor returns the Meraki SD-WAN connector write descriptor.
func ConnectorMerakiSdwanDescriptor() Descriptor { return connectorMerakiSdwanDescriptor.clone() }

// NewConnectorMerakiSdwanCore returns the write core for Meraki SD-WAN connectors.
func NewConnectorMerakiSdwanCore(ac *AlkiraClient) (*Core[ConnectorMerakiSdwanConfig], error) {
	return NewCore[ConnectorMerakiSdwanConfig](ac, connectorMerakiSdwanDescriptor)
}

// CreateConnectorMerakiSdwan creates a Meraki SD-WAN connector.
func (ac *AlkiraClient) CreateConnectorMerakiSdwan(ctx context.Context, c *ConnectorMerakiSdwanConfig) (*ConnectorMerakiSdwanConfig, *WriteResult, error) {
	core, err := NewConnectorMerakiSdwanCore(ac)
	if err != nil {
		return nil, nil, err
	}
	return core.Create(ctx, c, WriteOptions{})
}

// GetConnectorMerakiSdwan reads one Meraki SD-WAN connector and its raw body.
func (ac *AlkiraClient) GetConnectorMerakiSdwan(ctx context.Context, id string) (*ConnectorMerakiSdwanConfig, []byte, error) {
	core, err := NewConnectorMerakiSdwanCore(ac)
	if err != nil {
		return nil, nil, err
	}
	return core.Get(ctx, id)
}

// UpdateConnectorMerakiSdwan applies a merge patch to a Meraki SD-WAN connector.
func (ac *AlkiraClient) UpdateConnectorMerakiSdwan(ctx context.Context, id string, patch json.RawMessage) (*ConnectorMerakiSdwanConfig, *WriteResult, error) {
	core, err := NewConnectorMerakiSdwanCore(ac)
	if err != nil {
		return nil, nil, err
	}
	return core.Update(ctx, id, patch, ListEdits{})
}

// DeleteConnectorMerakiSdwan deletes a Meraki SD-WAN connector; a deployed
// one is marked for deletion until the next provision.
func (ac *AlkiraClient) DeleteConnectorMerakiSdwan(ctx context.Context, id string) (*WriteResult, error) {
	core, err := NewConnectorMerakiSdwanCore(ac)
	if err != nil {
		return nil, err
	}
	return core.Delete(ctx, id)
}

// ListConnectorMerakiSdwanPaged reads every Meraki SD-WAN connector through paged reads.
func (ac *AlkiraClient) ListConnectorMerakiSdwanPaged(ctx context.Context) ([]ConnectorMerakiSdwanConfig, error) {
	core, err := NewConnectorMerakiSdwanCore(ac)
	if err != nil {
		return nil, err
	}
	return core.ListPaged(ctx)
}
