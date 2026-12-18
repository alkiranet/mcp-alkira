// Copyright (C) 2026 Alkira Inc. All Rights Reserved.

package tenant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

// ServiceBluecatConfig is the read and write model of a BlueCat service
// (TPS model/BluecatService.java). The body carries credential ids only; the
// BDDS licence and Edge credentials are created in the portal.
type ServiceBluecatConfig struct {
	ID          json.Number `json:"id,omitempty" ak:"readonly"`
	Name        string      `json:"name" ak:"required,maxlen=256,trimmed,charset=name,src=BluecatService.java:57-61"`
	Description *string     `json:"description,omitempty" ak:"maxlen=512,charset=description,src=BluecatService.java:63-65"`
	CXP         string      `json:"cxp" ak:"required,immutable,maxlen=128,trimmed,src=BluecatService.java:71-74|ServiceLogicImpl.java:891"`
	// Segments holds one segment name; it cannot change once the service
	// has left PENDING (BluecatServiceLogicImpl.java:709-715).
	Segments    []string `json:"segments" ak:"required,minitems=1,maxitems=1,trimmed,src=BluecatService.java:76-80"`
	BillingTags []int64  `json:"billingTags,omitempty" ak:"maxitems=5,flag=BILLING-TAGS,src=BluecatService.java:82-84"`
	// GlobalCidrListID names a global CIDR list of the service's CXP tagged
	// BLUECAT (BluecatServiceLogicImpl.java:791-826).
	GlobalCidrListID *int64                   `json:"globalCidrListId" ak:"required,src=BluecatService.java:86-87"`
	BddsAnycast      *ServiceBluecatAnycast   `json:"bddsAnycast,omitempty"`
	EdgeAnycast      *ServiceBluecatAnycast   `json:"edgeAnycast,omitempty"`
	ServiceGroupName string                   `json:"serviceGroupName" ak:"required,trimmed,src=BluecatService.java:95-97"`
	Instances        []ServiceBluecatInstance `json:"instances" ak:"required,minitems=1,maxitems=8,src=BluecatService.java:99-103"`

	InternalName                string `json:"internalName,omitempty" ak:"readonly"`
	State                       string `json:"state,omitempty" ak:"readonly"`
	PreviousState               string `json:"previousState,omitempty" ak:"readonly"`
	Size                        string `json:"size,omitempty" ak:"readonly"`
	LicenseType                 string `json:"licenseType,omitempty" ak:"readonly"`
	ServiceGroupID              *int64 `json:"serviceGroupId,omitempty" ak:"readonly"`
	ServiceGroupImplicitGroupID *int64 `json:"serviceGroupImplicitGroupId,omitempty" ak:"readonly"`
}

// ServiceBluecatAnycast is BluecatService.Anycast: backupCxps needs ips
// (BluecatServiceValidator.java:31-44).
type ServiceBluecatAnycast struct {
	Ips           []string `json:"ips,omitempty" ak:"maxitems=1,src=BluecatService.java:169-172"`
	BackupCxps    []string `json:"backupCxps,omitempty" ak:"maxitems=1,src=BluecatService.java:174-177"`
	RoutePolicyID *int64   `json:"routePolicyId,omitempty" ak:"readonly"`
	PrefixListID  *int64   `json:"prefixListId,omitempty" ak:"readonly"`
}

// ServiceBluecatInstance is one BlueCat instance (TPS
// BluecatServiceInstance.java). An update matches instances by id; one sent
// without id is created. A BDDS instance takes bddsOptions and an EDGE
// instance edgeOptions, never both (BluecatServiceInstanceValidator.java:15-38).
type ServiceBluecatInstance struct {
	ID          *int64              `json:"id,omitempty" ak:"readonly"`
	Type        string              `json:"type" ak:"required,enum=BDDS|EDGE,src=BluecatServiceInstance.java:43-44|:70-73"`
	BddsOptions *ServiceBluecatBdds `json:"bddsOptions,omitempty"`
	EdgeOptions *ServiceBluecatEdge `json:"edgeOptions,omitempty"`

	Name             string `json:"name,omitempty" ak:"readonly"`
	InternalName     string `json:"internalName,omitempty" ak:"readonly"`
	State            string `json:"state,omitempty" ak:"readonly"`
	ProductID        string `json:"productId,omitempty" ak:"readonly"`
	ManagementPrefix string `json:"managementPrefix,omitempty" ak:"readonly"`
	CxpBgpIP         string `json:"cxpBgpIp,omitempty" ak:"readonly"`
	CxpBgpAsn        string `json:"cxpBgpAsn,omitempty" ak:"readonly"`
	InstanceBgpIP    string `json:"instanceBgpIp,omitempty" ak:"readonly"`
	InstanceBgpAsn   string `json:"instanceBgpAsn,omitempty" ak:"readonly"`
}

// ServiceBluecatBdds is BluecatServiceInstance.BDDSOptions. The model of a
// provisioned instance cannot change (BluecatServiceLogicImpl.java:717-732).
type ServiceBluecatBdds struct {
	HostName            *string `json:"hostName,omitempty" ak:"maxlen=63,src=BluecatServiceInstance.java:82-83"`
	LicenseCredentialID string  `json:"licenseCredentialId" ak:"required,src=BluecatServiceInstance.java:85-86"`
	Model               string  `json:"model" ak:"required,trimmed,src=BluecatServiceInstance.java:88-90"`
	Version             string  `json:"version" ak:"required,src=BluecatServiceInstance.java:92-93"`
}

// ServiceBluecatEdge is BluecatServiceInstance.EdgeOptions.
type ServiceBluecatEdge struct {
	HostName     *string `json:"hostName,omitempty" ak:"maxlen=63,src=BluecatServiceInstance.java:107-108"`
	CredentialID string  `json:"credentialId" ak:"required,src=BluecatServiceInstance.java:110-111"`
	Version      string  `json:"version" ak:"required,src=BluecatServiceInstance.java:113-114"`
}

// serviceBluecatDescriptor: services share one id space, so GET
// /services/{id} (ServiceType BLUECAT, Defaults.java:472) refuses another
// type's id and supplies state and previousState. A missing id answers 404.
// Service names are unique across every service type. A DELETE is refused
// with 400 while the service group is used by a policy, a firewall zone or a
// segment resource, or the service is another BlueCat service's anycast
// backup (BluecatServiceLogicImpl.java:184-224). The D13 refusal shares
// constraint.invalid and reads "Cannot delete ... at this time"
// (ProvisionedEntityValidatorImpl.java:57), so the message tells them apart.
var serviceBluecatDescriptor = Descriptor{
	Collection: "bluecat-services",
	FamilyType: FamilyCheck{Field: "globalCidrListId"},
	InUse: []Signature{
		{Status: 400, Code: "AK000001", FieldCode: "constraint.invalid", Message: "cannot be deleted because "},
		{Status: 400, Code: "AK000002", Message: "is associated with segment resources"},
		{Status: 409, Code: "AK000001", Message: "is still referred externally"},
	},
	Duplicate:          []Signature{{Status: 409, Code: "AK000001", Message: "already exists"}},
	Provisionable:      true,
	MarkedRowLifecycle: true,
	DocState:           DocStatePlainGet,
	ServiceType:        "BLUECAT",
	Uniqueness:         Uniqueness{Key: "name", Scope: ScopeServices},
	IDMatchedArrays:    []string{"instances"},
	StateGuard:         StateGuardD13,
	Service:            ServiceTPS,
	CrossCheck:         checkServiceBluecat,
	Flags: []FlagRule{
		{Flag: "BILLING-TAGS", Effect: FlagIncludeField, Field: "billingTags", UISource: "src/views/network/provision/objectConfig/blueCatConfig/add/ServiceSegmentServiceGroupAndBillingTags/BillingTags.js:12"},
	},
}

// checkServiceBluecat checks the instance option and anycast rules of
// BluecatServiceInstanceValidator.java:15-38 and BluecatServiceValidator.java:31-78.
func checkServiceBluecat(m map[string]any) error {
	var errs []error
	insts, _ := m["instances"].([]any)
	var bdds, edge bool
	for i, v := range insts {
		in, _ := v.(map[string]any)
		_, hasB := in["bddsOptions"].(map[string]any)
		_, hasE := in["edgeOptions"].(map[string]any)
		switch in["type"] {
		case "BDDS":
			bdds = true
			if !hasB || hasE {
				errs = append(errs, fmt.Errorf("instances[%d]: a BDDS instance takes bddsOptions and no edgeOptions", i))
			}
		case "EDGE":
			edge = true
			if !hasE || hasB {
				errs = append(errs, fmt.Errorf("instances[%d]: an EDGE instance takes edgeOptions and no bddsOptions", i))
			}
		}
	}
	on := func(k string) bool {
		a, _ := m[k].(map[string]any)
		ips, _ := a["ips"].([]any)
		if backups, _ := a["backupCxps"].([]any); len(backups) > 0 && len(ips) == 0 {
			errs = append(errs, fmt.Errorf("%s.ips must be set with %s.backupCxps", k, k))
		}
		return len(ips) > 0
	}
	bOn, eOn := on("bddsAnycast"), on("edgeAnycast")
	switch {
	case bdds && edge && bOn != eOn:
		errs = append(errs, errors.New("a service with BDDS and EDGE instances sets both bddsAnycast.ips and edgeAnycast.ips, or neither"))
	case !edge && eOn:
		errs = append(errs, errors.New("edgeAnycast needs an EDGE instance"))
	case !bdds && bOn:
		errs = append(errs, errors.New("bddsAnycast needs a BDDS instance"))
	}
	return errors.Join(errs...)
}

// ServiceBluecatDescriptor returns the BlueCat service write descriptor.
func ServiceBluecatDescriptor() Descriptor { return serviceBluecatDescriptor.clone() }

// NewServiceBluecat returns the read API of BlueCat services.
func NewServiceBluecat(ac *AlkiraClient) *AlkiraApi[ServiceBluecatConfig] {
	uri := fmt.Sprintf("%s/tenantnetworks/%s/bluecat-services", ac.URI, ac.TenantNetworkId)
	return &AlkiraApi[ServiceBluecatConfig]{ac, uri, PaginationOn}
}

// CreateServiceBluecat creates a BlueCat service.
func (ac *AlkiraClient) CreateServiceBluecat(ctx context.Context, s *ServiceBluecatConfig) (*ServiceBluecatConfig, *WriteResult, error) {
	core, err := NewCore[ServiceBluecatConfig](ac, serviceBluecatDescriptor)
	if err != nil {
		return nil, nil, err
	}
	return core.Create(ctx, s, WriteOptions{})
}

// GetServiceBluecat reads one BlueCat service and its raw body.
func (ac *AlkiraClient) GetServiceBluecat(ctx context.Context, id string) (*ServiceBluecatConfig, []byte, error) {
	core, err := NewCore[ServiceBluecatConfig](ac, serviceBluecatDescriptor)
	if err != nil {
		return nil, nil, err
	}
	return core.Get(ctx, id)
}

// UpdateServiceBluecat applies a merge patch to a BlueCat service.
func (ac *AlkiraClient) UpdateServiceBluecat(ctx context.Context, id string, patch json.RawMessage) (*ServiceBluecatConfig, *WriteResult, error) {
	core, err := NewCore[ServiceBluecatConfig](ac, serviceBluecatDescriptor)
	if err != nil {
		return nil, nil, err
	}
	return core.Update(ctx, id, patch, ListEdits{})
}

// DeleteServiceBluecat deletes a BlueCat service; a deployed one is marked
// for deletion until the next provision.
func (ac *AlkiraClient) DeleteServiceBluecat(ctx context.Context, id string) (*WriteResult, error) {
	core, err := NewCore[ServiceBluecatConfig](ac, serviceBluecatDescriptor)
	if err != nil {
		return nil, err
	}
	return core.Delete(ctx, id)
}
