// Copyright (C) 2026 Alkira Inc. All Rights Reserved.

package tenant

import (
	"context"
	"encoding/json"
	"fmt"
)

// ConnectorAzureVnetThirdPartyConfig is the read and write model of an Azure
// VNet third-party connector (TPS model/azurevnetthirdparty/AzureVNETThirdPartyConnector.java;
// GET /connectors reports its type as AZURE_VNET_THIRD_PARTY). It connects a
// VNet peered to a CXP peering gateway through an ACTIVE CXP peering gateway
// attachment. The fields follow the portal body (karrawa
// azurePeeringConfig/addOrEdit/index.js:254-272).
type ConnectorAzureVnetThirdPartyConfig struct {
	ID          json.Number `json:"id,omitempty" ak:"readonly"`
	Name        string      `json:"name" ak:"required,maxlen=256,charset=slug,src=AzureVNETThirdPartyConnector.java:66-69"`
	Description *string     `json:"description,omitempty" ak:"maxlen=512,charset=description,src=AzureVNETThirdPartyConnector.java:71-73"`
	Group       *string     `json:"group,omitempty" ak:"maxlen=256,trimmed,charset=name,src=AzureVNETThirdPartyConnector.java:78-81"`
	// CXP must be the CXP of the attachment's peering gateway
	// (AzureVNETThirdPartyConnectorServiceImpl.java:203-213).
	CXP string `json:"cxp" ak:"required,maxlen=128,trimmed,src=AzureVNETThirdPartyConnector.java:58-61"`
	// Segments holds exactly one segment name, the segment of the
	// attachment's peering gateway (AzureVNETThirdPartyConnectorServiceImpl.java:187-201).
	Segments []string `json:"segments" ak:"required,minitems=1,maxitems=1,src=AzureVNETThirdPartyConnector.java:91-98"`
	Size     *string  `json:"size,omitempty" ak:"default=SMALL,enum=SMALL|MEDIUM|LARGE|2LARGE|5LARGE,src=AzureVNETThirdPartyConnector.java:104-107|Defaults.java:148-150"`
	// AzureVnetThirdPartyConnectorAttachmentID is an ACTIVE attachment no other
	// connector uses; it cannot change (AzureVNETThirdPartyConnectorServiceImpl.java:158-163, :176-185, :215-239).
	AzureVnetThirdPartyConnectorAttachmentID *int64  `json:"azureVnetThirdPartyConnectorAttachmentId" ak:"required,immutable,src=AzureVNETThirdPartyConnector.java:109-110"`
	BillingTags                              []int64 `json:"billingTags,omitempty" ak:"maxitems=5,flag=BILLING-TAGS,src=AzureVNETThirdPartyConnector.java:118-121"`
	// StaticRoutes holds one prefix list id; its prefixes must not overlap
	// another third-party connector's in the segment (AzureVNETThirdPartyConnectorServiceImpl.java:124-156).
	StaticRoutes []int64 `json:"staticRoutes" ak:"required,minitems=1,maxitems=1,src=AzureVNETThirdPartyConnector.java:123-127"`
	ScaleGroupID *string `json:"scaleGroupId,omitempty" ak:"flag=SCALE-GROUPS-FOR-CLOUD-CONNECTORS,src=AzureVNETThirdPartyConnector.java:129"`
	Enabled      *bool   `json:"enabled,omitempty" ak:"default=true,src=AzureVNETThirdPartyConnector.java:131-133"`

	GroupID             *int64   `json:"groupId,omitempty" ak:"readonly"`
	ImplicitGroupID     *int64   `json:"implicitGroupId,omitempty" ak:"readonly"`
	SegmentIDs          []int64  `json:"segmentIds,omitempty" ak:"readonly"`
	CXPPeeringGatewayID *int64   `json:"cxpPeeringGatewayId,omitempty" ak:"readonly,rederived"`
	VNetID              *string  `json:"vnetId,omitempty" ak:"readonly,rederived"`
	Primary             *bool    `json:"primary,omitempty" ak:"readonly"`
	StaticRouteValues   []string `json:"staticRouteValues,omitempty" ak:"readonly,rederived"`
	// State and PreviousState come from the GET /connectors row.
	State         string `json:"state,omitempty" ak:"readonly"`
	PreviousState string `json:"previousState,omitempty" ak:"readonly"`
}

// connectorAzureVnetThirdPartyDescriptor: the connector shares the TPS
// connector controller (404 AK000003 for a missing id, the
// AZURE_VNET_THIRD_PARTY row in GET /connectors). The attachment id
// identifies the family in the GET body.
var connectorAzureVnetThirdPartyDescriptor = Descriptor{
	Collection:    "azure-vnet-third-party-connectors",
	FamilyType:    FamilyCheck{Field: "azureVnetThirdPartyConnectorAttachmentId"},
	ConnectorType: "AZURE_VNET_THIRD_PARTY",
	InUse: []Signature{
		{Status: 400, Code: "AK000002", Message: "associated with"},
		{Status: 400, Code: "AK000002", Message: "is being used by a policy"},
		{Status: 400, Code: "AK000002", Message: "is matched by inter-CXP route policy"},
		{Status: 409, Code: "AK000001", Message: "is still referred externally"},
	},
	Duplicate: []Signature{
		{Status: 400, FieldCode: "constraint.notunique"},
		{Status: 400, FieldCode: "connector.00000003"},
	},
	Provisionable:      true,
	MarkedRowLifecycle: true,
	DocState:           DocStatePlainGet,
	Uniqueness:         Uniqueness{Key: "name", Scope: ScopeConnectorsGroups},
	StateGuard:         StateGuardD13,
	Service:            ServiceTPS,
	CrossCheck:         checkConnector,
	Flags: []FlagRule{
		{Flag: "RELEASE-CONNECTOR-AZURE-VNET-3RD-PARTY", Effect: FlagTypeAvailable, UISource: "src/views/network/provision/objectConfig/index.js:297|ActionMenuItems.js:590"},
		{Flag: "BILLING-TAGS", Effect: FlagIncludeField, Field: "billingTags", UISource: "src/views/network/provision/objectConfig/azurePeeringConfig/addOrEdit/index.js:81|:639|:266"},
		{Flag: "SCALE-GROUPS-FOR-CLOUD-CONNECTORS", Effect: FlagIncludeField, Field: "scaleGroupId", UISource: "src/views/network/provision/objectConfig/azurePeeringConfig/addOrEdit/index.js:63-65|:269-271|scaleGroupUtils.js:8-13"},
		{Flag: "RELEASE-SCALE-GROUPS-FOR-ATH-BASED-CONNECTORS", Effect: FlagIncludeField, Field: "scaleGroupId", UISource: "src/views/network/provision/objectConfig/azurePeeringConfig/addOrEdit/index.js:63-65|:269-271|scaleGroupUtils.js:8-13"},
	},
}

// ConnectorAzureVnetThirdPartyDescriptor returns the Azure VNet third-party connector write descriptor.
func ConnectorAzureVnetThirdPartyDescriptor() Descriptor {
	return connectorAzureVnetThirdPartyDescriptor.clone()
}

// NewConnectorAzureVnetThirdParty returns the read API of Azure VNet third-party connectors.
func NewConnectorAzureVnetThirdParty(ac *AlkiraClient) *AlkiraApi[ConnectorAzureVnetThirdPartyConfig] {
	uri := fmt.Sprintf("%s/tenantnetworks/%s/azure-vnet-third-party-connectors", ac.URI, ac.TenantNetworkId)
	return &AlkiraApi[ConnectorAzureVnetThirdPartyConfig]{ac, uri, PaginationOn}
}

// NewConnectorAzureVnetThirdPartyCore returns the write core for Azure VNet third-party connectors.
func NewConnectorAzureVnetThirdPartyCore(ac *AlkiraClient) (*Core[ConnectorAzureVnetThirdPartyConfig], error) {
	return NewCore[ConnectorAzureVnetThirdPartyConfig](ac, connectorAzureVnetThirdPartyDescriptor)
}

// CreateConnectorAzureVnetThirdParty creates an Azure VNet third-party connector.
func (ac *AlkiraClient) CreateConnectorAzureVnetThirdParty(ctx context.Context, c *ConnectorAzureVnetThirdPartyConfig) (*ConnectorAzureVnetThirdPartyConfig, *WriteResult, error) {
	core, err := NewConnectorAzureVnetThirdPartyCore(ac)
	if err != nil {
		return nil, nil, err
	}
	return core.Create(ctx, c, WriteOptions{})
}

// GetConnectorAzureVnetThirdParty reads one Azure VNet third-party connector and its raw body.
func (ac *AlkiraClient) GetConnectorAzureVnetThirdParty(ctx context.Context, id string) (*ConnectorAzureVnetThirdPartyConfig, []byte, error) {
	core, err := NewConnectorAzureVnetThirdPartyCore(ac)
	if err != nil {
		return nil, nil, err
	}
	return core.Get(ctx, id)
}

// UpdateConnectorAzureVnetThirdParty applies a merge patch to an Azure VNet third-party connector.
func (ac *AlkiraClient) UpdateConnectorAzureVnetThirdParty(ctx context.Context, id string, patch json.RawMessage) (*ConnectorAzureVnetThirdPartyConfig, *WriteResult, error) {
	core, err := NewConnectorAzureVnetThirdPartyCore(ac)
	if err != nil {
		return nil, nil, err
	}
	return core.Update(ctx, id, patch, ListEdits{})
}

// DeleteConnectorAzureVnetThirdParty deletes an Azure VNet third-party
// connector; a deployed one is marked for deletion until the next provision.
func (ac *AlkiraClient) DeleteConnectorAzureVnetThirdParty(ctx context.Context, id string) (*WriteResult, error) {
	core, err := NewConnectorAzureVnetThirdPartyCore(ac)
	if err != nil {
		return nil, err
	}
	return core.Delete(ctx, id)
}
