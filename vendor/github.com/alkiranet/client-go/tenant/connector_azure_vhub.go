// Copyright (C) 2026 Alkira Inc. All Rights Reserved.

package tenant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

// ConnectorAzureVhubConfig is the read and write model of an Azure Virtual
// WAN hub connector (TPS model/AzureVHUBConnector.java; GET /connectors
// reports its type as AZURE_VHUB). The fields follow the portal body (karrawa
// azureVhubConfig/addOrEdit/utils.js:75-106). The create resolves the hub's
// VPN gateway from Azure with the credential (AzureVHUBConnectorServiceImpl.java:123-128),
// so a wrong credential or hub id is refused at once.
type ConnectorAzureVhubConfig struct {
	ID          json.Number `json:"id,omitempty" ak:"readonly"`
	Name        string      `json:"name" ak:"required,maxlen=256,trimmed,charset=name,src=AzureVHUBConnector.java:62-66"`
	Description *string     `json:"description,omitempty" ak:"maxlen=512,charset=description,src=AzureVHUBConnector.java:68-70"`
	Group       *string     `json:"group,omitempty" ak:"maxlen=256,trimmed,charset=name,src=AzureVHUBConnector.java:72-75"`
	// CXP, CredentialID, VirtualHubID, ScaleGroupID and Segments cannot
	// change (AzureVHUBConnectorServiceImpl.java:213-227).
	CXP string `json:"cxp" ak:"required,immutable,maxlen=128,trimmed,src=AzureVHUBConnector.java:85-88|AzureVHUBConnectorServiceImpl.java:219-221"`
	// Enabled is sent as true by the portal unless changed.
	Enabled *bool `json:"enabled,omitempty" ak:"default=true,src=AzureVHUBConnector.java:90-91"`
	// CredentialID is an Azure VNet credential with read access to the hub's subscription.
	CredentialID string `json:"credentialId" ak:"required,immutable,src=AzureVHUBConnector.java:98-99|AzureVHUBConnectorServiceImpl.java:216-218"`
	// VirtualHubID is the ARM resource id of the Virtual Hub; one connector per hub
	// (AzureVHUBConnectorServiceImpl.java:282-297).
	VirtualHubID string  `json:"virtualHubId" ak:"required,immutable,src=AzureVHUBConnector.java:101-103|AzureVHUBConnectorServiceImpl.java:213-215"`
	ScaleGroupID *string `json:"scaleGroupId,omitempty" ak:"immutable,flag=SCALE-GROUPS-FOR-CLOUD-CONNECTORS,src=AzureVHUBConnector.java:105-106"`
	// Size defaults to SMALL; an update accepts SMALL, MEDIUM, LARGE, 2LARGE,
	// 5LARGE and 10LARGE only (AzureVHUBConnectorServiceImpl.java:198-206).
	Size *string `json:"size,omitempty" ak:"default=SMALL,enum=XSMALL|5XSMALL|SMALL|MEDIUM|LARGE|2LARGE|4LARGE|5LARGE|10LARGE,src=AzureVHUBConnector.java:108-111|Defaults.java:148-150"`
	// Segments holds exactly one segment name; every connector of one hub
	// uses the same segment (AzureVHUBConnectorServiceImpl.java:239-269).
	Segments    []string                   `json:"segments" ak:"required,immutable,minitems=1,maxitems=1,src=AzureVHUBConnector.java:113-119"`
	BillingTags []int64                    `json:"billingTags,omitempty" ak:"maxitems=5,flag=BILLING-TAGS,src=AzureVHUBConnector.java:121-124"`
	VhubRouting *ConnectorAzureVhubRouting `json:"vhubRouting" ak:"required,src=AzureVHUBConnector.java:126-128"`

	TagID               *int64          `json:"tagId,omitempty" ak:"readonly"`
	GroupID             *int64          `json:"groupId,omitempty" ak:"readonly"`
	ImplicitGroupID     *int64          `json:"implicitGroupId,omitempty" ak:"readonly"`
	Primary             *bool           `json:"primary,omitempty" ak:"readonly"`
	SegmentIDs          []int64         `json:"segmentIds,omitempty" ak:"readonly"`
	SubscriptionID      *string         `json:"subscriptionId,omitempty" ak:"readonly,rederived"`
	ResourceGroupName   *string         `json:"resourceGroupName,omitempty" ak:"readonly,rederived"`
	VirtualWanID        *string         `json:"virtualWanId,omitempty" ak:"readonly,rederived"`
	VirtualHubName      *string         `json:"virtualHubName,omitempty" ak:"readonly,rederived"`
	VPNGatewayID        *string         `json:"vpnGatewayId,omitempty" ak:"readonly,rederived"`
	ASN                 *int64          `json:"asn,omitempty" ak:"readonly,rederived"`
	LastEnabled         *int64          `json:"lastEnabled,omitempty" ak:"readonly"`
	CloudRoutingOptions json.RawMessage `json:"cloudRoutingOptions,omitempty" ak:"readonly"`
	ConfigStatus        json.RawMessage `json:"configStatus,omitempty" ak:"readonly"`
	// State and PreviousState come from the GET /connectors row.
	State         string `json:"state,omitempty" ak:"readonly"`
	PreviousState string `json:"previousState,omitempty" ak:"readonly"`
}

// ConnectorAzureVhubRouting is AzureVHUBConnector.vhubRouting.
type ConnectorAzureVhubRouting struct {
	ImportFromCXPOptions *ConnectorAzureVhubImport `json:"importFromCXPOptions,omitempty"`
}

// ConnectorAzureVhubImport is vhubRouting.importFromCXPOptions; prefixListIds
// is required with ADVERTISE_CUSTOM_PREFIX (AzureVhubConnectorValidator.java:18-27).
type ConnectorAzureVhubImport struct {
	RouteImportMode *string `json:"routeImportMode,omitempty" ak:"default=ADVERTISE_DEFAULT_ROUTE,enum=ADVERTISE_DEFAULT_ROUTE|ADVERTISE_CUSTOM_PREFIX,src=AzureVHUBConnector.java:206-220"`
	PrefixListIDs   []int64 `json:"prefixListIds,omitempty" ak:"maxitems=64,src=AzureVHUBConnector.java:210-212"`
}

// connectorAzureVhubDescriptor: the connector shares the TPS connector
// controller, so a missing id answers 404 AK000003 and GET /connectors
// carries the AZURE_VHUB row and its state. virtualHubId identifies the
// family in the GET body. The create and update answer 403 while
// RELEASE-CONNECTOR-AZURE-VHUB is off (AzureVHUBConnectorServiceImpl.java:110-113).
var connectorAzureVhubDescriptor = Descriptor{
	Collection:    "azure-vhub-connectors",
	Volatile:      []string{"lastEnabled"},
	FamilyType:    FamilyCheck{Field: "virtualHubId"},
	ConnectorType: "AZURE_VHUB",
	InUse: []Signature{
		{Status: 400, Code: "AK000002", Message: "associated with"},
		{Status: 400, Code: "AK000002", Message: "is being used by a policy"},
		{Status: 400, Code: "AK000002", Message: "is matched by inter-CXP route policy"},
		{Status: 409, Code: "AK000001", Message: "is still referred externally"},
	},
	Duplicate: []Signature{
		{Status: 400, FieldCode: "constraint.notunique"},
		{Status: 400, FieldCode: "connector.00000003"},
		{Status: 400, FieldCode: "azurevhubconnector.00000007"},
	},
	Provisionable:      true,
	MarkedRowLifecycle: true,
	DocState:           DocStatePlainGet,
	Uniqueness:         Uniqueness{Key: "name", Scope: ScopeConnectorsGroups},
	StateGuard:         StateGuardD13,
	Service:            ServiceTPS,
	CrossCheck:         checkConnectorAzureVhub,
	Flags: []FlagRule{
		{Flag: "RELEASE-CONNECTOR-AZURE-VHUB", Effect: FlagTypeAvailable, UISource: "src/views/network/provision/objectConfig/index.js:381|ActionMenuItems.js:555"},
		{Flag: "BILLING-TAGS", Effect: FlagIncludeField, Field: "billingTags", UISource: "src/views/network/provision/objectConfig/azureVhubConfig/addOrEdit/index.js:61|utils.js:92-94"},
		{Flag: "SCALE-GROUPS-FOR-CLOUD-CONNECTORS", Effect: FlagIncludeField, Field: "scaleGroupId", UISource: "src/views/network/provision/objectConfig/azureVhubConfig/addOrEdit/index.js:62|utils.js:89-91"},
	},
}

// checkConnectorAzureVhub adds to checkConnector the custom prefix rule of
// AzureVhubConnectorValidator.java:18-27.
func checkConnectorAzureVhub(m map[string]any) error {
	errs := []error{checkConnector(m)}
	r, _ := m["vhubRouting"].(map[string]any)
	imp, _ := r["importFromCXPOptions"].(map[string]any)
	if imp["routeImportMode"] == "ADVERTISE_CUSTOM_PREFIX" {
		if ids, _ := imp["prefixListIds"].([]any); len(ids) == 0 {
			errs = append(errs, errors.New("vhubRouting.importFromCXPOptions.prefixListIds must not be empty when routeImportMode is ADVERTISE_CUSTOM_PREFIX"))
		}
	}
	return errors.Join(errs...)
}

// ConnectorAzureVhubDescriptor returns the Azure vHub connector write descriptor.
func ConnectorAzureVhubDescriptor() Descriptor { return connectorAzureVhubDescriptor.clone() }

// NewConnectorAzureVhub returns the read API of Azure vHub connectors.
func NewConnectorAzureVhub(ac *AlkiraClient) *AlkiraApi[ConnectorAzureVhubConfig] {
	uri := fmt.Sprintf("%s/tenantnetworks/%s/azure-vhub-connectors", ac.URI, ac.TenantNetworkId)
	return &AlkiraApi[ConnectorAzureVhubConfig]{ac, uri, PaginationOn}
}

// NewConnectorAzureVhubCore returns the write core for Azure vHub connectors.
func NewConnectorAzureVhubCore(ac *AlkiraClient) (*Core[ConnectorAzureVhubConfig], error) {
	return NewCore[ConnectorAzureVhubConfig](ac, connectorAzureVhubDescriptor)
}

// CreateConnectorAzureVhub creates an Azure vHub connector.
func (ac *AlkiraClient) CreateConnectorAzureVhub(ctx context.Context, c *ConnectorAzureVhubConfig) (*ConnectorAzureVhubConfig, *WriteResult, error) {
	core, err := NewConnectorAzureVhubCore(ac)
	if err != nil {
		return nil, nil, err
	}
	return core.Create(ctx, c, WriteOptions{})
}

// GetConnectorAzureVhub reads one Azure vHub connector and its raw body.
func (ac *AlkiraClient) GetConnectorAzureVhub(ctx context.Context, id string) (*ConnectorAzureVhubConfig, []byte, error) {
	core, err := NewConnectorAzureVhubCore(ac)
	if err != nil {
		return nil, nil, err
	}
	return core.Get(ctx, id)
}

// UpdateConnectorAzureVhub applies a merge patch to an Azure vHub connector.
func (ac *AlkiraClient) UpdateConnectorAzureVhub(ctx context.Context, id string, patch json.RawMessage) (*ConnectorAzureVhubConfig, *WriteResult, error) {
	core, err := NewConnectorAzureVhubCore(ac)
	if err != nil {
		return nil, nil, err
	}
	return core.Update(ctx, id, patch, ListEdits{})
}

// DeleteConnectorAzureVhub deletes an Azure vHub connector; a deployed one is
// marked for deletion until the next provision.
func (ac *AlkiraClient) DeleteConnectorAzureVhub(ctx context.Context, id string) (*WriteResult, error) {
	core, err := NewConnectorAzureVhubCore(ac)
	if err != nil {
		return nil, err
	}
	return core.Delete(ctx, id)
}
