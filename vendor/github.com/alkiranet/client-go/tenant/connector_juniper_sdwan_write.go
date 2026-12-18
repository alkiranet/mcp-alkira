// Copyright (C) 2026 Alkira Inc. All Rights Reserved.

package tenant

import (
	"context"
	"encoding/json"
	"slices"
)

// ConnectorJuniperSdwanConfig is the write model of a Juniper SD-WAN (SSR)
// connector (TPS model/junipersdwan/JuniperSDWANConnector.java; GET
// /connectors reports its type as JUNIPER_SDWAN_SSR). The fields follow the
// portal save body (karrawa juniperSdwanConfig/utils.js:4-49); optional
// fields are pointers or omitempty slices, so a zero value is never sent.
// The connector holds no secret: the SSR registration key is an api-key
// credential the instance names by id.
type ConnectorJuniperSdwanConfig struct {
	ID          json.Number `json:"id,omitempty" ak:"readonly"`
	Name        string      `json:"name" ak:"required,maxlen=256,trimmed,charset=name,src=JuniperSDWANConnector.java:73-77"`
	Description *string     `json:"description,omitempty" ak:"maxlen=512,charset=description,src=JuniperSDWANConnector.java:79-81"`
	CXP         string      `json:"cxp" ak:"required,maxlen=128,trimmed,src=JuniperSDWANConnector.java:86-89"`
	Group       *string     `json:"group,omitempty" ak:"maxlen=256,trimmed,charset=name,src=JuniperSDWANConnector.java:100-103"`
	// Size cannot change after the connector is provisioned
	// (JuniperSDWANConnectorServiceImpl.java:145-160).
	Size string `json:"size" ak:"required,enum=SMALL|MEDIUM|LARGE|2LARGE|4LARGE|5LARGE,src=JuniperSDWANConnector.java:91-92|JuniperSDWANConnectorValidator.java:15"`
	// Version must name a Juniper SD-WAN image of the CXP and size
	// (JuniperSDWANConnectorServiceImpl.java:177-187).
	Version     string  `json:"version" ak:"required,src=JuniperSDWANConnector.java:94-95"`
	BillingTags []int64 `json:"billingTags,omitempty"`
	// TunnelProtocol is GRE, the only protocol the backend takes
	// (JuniperSDWANConnectorValidator.java:16).
	TunnelProtocol *string `json:"tunnelProtocol,omitempty" ak:"default=GRE,enum=GRE,src=JuniperSDWANConnector.java:118-120"`
	// AvailabilityZone defaults to 1, as the portal form does (karrawa
	// juniperSdwanConfig/add/reducer.js:82); it cannot change after the
	// connector is provisioned (JuniperSDWANConnectorServiceImpl.java:149-152).
	AvailabilityZone *int64 `json:"availabilityZone,omitempty" ak:"default=1,range=0..1,src=JuniperSDWANConnector.java:122-125"`
	Enabled          *bool  `json:"enabled,omitempty"`
	// Instances holds exactly one SSR instance.
	Instances []ConnectorJuniperSdwanInstanceConfig `json:"instances" ak:"required,minitems=1,maxitems=1,distinct=hostName,src=JuniperSDWANConnector.java:136-139"`
	// JuniperSsrVrfMappings holds exactly one mapping; its segment cannot
	// change after the connector is provisioned
	// (JuniperSDWANConnectorServiceImpl.java:146-148).
	JuniperSsrVrfMappings []ConnectorJuniperSsrVrfMappingConfig `json:"juniperSsrVrfMappings" ak:"required,minitems=1,maxitems=1,src=JuniperSDWANConnector.java:141-143"`

	GroupID         *int64 `json:"groupId,omitempty" ak:"readonly"`
	ImplicitGroupID *int64 `json:"implicitGroupId,omitempty" ak:"readonly"`
	LastEnabled     *int64 `json:"lastEnabled,omitempty" ak:"readonly"`
	// State and PreviousState come from the GET /connectors row.
	State         string `json:"state,omitempty" ak:"readonly"`
	PreviousState string `json:"previousState,omitempty" ak:"readonly"`
}

// ConnectorJuniperSdwanInstanceConfig is the SSR instance
// (JuniperSDWANConnectorInstance.java:21-35). The backend names it
// <connector>-<hostName> (JuniperSDWANConnectorServiceImpl.java:245).
type ConnectorJuniperSdwanInstanceConfig struct {
	ID   json.Number `json:"id,omitempty"`
	Name *string     `json:"name,omitempty" ak:"readonly"`
	// HostName cannot change after the instance is provisioned
	// (JuniperSDWANConnectorServiceImpl.java:160-165).
	HostName string `json:"hostName" ak:"required,maxlen=32,trimmed,src=JuniperSDWANConnectorInstance.java:28-31"`
	// RegistrationKeyCredentialID names an api-key credential holding the SSR
	// registration key. The backend refuses a change on a stored instance
	// whatever its state (JuniperSDWANConnectorServiceImpl.java:128-134).
	RegistrationKeyCredentialID string `json:"registrationKeyCredentialId" ak:"required,immutable,trimmed,src=JuniperSDWANConnectorInstance.java:33-35"`
}

// ConnectorJuniperSsrVrfMappingConfig is the juniperSsrVrfMappings entry
// (JuniperSsrVrfMapping.java:21-41). The backend takes only the VRF
// "default" and the ASN 65000, the portal's fixed values (karrawa
// juniperSdwanConfig/add/reducer.js:61-65).
type ConnectorJuniperSsrVrfMappingConfig struct {
	JuniperSsrVrfName   *string `json:"juniperSsrVrfName,omitempty" ak:"default=default,enum=default,src=JuniperSsrVrfMapping.java:23-25"`
	SegmentID           *int64  `json:"segmentId,omitempty" ak:"required,src=JuniperSsrVrfMapping.java:27-28"`
	JuniperSsrBgpAsn    *int64  `json:"juniperSsrBgpAsn,omitempty" ak:"default=65000,range=65000..65000,src=JuniperSsrVrfMapping.java:30-32"`
	DisableInternetExit *bool   `json:"disableInternetExit,omitempty"`
	// AdvertiseOnPremRoutes defaults to true, the portal's "Yes" (karrawa
	// juniperSdwanConfig/add/reducer.js:65); the backend default is false
	// (JuniperSsrVrfMapping.java:38-40).
	AdvertiseOnPremRoutes *bool `json:"advertiseOnPremRoutes,omitempty" ak:"default=true"`
}

// connectorJuniperSdwanDescriptor: GET, PUT and DELETE answer a missing id
// with 404 AK000003, as every connector does. juniperSsrVrfMappings
// identifies the family in the GET body and JUNIPER_SDWAN_SSR in the GET
// /connectors row, which also carries the state the D13 guard reads. The
// instance merges by id. The portal saves without ?async=true (karrawa
// src/_api/juniperSdwan.js:11-30). scaleGroupId is not modelled: the portal
// never sends it, and an update resends a stored one.
var connectorJuniperSdwanDescriptor = Descriptor{
	Collection:         "juniper-sdwan-connectors",
	Volatile:           []string{"lastEnabled"},
	FamilyType:         FamilyCheck{Field: "juniperSsrVrfMappings"},
	ConnectorType:      "JUNIPER_SDWAN_SSR",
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
}

// ConnectorJuniperSdwanDescriptor returns the Juniper SD-WAN connector write descriptor.
func ConnectorJuniperSdwanDescriptor() Descriptor { return connectorJuniperSdwanDescriptor.clone() }

// NewConnectorJuniperSdwanCore returns the write core for Juniper SD-WAN connectors.
func NewConnectorJuniperSdwanCore(ac *AlkiraClient) (*Core[ConnectorJuniperSdwanConfig], error) {
	return NewCore[ConnectorJuniperSdwanConfig](ac, connectorJuniperSdwanDescriptor)
}

// CreateConnectorJuniperSdwan creates a Juniper SD-WAN connector.
func (ac *AlkiraClient) CreateConnectorJuniperSdwan(ctx context.Context, c *ConnectorJuniperSdwanConfig) (*ConnectorJuniperSdwanConfig, *WriteResult, error) {
	core, err := NewConnectorJuniperSdwanCore(ac)
	if err != nil {
		return nil, nil, err
	}
	return core.Create(ctx, c, WriteOptions{})
}

// GetConnectorJuniperSdwan reads one Juniper SD-WAN connector and its raw body.
func (ac *AlkiraClient) GetConnectorJuniperSdwan(ctx context.Context, id string) (*ConnectorJuniperSdwanConfig, []byte, error) {
	core, err := NewConnectorJuniperSdwanCore(ac)
	if err != nil {
		return nil, nil, err
	}
	return core.Get(ctx, id)
}

// UpdateConnectorJuniperSdwan applies a merge patch to a Juniper SD-WAN connector.
func (ac *AlkiraClient) UpdateConnectorJuniperSdwan(ctx context.Context, id string, patch json.RawMessage) (*ConnectorJuniperSdwanConfig, *WriteResult, error) {
	core, err := NewConnectorJuniperSdwanCore(ac)
	if err != nil {
		return nil, nil, err
	}
	return core.Update(ctx, id, patch, ListEdits{})
}

// DeleteConnectorJuniperSdwan deletes a Juniper SD-WAN connector; a deployed
// one is marked for deletion until the next provision.
func (ac *AlkiraClient) DeleteConnectorJuniperSdwan(ctx context.Context, id string) (*WriteResult, error) {
	core, err := NewConnectorJuniperSdwanCore(ac)
	if err != nil {
		return nil, err
	}
	return core.Delete(ctx, id)
}

// ListConnectorJuniperSdwanPaged reads every Juniper SD-WAN connector through paged reads.
func (ac *AlkiraClient) ListConnectorJuniperSdwanPaged(ctx context.Context) ([]ConnectorJuniperSdwanConfig, error) {
	core, err := NewConnectorJuniperSdwanCore(ac)
	if err != nil {
		return nil, err
	}
	return core.ListPaged(ctx)
}
