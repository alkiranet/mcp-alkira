// Copyright (C) 2026 Alkira Inc. All Rights Reserved.

package tenant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// ConnectorPrismaSdwanConfig is the write model of a Prisma SD-WAN connector
// (TPS model/prismasdwan/PrismaSDWANConnector.java; GET /connectors reports
// its type as PRISMA_SDWAN). The fields follow the portal save body (karrawa
// prismaSdwanConfig/addOrEdit/utils.js:57-129); optional fields are pointers
// or omitempty slices, so a zero value is never sent. The connector holds no
// secret: each instance names a prisma-sdwan-connector-instance credential
// holding the ION token and secret.
type ConnectorPrismaSdwanConfig struct {
	ID json.Number `json:"id,omitempty" ak:"readonly"`
	// Name is at most 32 letters, digits and hyphens, unlike other connectors.
	Name        string  `json:"name" ak:"required,maxlen=32,charset=hyphen,src=PrismaSDWANConnector.java:76-79"`
	Description *string `json:"description,omitempty" ak:"maxlen=512,charset=description,src=PrismaSDWANConnector.java:81-83"`
	CXP         string  `json:"cxp" ak:"required,maxlen=128,trimmed,src=PrismaSDWANConnector.java:85-88"`
	Group       *string `json:"group,omitempty" ak:"maxlen=256,trimmed,charset=name,src=PrismaSDWANConnector.java:90-93"`
	Size        string  `json:"size" ak:"required,enum=SMALL|MEDIUM|LARGE|2LARGE|5LARGE|10LARGE,src=PrismaSDWANConnector.java:103-105"`
	BillingTags []int64 `json:"billingTags,omitempty"`
	// TunnelProtocol defaults to IPSEC; GRE is refused on an Azure CXP
	// (PrismaSDWANConnectorValidator.java:35-48) and the protocol cannot
	// change after the connector is provisioned
	// (PrismaSDWANConnectorServiceImpl.java:129-133).
	TunnelProtocol *string `json:"tunnelProtocol,omitempty" ak:"enum=IPSEC|GRE,src=PrismaSDWANConnector.java:121-122"`
	Enabled        *bool   `json:"enabled,omitempty"`
	// Instances are the ION appliances, one or two.
	Instances []ConnectorPrismaSdwanInstanceConfig `json:"instances" ak:"required,minitems=1,maxitems=2,distinct=hostName,src=PrismaSDWANConnector.java:110-114"`
	// PrismaSDWANVRFMappings map VRFs to segment ids; the segments differ and
	// every mapping carries the same gatewayBgpAsn
	// (PrismaSDWANConnectorValidator.java:52-91).
	PrismaSDWANVRFMappings []ConnectorPrismaSdwanVRFMappingConfig `json:"prismaSDWANVRFMappings" ak:"required,minitems=1,distinct=segmentId,src=PrismaSDWANConnector.java:116-119|PrismaSDWANConnectorValidator.java:52-66"`
	// ScaleGroupID: without SCALE-GROUPS-FOR-USER-AND-SITES the backend
	// refuses a set value with 403 (PrismaSDWANConnectorServiceImpl.java:118-121).
	ScaleGroupID *string `json:"scaleGroupId,omitempty" ak:"flag=SCALE-GROUPS-FOR-USER-AND-SITES"`
	// AllowList: without RELEASE-CONNECTOR-PRISMA-SDWAN-ALLOW-LIST the backend
	// refuses a non-empty list with 403 (PrismaSDWANConnectorServiceImpl.java:104;
	// AllowListFeatureFlagGuard.java:13-22).
	AllowList []string `json:"allowList,omitempty" ak:"maxitems=8,flag=RELEASE-CONNECTOR-PRISMA-SDWAN-ALLOW-LIST,src=PrismaSDWANConnector.java:131-133"`

	GroupID         *int64  `json:"groupId,omitempty" ak:"readonly"`
	ImplicitGroupID *int64  `json:"implicitGroupId,omitempty" ak:"readonly"`
	ProvisionState  *string `json:"provisionState,omitempty" ak:"readonly"`
	// State and PreviousState come from the GET /connectors row.
	State         string `json:"state,omitempty" ak:"readonly"`
	PreviousState string `json:"previousState,omitempty" ak:"readonly"`
}

// ConnectorPrismaSdwanInstanceConfig is one ION appliance
// (PrismaSDWANConnectorInstance.java:23-43). The backend names it
// <connector>-<hostName> (PrismaSDWANConnectorServiceImpl.java:178). After
// the instance is provisioned ionModel, version, hostName and credentialId
// cannot change (:210-229).
type ConnectorPrismaSdwanInstanceConfig struct {
	ID       json.Number `json:"id,omitempty"`
	Name     *string     `json:"name,omitempty" ak:"readonly"`
	HostName string      `json:"hostName" ak:"required,maxlen=32,charset=hyphen,src=PrismaSDWANConnectorInstance.java:30-33"`
	// CredentialID names a prisma-sdwan-connector-instance credential
	// holding the ION token and secret.
	CredentialID string `json:"credentialId" ak:"required,trimmed,src=PrismaSDWANConnectorInstance.java:35-36"`
	// IonModel and Version must name a Prisma SD-WAN image of the CXP and
	// size (PrismaSDWANConnectorServiceImpl.java:580-594).
	IonModel string `json:"ionModel" ak:"required,src=PrismaSDWANConnectorInstance.java:38-39"`
	Version  string `json:"version" ak:"required,src=PrismaSDWANConnectorInstance.java:41-42"`
}

// ConnectorPrismaSdwanVRFMappingConfig is one prismaSDWANVRFMappings entry
// (PrismaSDWANVRFMapping.java:25-47). gatewayBgpAsn must differ from the
// segment's ASN (PrismaSDWANConnectorServiceImpl.java:106-113).
type ConnectorPrismaSdwanVRFMappingConfig struct {
	SegmentID     *int64 `json:"segmentId,omitempty" ak:"required,src=PrismaSDWANVRFMapping.java:27-28"`
	GatewayBgpAsn *int64 `json:"gatewayBgpAsn,omitempty" ak:"required,range=1..4294967295,src=PrismaSDWANVRFMapping.java:30-33"`
	VrfName       string `json:"vrfName" ak:"required,maxlen=32,charset=name,src=PrismaSDWANVRFMapping.java:35-38"`
	// AdvertiseOnPremRoutes and DisableInternetExit follow the portal's "No"
	// defaults (karrawa prismaSdwanConfig/addOrEdit/utils.js:52-53, :99-101):
	// on-prem routes not advertised, and disableInternetExit true. The
	// backend default of disableInternetExit is false (PrismaSDWANVRFMapping.java:44-46).
	AdvertiseOnPremRoutes *bool `json:"advertiseOnPremRoutes,omitempty"`
	DisableInternetExit   *bool `json:"disableInternetExit,omitempty" ak:"default=true"`
}

// connectorPrismaSdwanDescriptor: GET, PUT and DELETE answer a missing id
// with 404 AK000003, as every connector does. prismaSDWANVRFMappings
// identifies the family in the GET body and PRISMA_SDWAN in the GET
// /connectors row, which also carries the state the D13 guard reads.
// Instances merge by id. The portal saves without ?async=true
// (karrawa src/_api/prismaSdwan.js:14-31).
var connectorPrismaSdwanDescriptor = Descriptor{
	Collection:         "prisma-sdwan-connectors",
	FamilyType:         FamilyCheck{Field: "prismaSDWANVRFMappings"},
	ConnectorType:      "PRISMA_SDWAN",
	InUse:              slices.Concat(sdwanInUse, connectorPolicyInUse),
	Duplicate:          sdwanDuplicate,
	Provisionable:      true,
	MarkedRowLifecycle: true,
	DocState:           DocStatePlainGet,
	Uniqueness:         Uniqueness{Key: "name", Scope: ScopeConnectorsGroups},
	IDMatchedArrays:    []string{"instances"},
	StateGuard:         StateGuardD13,
	Service:            ServiceTPS,
	CrossCheck:         checkConnectorPrismaSdwan,
	Flags: []FlagRule{
		{Flag: "SCALE-GROUPS-FOR-USER-AND-SITES", Effect: FlagIncludeField, Field: "scaleGroupId", UISource: "src/views/network/provision/objectConfig/prismaSdwanConfig/addOrEdit/index.js:581|:698"},
		{Flag: "RELEASE-CONNECTOR-PRISMA-SDWAN-ALLOW-LIST", Effect: FlagIncludeField, Field: "allowList", UISource: "src/views/network/provision/objectConfig/prismaSdwanConfig/addOrEdit/index.js:768|:862"},
	},
}

// checkConnectorPrismaSdwan adds to the name rule the backend's cross-field
// rules: GRE is refused on a CXP whose name contains "azure", in any case
// (PrismaSDWANConnectorValidator.java:43-47), and every VRF mapping carries
// the same gatewayBgpAsn (:69-91).
func checkConnectorPrismaSdwan(m map[string]any) error {
	errs := []error{checkConnectorName(m)}
	if tp, _ := m["tunnelProtocol"].(string); tp == "GRE" {
		if cxp, _ := m["cxp"].(string); strings.Contains(strings.ToLower(cxp), "azure") {
			errs = append(errs, fmt.Errorf("tunnelProtocol GRE is not supported on Azure cxp %s; use IPSEC", cxp))
		}
	}
	maps, _ := m["prismaSDWANVRFMappings"].([]any)
	var first any
	for _, v := range maps {
		mm, _ := v.(map[string]any)
		asn := mm["gatewayBgpAsn"]
		if asn == nil {
			continue
		}
		if first == nil {
			first = asn
		} else if fmt.Sprint(first) != fmt.Sprint(asn) {
			errs = append(errs, fmt.Errorf("every prismaSDWANVRFMappings entry must have the same gatewayBgpAsn; found %v and %v", first, asn))
			break
		}
	}
	return errors.Join(errs...)
}

// ConnectorPrismaSdwanDescriptor returns the Prisma SD-WAN connector write descriptor.
func ConnectorPrismaSdwanDescriptor() Descriptor { return connectorPrismaSdwanDescriptor.clone() }

// NewConnectorPrismaSdwanCore returns the write core for Prisma SD-WAN connectors.
func NewConnectorPrismaSdwanCore(ac *AlkiraClient) (*Core[ConnectorPrismaSdwanConfig], error) {
	return NewCore[ConnectorPrismaSdwanConfig](ac, connectorPrismaSdwanDescriptor)
}

// CreateConnectorPrismaSdwan creates a Prisma SD-WAN connector.
func (ac *AlkiraClient) CreateConnectorPrismaSdwan(ctx context.Context, c *ConnectorPrismaSdwanConfig) (*ConnectorPrismaSdwanConfig, *WriteResult, error) {
	core, err := NewConnectorPrismaSdwanCore(ac)
	if err != nil {
		return nil, nil, err
	}
	return core.Create(ctx, c, WriteOptions{})
}

// GetConnectorPrismaSdwan reads one Prisma SD-WAN connector and its raw body.
func (ac *AlkiraClient) GetConnectorPrismaSdwan(ctx context.Context, id string) (*ConnectorPrismaSdwanConfig, []byte, error) {
	core, err := NewConnectorPrismaSdwanCore(ac)
	if err != nil {
		return nil, nil, err
	}
	return core.Get(ctx, id)
}

// UpdateConnectorPrismaSdwan applies a merge patch to a Prisma SD-WAN connector.
func (ac *AlkiraClient) UpdateConnectorPrismaSdwan(ctx context.Context, id string, patch json.RawMessage) (*ConnectorPrismaSdwanConfig, *WriteResult, error) {
	core, err := NewConnectorPrismaSdwanCore(ac)
	if err != nil {
		return nil, nil, err
	}
	return core.Update(ctx, id, patch, ListEdits{})
}

// DeleteConnectorPrismaSdwan deletes a Prisma SD-WAN connector; a deployed
// one is marked for deletion until the next provision.
func (ac *AlkiraClient) DeleteConnectorPrismaSdwan(ctx context.Context, id string) (*WriteResult, error) {
	core, err := NewConnectorPrismaSdwanCore(ac)
	if err != nil {
		return nil, err
	}
	return core.Delete(ctx, id)
}

// ListConnectorPrismaSdwanPaged reads every Prisma SD-WAN connector through paged reads.
func (ac *AlkiraClient) ListConnectorPrismaSdwanPaged(ctx context.Context) ([]ConnectorPrismaSdwanConfig, error) {
	core, err := NewConnectorPrismaSdwanCore(ac)
	if err != nil {
		return nil, err
	}
	return core.ListPaged(ctx)
}
