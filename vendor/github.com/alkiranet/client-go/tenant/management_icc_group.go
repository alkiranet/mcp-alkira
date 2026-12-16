// Copyright (C) 2026 Alkira Inc. All Rights Reserved.

package tenant

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
)

// InterConnectorGroupConfig is the write model of a direct inter-connector
// communication group (TPS model/InterConnectorCommunicationGroup.java). A
// connector joins a group through its own directInterVPCCommunicationGroup
// or directInterVnetCommunicationGroup field, never through the group
// (model/Connector.java:258-260); connectors lists them.
type InterConnectorGroupConfig struct {
	ID          json.Number `json:"id,omitempty" ak:"readonly"`
	Name        string      `json:"name" ak:"required,maxlen=512,charset=name,trimmed,src=InterConnectorCommunicationGroup.java:48-52"`
	Description *string     `json:"description,omitempty" ak:"maxlen=1024,charset=name,trimmed,src=InterConnectorCommunicationGroup.java:54-57"`
	Segment     string      `json:"segment" ak:"required,maxlen=256,charset=name,trimmed,src=InterConnectorCommunicationGroup.java:61-65"`
	// ConnectorType is free text in TPS; the portal and Terraform offer these two.
	ConnectorType           string  `json:"connectorType" ak:"required,enum=AWS_VPC|AZURE_VNET,src=InterConnectorCommunicationGroupValidator.java:20-30|resource_alkira_group_direct_inter_connector.go:37-76"`
	ConnectorProviderRegion *string `json:"connectorProviderRegion,omitempty"`
	CXP                     *string `json:"cxp,omitempty"`
	// AzureVirtualNetworkManagerID is kept for AZURE_VNET only and never
	// changed by an update (InterConnectorCommunicationGroupServiceImpl.java:268, :275-298).
	AzureVirtualNetworkManagerID *int64 `json:"azureVirtualNetworkManagerId,omitempty" ak:"immutable"`

	SegmentID       *int64  `json:"segmentId,omitempty" ak:"readonly"`
	TenantID        *int64  `json:"tenantId,omitempty" ak:"readonly"`
	TenantNetworkID *int64  `json:"tenantNetworkId,omitempty" ak:"readonly"`
	Connectors      []int64 `json:"connectors,omitempty" ak:"readonly"`
	UpdatedAt       *int64  `json:"updatedAt,omitempty" ak:"readonly"`
}

var azureGroupName = regexp.MustCompile(`^[a-zA-Z0-9_.\-]*$`)

// interConnectorGroupCheck holds the class-level rules of
// InterConnectorCommunicationGroupValidator.java:14-35: an AWS_VPC group
// names its CXP and region, and an AZURE_VNET group name takes no spaces
// or other name characters Azure refuses.
func interConnectorGroupCheck(body map[string]any) error {
	switch body["connectorType"] {
	case "AWS_VPC":
		for _, k := range []string{"cxp", "connectorProviderRegion"} {
			if s, _ := body[k].(string); s == "" {
				return fmt.Errorf("%s is required for connectorType AWS_VPC", k)
			}
		}
	case "AZURE_VNET":
		if n, _ := body["name"].(string); !azureGroupName.MatchString(n) {
			return fmt.Errorf("name of an AZURE_VNET group takes only letters, digits, '_', '.' and '-'")
		}
	}
	return nil
}

// interConnectorGroupDescriptor: TPS answers a missing id with 404
// AK000003 (InterConnectorCommunicationGroupServiceImpl.java:227, :281;
// AbstractNetworkCRUDService.java:291). A taken name answers 400 AK000001
// whose field error has no code (:401-406), so only the create guard
// classifies it. A group that connectors still use refuses the
// delete with field code group.00000011 (:489-515). The group has no state
// and no docState and is deleted at once; a change reaches the network at
// the next provision. The portal shows the tab only with
// DIRECT-INTER-VPC-COMM-GROUP.
var interConnectorGroupDescriptor = Descriptor{
	Collection:    "inter-connector-communication-groups",
	FamilyType:    FamilyCheck{Field: "connectorType"},
	InUse:         []Signature{{Status: 400, FieldCode: "group.00000011"}},
	Provisionable: true,
	DocState:      DocStateMissingIsAdded,
	Uniqueness:    Uniqueness{Key: "name", Scope: ScopeCollection},
	Service:       ServiceTPS,
	CrossCheck:    interConnectorGroupCheck,
	Flags: []FlagRule{
		{Flag: "DIRECT-INTER-VPC-COMM-GROUP", Effect: FlagTypeAvailable, UISource: "src/views/groups/index.js:21-23|:63-72"},
	},
}

// InterConnectorGroupDescriptor returns the direct inter-connector communication group write descriptor.
func InterConnectorGroupDescriptor() Descriptor { return interConnectorGroupDescriptor.clone() }

// CreateInterConnectorGroup creates a direct inter-connector communication group.
func (ac *AlkiraClient) CreateInterConnectorGroup(ctx context.Context, obj *InterConnectorGroupConfig) (*InterConnectorGroupConfig, *WriteResult, error) {
	return mgmtCreate(ctx, ac, interConnectorGroupDescriptor, obj)
}

// GetInterConnectorGroup reads one direct inter-connector communication group and its raw body.
func (ac *AlkiraClient) GetInterConnectorGroup(ctx context.Context, id string) (*InterConnectorGroupConfig, []byte, error) {
	return mgmtGet[InterConnectorGroupConfig](ctx, ac, interConnectorGroupDescriptor, id)
}

// UpdateInterConnectorGroup applies a merge patch to a direct inter-connector communication group.
func (ac *AlkiraClient) UpdateInterConnectorGroup(ctx context.Context, id string, patch json.RawMessage) (*InterConnectorGroupConfig, *WriteResult, error) {
	return mgmtUpdate[InterConnectorGroupConfig](ctx, ac, interConnectorGroupDescriptor, id, patch)
}

// DeleteInterConnectorGroup deletes a direct inter-connector communication group.
func (ac *AlkiraClient) DeleteInterConnectorGroup(ctx context.Context, id string) (*WriteResult, error) {
	return mgmtDelete[InterConnectorGroupConfig](ctx, ac, interConnectorGroupDescriptor, id)
}

// ListInterConnectorGroupPaged reads every direct inter-connector communication group through paged reads.
func (ac *AlkiraClient) ListInterConnectorGroupPaged(ctx context.Context) ([]InterConnectorGroupConfig, error) {
	return mgmtList[InterConnectorGroupConfig](ctx, ac, interConnectorGroupDescriptor)
}
