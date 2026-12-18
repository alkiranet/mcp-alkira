// Copyright (C) 2026 Alkira Inc. All Rights Reserved.

package tenant

import (
	"context"
	"encoding/json"
	"errors"
)

// F5VServerEndpointConfig is the write model of an F5 vServer endpoint (TPS
// model/f5/F5vServerEndPoint.java): a virtual server published on the
// instances of one F5 load balancer service.
type F5VServerEndpointConfig struct {
	ID          json.Number `json:"id,omitempty" ak:"readonly"`
	Name        string      `json:"name" ak:"required,maxlen=256,charset=hyphen,src=F5vServerEndPoint.java:70-73"`
	Description *string     `json:"description,omitempty" ak:"maxlen=512,charset=description,src=F5vServerEndPoint.java:75-77"`
	// Type, Segment, FqdnPrefix, F5ServiceID and Snat cannot change
	// (F5vServerEndPointServiceImpl.java:295-345).
	Type       string  `json:"type" ak:"required,immutable,enum=ELB|ILB,src=F5vServerEndPoint.java:79-80|:161-167"`
	FqdnPrefix *string `json:"fqdnPrefix,omitempty" ak:"immutable,maxlen=255,src=F5vServerEndPoint.java:82-84"`
	// PortRanges holds -1, a port or a range such as 8000-8080.
	PortRanges  []string `json:"portRanges,omitempty" ak:"src=F5vServerEndPoint.java:86-87"`
	Segment     string   `json:"segment" ak:"required,immutable,src=F5vServerEndPoint.java:89-90"`
	Protocol    string   `json:"protocol" ak:"required,enum=TCP|UDP|ICMP,src=F5vServerEndPoint.java:92-93|:169-175"`
	F5ServiceID *int64   `json:"f5ServiceId" ak:"required,immutable,src=F5vServerEndPoint.java:95-96"`
	// F5ServiceInstanceIDs holds one or two instance ids of the F5 service.
	F5ServiceInstanceIDs []int64                        `json:"f5ServiceInstanceIds" ak:"required,minitems=1,maxitems=2,src=F5vServerEndPoint.java:98-100"`
	Snat                 string                         `json:"snat" ak:"required,immutable,enum=AUTOMAP|NONE,src=F5vServerEndPoint.java:102-103|:177-182"`
	DestinationEndpoints *F5VServerEndpointDestinations `json:"destinationEndpoints,omitempty"`

	TenantID            *int64          `json:"tenantId,omitempty" ak:"readonly"`
	TenantNetworkID     *int64          `json:"tenantNetworkId,omitempty" ak:"readonly"`
	InternalName        string          `json:"internalName,omitempty" ak:"readonly"`
	F5SegmentID         *int64          `json:"f5SegmentId,omitempty" ak:"readonly"`
	InstanceNicMap      json.RawMessage `json:"instanceNicMap,omitempty" ak:"readonly"`
	Metadata            json.RawMessage `json:"metadata,omitempty" ak:"readonly"`
	LastConfigUpdatedAt *int64          `json:"lastConfigUpdatedAt,omitempty" ak:"readonly"`
	DocState            string          `json:"docState,omitempty" ak:"readonly"`
	State               string          `json:"state,omitempty" ak:"readonly"`
}

// F5VServerEndpointDestinations is F5vServerEndPoint.DestinationEndpoints,
// required for an ILB endpoint with snat NONE.
type F5VServerEndpointDestinations struct {
	PortRanges  []string `json:"portRanges" ak:"required,minitems=1,maxitems=4,src=F5vServerEndPoint.java:151-154"`
	IPAddresses []string `json:"ipAddresses" ak:"required,minitems=1,maxitems=16,src=F5vServerEndPoint.java:155-157"`
}

// f5VServerEndpointDescriptor: the collection is a TPS network CRUD
// collection, as DNS server lists are: 404 for a missing id, docState left
// out while ADDED, and a DELETE that removes the row at once
// (F5vServerEndPointServiceImpl.java:249-259). Names are unique in the
// network (:450-463).
var f5VServerEndpointDescriptor = Descriptor{
	Collection:    "f5-vserver-endpoints",
	FamilyType:    FamilyCheck{Field: "f5ServiceId"},
	InUse:         []Signature{{Status: 409, Code: "AK000001"}},
	Duplicate:     []Signature{{Status: 400, FieldCode: "constraint.notunique"}},
	Provisionable: true,
	DocState:      DocStateMissingIsAdded,
	Uniqueness:    Uniqueness{Key: "name", Scope: ScopeCollection},
	Service:       ServiceTPS,
	CrossCheck:    checkF5VServerEndpoint,
	PatchCheck:    checkF5VServerEndpointPatch,
}

// checkF5VServerEndpointPatch refuses to clear stored destinationEndpoints:
// TPS ignores an empty value and answers success
// (F5vServerEndPointServiceImpl.java:229).
func checkF5VServerEndpointPatch(stored, patch map[string]any) error {
	v, set := patch["destinationEndpoints"]
	if old, _ := stored["destinationEndpoints"].(map[string]any); !set || len(old) == 0 {
		return nil
	}
	dest, _ := v.(map[string]any)
	cleared := len(dest) == 0
	for _, e := range dest {
		cleared = cleared || e == nil
	}
	if cleared {
		return errors.New("destinationEndpoints cannot be cleared once set: the backend keeps the stored value")
	}
	return nil
}

// checkF5VServerEndpoint checks the type rules of
// F5vServerEndPointValidator.java:14-60. The validator refuses BOTH, which
// it checks against the ELB and the ILB rules at once, so type is ELB or ILB.
func checkF5VServerEndpoint(m map[string]any) error {
	var errs []error
	fqdn, _ := m["fqdnPrefix"].(string)
	_, dest := m["destinationEndpoints"].(map[string]any)
	ports, _ := m["portRanges"].([]any)
	switch m["type"] {
	case "ELB":
		if fqdn == "" {
			errs = append(errs, errors.New("fqdnPrefix is required when type is ELB"))
		}
	case "ILB":
		if fqdn != "" {
			errs = append(errs, errors.New("fqdnPrefix must be empty when type is ILB"))
		}
		switch m["snat"] {
		case "NONE":
			if !dest {
				errs = append(errs, errors.New("destinationEndpoints is required when type is ILB and snat is NONE"))
			}
		case "AUTOMAP":
			if dest || len(ports) > 0 {
				errs = append(errs, errors.New("destinationEndpoints and portRanges must be empty when type is ILB and snat is AUTOMAP"))
			}
		}
	}
	return errors.Join(errs...)
}

// F5VServerEndpointDescriptor returns the F5 vServer endpoint write descriptor.
func F5VServerEndpointDescriptor() Descriptor { return f5VServerEndpointDescriptor.clone() }

// NewF5VServerEndpointCore returns the write core for F5 vServer endpoints.
func NewF5VServerEndpointCore(ac *AlkiraClient) (*Core[F5VServerEndpointConfig], error) {
	return NewCore[F5VServerEndpointConfig](ac, f5VServerEndpointDescriptor)
}

// CreateF5VServerEndpoint creates an F5 vServer endpoint.
func (ac *AlkiraClient) CreateF5VServerEndpoint(ctx context.Context, e *F5VServerEndpointConfig) (*F5VServerEndpointConfig, *WriteResult, error) {
	core, err := NewF5VServerEndpointCore(ac)
	if err != nil {
		return nil, nil, err
	}
	return core.Create(ctx, e, WriteOptions{})
}

// GetF5VServerEndpoint reads one F5 vServer endpoint and its raw body.
func (ac *AlkiraClient) GetF5VServerEndpoint(ctx context.Context, id string) (*F5VServerEndpointConfig, []byte, error) {
	core, err := NewF5VServerEndpointCore(ac)
	if err != nil {
		return nil, nil, err
	}
	return core.Get(ctx, id)
}

// UpdateF5VServerEndpoint applies a merge patch to an F5 vServer endpoint.
func (ac *AlkiraClient) UpdateF5VServerEndpoint(ctx context.Context, id string, patch json.RawMessage) (*F5VServerEndpointConfig, *WriteResult, error) {
	core, err := NewF5VServerEndpointCore(ac)
	if err != nil {
		return nil, nil, err
	}
	return core.Update(ctx, id, patch, ListEdits{})
}

// DeleteF5VServerEndpoint deletes an F5 vServer endpoint.
func (ac *AlkiraClient) DeleteF5VServerEndpoint(ctx context.Context, id string) (*WriteResult, error) {
	core, err := NewF5VServerEndpointCore(ac)
	if err != nil {
		return nil, err
	}
	return core.Delete(ctx, id)
}

// ListF5VServerEndpointsPaged reads every F5 vServer endpoint through paged reads.
func (ac *AlkiraClient) ListF5VServerEndpointsPaged(ctx context.Context) ([]F5VServerEndpointConfig, error) {
	core, err := NewF5VServerEndpointCore(ac)
	if err != nil {
		return nil, err
	}
	return core.ListPaged(ctx)
}
