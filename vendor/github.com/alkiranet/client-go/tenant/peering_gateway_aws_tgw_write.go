// Copyright (C) 2026 Alkira Inc. All Rights Reserved.

package tenant

import (
	"context"
	"encoding/json"
)

// PeeringGatewayAwsTgwConfig is the write model of an AWS TGW peering
// gateway (TPS model/peeringgateway/TransitGateway.java). An update changes
// only description (TransitGatewayServiceImpl.java:414-424); the other
// fields are kept as stored.
type PeeringGatewayAwsTgwConfig struct {
	ID          json.Number `json:"id,omitempty" ak:"readonly"`
	Name        string      `json:"name" ak:"required,immutable,maxlen=256,charset=slug,src=TransitGateway.java:54-58"`
	Description *string     `json:"description,omitempty" ak:"maxlen=512,charset=name,src=TransitGateway.java:60-63"`
	CXP         string      `json:"cxp" ak:"required,immutable,trimmed,src=TransitGateway.java:65-66"`
	AwsRegion   string      `json:"awsRegion" ak:"required,immutable,trimmed,src=TransitGateway.java:67-69"`
	Asn         *int64      `json:"asn" ak:"required,immutable,range=64512..65534|4200000000..4294967294,src=TransitGateway.java:71-73"`

	AwsTgwID                 string `json:"awsTgwId,omitempty" ak:"readonly"`
	ProviderTransitGatewayID string `json:"providerTransitGatewayId,omitempty" ak:"readonly"`
	AwsAccountID             string `json:"awsAccountId,omitempty" ak:"readonly"`
	State                    string `json:"state,omitempty" ak:"readonly"`
	FailureReason            string `json:"failureReason,omitempty" ak:"readonly"`
	InternalName             string `json:"internalName,omitempty" ak:"readonly"`
}

// peeringGatewayAwsTgwDescriptor: TPS /aws-tgws. The gateway is not staged:
// create sends the orchestrator request that builds the AWS transit gateway
// (TransitGatewayServiceImpl.java:139-163), delete sends the orchestrator
// delete and sets DELETING (:383-409), and an update of the description is
// written to AWS at once (:414-424). A GET by id of a missing id, or of a
// peering gateway of another type, answers 200 with an empty body (:202-208;
// AbstractPeeringGatewayController.java:105). DELETE answers a missing id
// with 404 AK000003 and refuses a gateway that still has a live attachment
// with 400 AK000002 (:385-403). A duplicate name, checked against peering
// gateways of every type, is refused with 400 constraint.invalid on field
// name (:144-146), a code TPS also gives other field errors, so no duplicate
// signature is set.
var peeringGatewayAwsTgwDescriptor = Descriptor{
	Collection:    "aws-tgws",
	FamilyType:    FamilyCheck{Field: "awsRegion"},
	EmptyNotFound: true,
	InUse: []Signature{
		{Status: 400, Code: "AK000002", Message: "cannot be deleted until transit gateway attachment"},
	},
	DocState:   DocStateMissingIsAdded,
	Uniqueness: Uniqueness{Key: "name", Scope: ScopeCollection},
	StateGuard: StateGuardNone,
	Service:    ServiceTPS,
	Paging:     PagingTotalHits,
	Volatile:   []string{"state", "failureReason", "awsTgwId", "providerTransitGatewayId", "awsAccountId"},
	Flags: []FlagRule{
		{Flag: "TGW-CONNECTOR", Effect: FlagTypeAvailable, UISource: "src/views/peeringGateways/gatewayLanding.js:24|:84"},
	},
}

// PeeringGatewayAwsTgwDescriptor returns the AWS TGW peering gateway write descriptor.
func PeeringGatewayAwsTgwDescriptor() Descriptor { return peeringGatewayAwsTgwDescriptor.clone() }

// NewPeeringGatewayAwsTgwCore returns the write core for AWS TGW peering gateways.
func NewPeeringGatewayAwsTgwCore(ac *AlkiraClient) (*Core[PeeringGatewayAwsTgwConfig], error) {
	return NewCore[PeeringGatewayAwsTgwConfig](ac, peeringGatewayAwsTgwDescriptor)
}

// CreatePeeringGatewayAwsTgw creates an AWS TGW peering gateway; TPS orders
// the AWS transit gateway at once.
func (ac *AlkiraClient) CreatePeeringGatewayAwsTgw(ctx context.Context, g *PeeringGatewayAwsTgwConfig) (*PeeringGatewayAwsTgwConfig, *WriteResult, error) {
	c, err := NewPeeringGatewayAwsTgwCore(ac)
	if err != nil {
		return nil, nil, err
	}
	return c.Create(ctx, g, WriteOptions{})
}

// GetPeeringGatewayAwsTgw reads one AWS TGW peering gateway and its raw body.
func (ac *AlkiraClient) GetPeeringGatewayAwsTgw(ctx context.Context, id string) (*PeeringGatewayAwsTgwConfig, []byte, error) {
	c, err := NewPeeringGatewayAwsTgwCore(ac)
	if err != nil {
		return nil, nil, err
	}
	return c.Get(ctx, id)
}

// UpdatePeeringGatewayAwsTgw applies a merge patch to an AWS TGW peering gateway.
func (ac *AlkiraClient) UpdatePeeringGatewayAwsTgw(ctx context.Context, id string, patch json.RawMessage) (*PeeringGatewayAwsTgwConfig, *WriteResult, error) {
	c, err := NewPeeringGatewayAwsTgwCore(ac)
	if err != nil {
		return nil, nil, err
	}
	return c.Update(ctx, id, patch, ListEdits{})
}

// DeletePeeringGatewayAwsTgw deletes an AWS TGW peering gateway; TPS
// refuses it while an attachment of the gateway is not deleted.
func (ac *AlkiraClient) DeletePeeringGatewayAwsTgw(ctx context.Context, id string) (*WriteResult, error) {
	c, err := NewPeeringGatewayAwsTgwCore(ac)
	if err != nil {
		return nil, err
	}
	return c.Delete(ctx, id)
}

// ListPeeringGatewayAwsTgwPaged reads every AWS TGW peering gateway through paged reads.
func (ac *AlkiraClient) ListPeeringGatewayAwsTgwPaged(ctx context.Context) ([]PeeringGatewayAwsTgwConfig, error) {
	c, err := NewPeeringGatewayAwsTgwCore(ac)
	if err != nil {
		return nil, err
	}
	return c.ListPaged(ctx)
}
