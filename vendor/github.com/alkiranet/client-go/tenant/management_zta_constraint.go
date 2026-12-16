// Copyright (C) 2026 Alkira Inc. All Rights Reserved.

package tenant

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
)

// ZtaConstraintConfig is the write model of a zero trust access constraint
// (user-manager models/zta/ZeroTrustAccessConstraint.java), a tenant-level
// object at /zero-trust-access-constraints with a UUID id. Every change
// other than the description writes a new version and refreshes the
// profiles that use the constraint (ZeroTrustAccessConstraintServiceImpl.java:191-211).
type ZtaConstraintConfig struct {
	ID          string  `json:"id,omitempty" ak:"readonly"`
	Name        string  `json:"name" ak:"required,maxlen=256,charset=name,trimmed,src=ZeroTrustAccessConstraint.java:48-53"`
	Description *string `json:"description,omitempty" ak:"maxlen=512,charset=name,trimmed,src=ZeroTrustAccessConstraint.java:55-59"`
	// Category is one of GET /zero-trust-access-categories; every condition's
	// attribute definition must be of it (ZeroTrustAccessConstraintServiceImpl.java:270-277).
	Category   string                   `json:"category" ak:"required,maxlen=256,src=ZeroTrustAccessConstraint.java:62-64"`
	Conditions []ZtaConstraintCondition `json:"conditions" ak:"required,minitems=1,maxitems=100,src=ZeroTrustAccessConstraint.java:66-68"`

	Version        string `json:"version,omitempty" ak:"readonly"`
	ConstraintType string `json:"constraintType,omitempty" ak:"readonly"`
	Type           string `json:"type,omitempty" ak:"readonly"`
	TenantID       *int64 `json:"tenantId,omitempty" ak:"readonly"`
	DocState       string `json:"docState,omitempty" ak:"readonly"`
	CreatedAt      *int64 `json:"createdAt,omitempty" ak:"readonly"`
	UpdatedAt      *int64 `json:"updatedAt,omitempty" ak:"readonly"`
}

// ZtaConstraintCondition is one condition. The backend does not cascade
// bean validation into conditions, so the required fields here are the
// ones its service dereferences (ZeroTrustAccessConstraintServiceImpl.java:327-357).
type ZtaConstraintCondition struct {
	ID                  string                  `json:"id,omitempty" ak:"readonly"`
	AttributeDefinition *ZtaAttributeDefinition `json:"attributeDefinition" ak:"required"`
	Operator            string                  `json:"operator" ak:"required,enum=EQ|GT|LT|LTE|GTE|LIKE|COLLECT|IN|EXISTS|NOT_IN|NOT_EQ,src=ZeroTrustAccessOperator.java:10-22"`
	Values              []string                `json:"values,omitempty"`
}

// ZtaAttributeDefinition names an attribute definition by category and
// name, as the portal sends it (CreateConstraint.js:79-118). A GET returns
// the whole definition; an update resends it as stored.
type ZtaAttributeDefinition struct {
	Name     string `json:"name" ak:"required"`
	Category string `json:"category" ak:"required"`
}

// singleValueOperators take exactly one value (ZeroTrustAccessConstraintServiceImpl.java:62-63, :355-357).
var singleValueOperators = []string{"EQ", "NOT_EQ", "GT", "GTE", "LT", "LTE"}

// ztaConstraintCheck holds every condition to the constraint's category
// and the single-value operators to one value.
func ztaConstraintCheck(body map[string]any) error {
	category, _ := body["category"].(string)
	conds, _ := body["conditions"].([]any)
	for i, c := range conds {
		m, _ := c.(map[string]any)
		if ad, ok := m["attributeDefinition"].(map[string]any); ok && category != "" && ad["category"] != category {
			return fmt.Errorf("conditions[%d].attributeDefinition.category must equal category %q", i, category)
		}
		op, _ := m["operator"].(string)
		vals, _ := m["values"].([]any)
		if slices.Contains(singleValueOperators, op) && len(vals) != 1 {
			return fmt.Errorf("conditions[%d]: operator %s takes exactly one value", i, op)
		}
	}
	return nil
}

// ztaConstraintDescriptor: a GET of a missing or deleted id answers 400
// with field code constraint.notexist, a PUT 404 AK000003
// (ZeroTrustAccessConstraintServiceImpl.java:150-157, :174-180). A DELETE
// of a missing id fails on a null dereference, so the pre-GET is what
// answers not found. A delete refused while profiles use the constraint
// answers 409 AK000001 (:279-288); a taken name 400 constraint.exists
// (:262-268). The list is paged with the total in hits (:106-111). Deleted
// rows keep docState DELETED and the GET hides them. Writes apply at once.
// The portal shows the zero trust pages only with ZTNA-PHASE-1.
var ztaConstraintDescriptor = Descriptor{
	Collection:     "zero-trust-access-constraints",
	TenantLevel:    true,
	FamilyType:     FamilyCheck{Field: "conditions"},
	NotFound:       []Signature{{Status: 400, FieldCode: "constraint.notexist"}, {Status: 404, Code: "AK000003"}},
	DeleteNotFound: []Signature{{Status: 400, FieldCode: "constraint.notexist"}},
	InUse:          []Signature{{Status: 409, Code: "AK000001", Message: "is in use"}},
	Duplicate:      []Signature{{Status: 400, FieldCode: "constraint.exists"}},
	DocState:       DocStateMissingIsAdded,
	Uniqueness:     Uniqueness{Key: "name", Scope: ScopeCollection},
	Service:        ServiceUserManager,
	CrossCheck:     ztaConstraintCheck,
	Flags: []FlagRule{
		{Flag: "ZTNA-PHASE-1", Effect: FlagTypeAvailable, UISource: "src/layout/menuItems.js:464"},
	},
}

// ZtaConstraintDescriptor returns the zero trust access constraint write descriptor.
func ZtaConstraintDescriptor() Descriptor { return ztaConstraintDescriptor.clone() }

// CreateZtaConstraint creates a zero trust access constraint.
func (ac *AlkiraClient) CreateZtaConstraint(ctx context.Context, c *ZtaConstraintConfig) (*ZtaConstraintConfig, *WriteResult, error) {
	core, err := NewCore[ZtaConstraintConfig](ac, ztaConstraintDescriptor)
	if err != nil {
		return nil, nil, err
	}
	return core.Create(ctx, c, WriteOptions{})
}

// GetZtaConstraint reads one zero trust access constraint and its raw body.
func (ac *AlkiraClient) GetZtaConstraint(ctx context.Context, id string) (*ZtaConstraintConfig, []byte, error) {
	core, err := NewCore[ZtaConstraintConfig](ac, ztaConstraintDescriptor)
	if err != nil {
		return nil, nil, err
	}
	return core.Get(ctx, id)
}

// UpdateZtaConstraint applies a merge patch to a zero trust access constraint.
func (ac *AlkiraClient) UpdateZtaConstraint(ctx context.Context, id string, patch json.RawMessage) (*ZtaConstraintConfig, *WriteResult, error) {
	core, err := NewCore[ZtaConstraintConfig](ac, ztaConstraintDescriptor)
	if err != nil {
		return nil, nil, err
	}
	return core.Update(ctx, id, patch, ListEdits{})
}

// DeleteZtaConstraint deletes a zero trust access constraint.
func (ac *AlkiraClient) DeleteZtaConstraint(ctx context.Context, id string) (*WriteResult, error) {
	core, err := NewCore[ZtaConstraintConfig](ac, ztaConstraintDescriptor)
	if err != nil {
		return nil, err
	}
	return core.Delete(ctx, id)
}

// ListZtaConstraintPaged reads every zero trust access constraint through paged reads.
func (ac *AlkiraClient) ListZtaConstraintPaged(ctx context.Context) ([]ZtaConstraintConfig, error) {
	core, err := NewCore[ZtaConstraintConfig](ac, ztaConstraintDescriptor)
	if err != nil {
		return nil, err
	}
	return core.ListPaged(ctx)
}
