// Copyright (C) 2026 Alkira Inc. All Rights Reserved.

package tenant

import (
	"context"
	"encoding/json"
)

// ZtaProfileConfig is the write model of a zero trust access profile
// (user-manager models/zta/ZeroTrustAccessProfile.java). Ids are UUIDs.
type ZtaProfileConfig struct {
	ID          string  `json:"id,omitempty" ak:"readonly"`
	Name        string  `json:"name" ak:"required,maxlen=256,trimmed,charset=name,src=ZeroTrustAccessProfile.java:41-46"`
	Description *string `json:"description,omitempty" ak:"maxlen=512,trimmed,charset=name,src=ZeroTrustAccessProfile.java:48-52"`
	// Enabled defaults to true in the backend (ZeroTrustAccessProfile.java:58-59).
	Enabled       *bool               `json:"enabled,omitempty"`
	MatchCriteria *ZtaMatchCriteriaIn `json:"matchCriteria" ak:"required,src=ZeroTrustAccessProfile.java:54-56"`

	Version         string `json:"version,omitempty" ak:"readonly"`
	TenantID        *int64 `json:"tenantId,omitempty" ak:"readonly"`
	DeployedVersion string `json:"deployedVersion,omitempty" ak:"readonly"`
	ConstraintType  string `json:"constraintType,omitempty" ak:"readonly"`
	CreatedAt       *int64 `json:"createdAt,omitempty" ak:"readonly"`
	UpdatedAt       *int64 `json:"updatedAt,omitempty" ak:"readonly"`
	DeployedAt      *int64 `json:"deployedAt,omitempty" ak:"readonly"`
	DocState        string `json:"docState,omitempty" ak:"readonly"`
	Tag             *int64 `json:"tag,omitempty" ak:"readonly"`
}

// ZtaMatchCriteriaIn is the top-level boolean expression of a profile
// (ZeroTrustAccessBooleanExpression.java). Each constraints entry is either
// {"constraintType":"CATEGORY"|"PROFILE","name":...}, naming an existing
// constraint or another profile, or a nested
// {"constraintType":"EXPRESSION","operator":...,"constraints":[...]}. The
// backend allows three levels of nesting and 100 entries in all.
type ZtaMatchCriteriaIn struct {
	ConstraintType string `json:"constraintType,omitempty" ak:"readonly"`
	Operator       string `json:"operator" ak:"required,enum=AND|OR|NOT,src=ZeroTrustAccessBooleanExpression.java:28-29"`
	Constraints    []any  `json:"constraints" ak:"required,minitems=1,maxitems=100,src=ZeroTrustAccessBooleanExpression.java:31-33"`
}

// ztaProfileDescriptor: tenant-level /zero-trust-access-profiles on
// user-manager. A profile is not staged: create and update save a new
// version and deploy it at once (ZeroTrustAccessProfileController.java:52-61,
// :96-106). A GET of a missing or deleted id answers 400 constraint.notexist
// (ZeroTrustAccessProfileServiceImpl.java:198-205), a PUT 404 AK000003
// (:280-286). A delete soft-deletes the row (docState DELETED) and is
// refused while a network entity references the profile (400 AK000002,
// :327-331), a user group uses it (400 constraint.invalid, :566-574) or
// another profile's matchCriteria names it (409 AK000001, :576-582). A
// duplicate name is refused with 400 constraint.exists (:533-537).
var ztaProfileDescriptor = Descriptor{
	Collection:     "zero-trust-access-profiles",
	TenantLevel:    true,
	FamilyType:     FamilyCheck{Field: "matchCriteria"},
	NotFound:       append([]Signature{{Status: 404, Code: "AK000003"}}, ztaProfileNotFound...),
	DeleteNotFound: ztaProfileNotFound,
	InUse: []Signature{
		{Status: 400, Code: "AK000002", Message: "is referenced by"},
		{Status: 400, FieldCode: "constraint.invalid"},
		{Status: 409, Code: "AK000001", Message: "is in use by"},
	},
	Duplicate:  []Signature{{Status: 400, FieldCode: "constraint.exists"}},
	DocState:   DocStateMissingIsAdded,
	Uniqueness: Uniqueness{Key: "name", Scope: ScopeCollection},
	StateGuard: StateGuardNone,
	Service:    ServiceUserManager,
	Paging:     PagingTotalHits,
	Flags: []FlagRule{
		{Flag: "ZTNA-PHASE-1", Effect: FlagTypeAvailable, UISource: "src/layout/menuItems.js:464"},
	},
}

// ZtaProfileDescriptor returns the zero trust access profile write descriptor.
func ZtaProfileDescriptor() Descriptor { return ztaProfileDescriptor.clone() }

// NewZtaProfileCore returns the write core for zero trust access profiles.
func NewZtaProfileCore(ac *AlkiraClient) (*Core[ZtaProfileConfig], error) {
	return NewCore[ZtaProfileConfig](ac, ztaProfileDescriptor)
}

// CreateZtaProfile creates and deploys a zero trust access profile.
func (ac *AlkiraClient) CreateZtaProfile(ctx context.Context, p *ZtaProfileConfig) (*ZtaProfileConfig, *WriteResult, error) {
	c, err := NewZtaProfileCore(ac)
	if err != nil {
		return nil, nil, err
	}
	return c.Create(ctx, p, WriteOptions{})
}

// GetZtaProfileConfig reads one zero trust access profile in its write model and its raw body.
func (ac *AlkiraClient) GetZtaProfileConfig(ctx context.Context, id string) (*ZtaProfileConfig, []byte, error) {
	c, err := NewZtaProfileCore(ac)
	if err != nil {
		return nil, nil, err
	}
	return c.Get(ctx, id)
}

// UpdateZtaProfile applies a merge patch to a zero trust access profile; the
// backend saves a new version and deploys it.
func (ac *AlkiraClient) UpdateZtaProfile(ctx context.Context, id string, patch json.RawMessage) (*ZtaProfileConfig, *WriteResult, error) {
	c, err := NewZtaProfileCore(ac)
	if err != nil {
		return nil, nil, err
	}
	return c.Update(ctx, id, patch, ListEdits{})
}

// DeleteZtaProfile deletes a zero trust access profile.
func (ac *AlkiraClient) DeleteZtaProfile(ctx context.Context, id string) (*WriteResult, error) {
	c, err := NewZtaProfileCore(ac)
	if err != nil {
		return nil, err
	}
	return c.Delete(ctx, id)
}
