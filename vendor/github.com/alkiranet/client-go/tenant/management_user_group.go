// Copyright (C) 2026 Alkira Inc. All Rights Reserved.

package tenant

import (
	"context"
	"encoding/json"
	"fmt"
)

// UserGroupConfig is the write model of a user group (user-manager
// models/UserGroup.java), a tenant-level object at /user-groups with a UUID
// id. Members are not part of the body: they change only through
// /user-groups/{id}/users (UserGroupController.java:133-196).
type UserGroupConfig struct {
	ID          string  `json:"id,omitempty" ak:"readonly"`
	Name        string  `json:"name" ak:"required,maxlen=256,charset=name,trimmed,src=UserGroup.java:27-32"`
	Description *string `json:"description,omitempty" ak:"maxlen=512,charset=name,trimmed,src=UserGroup.java:34-38"`
	// Type is kept only while RELEASE-ZTNA-ALWAYS-ON is on; user-manager
	// sets it to null otherwise and refuses a change of a stored type
	// (UserGroupServiceImpl.java:132-134, :189-194).
	Type *string `json:"type,omitempty" ak:"immutable,enum=REGULAR|DEVICE,flag=RELEASE-ZTNA-ALWAYS-ON,src=UserGroup.java:40|:55-58"`

	TenantID                  *int64   `json:"tenantId,omitempty" ak:"readonly"`
	RefCount                  *int64   `json:"refCount,omitempty" ak:"readonly"`
	UserCount                 *int64   `json:"userCount,omitempty" ak:"readonly"`
	ZeroTrustAccessProfileIDs []string `json:"zeroTrustAccessProfileIds,omitempty" ak:"readonly"`
}

// userGroupDescriptor: user-manager answers a missing id on GET, PUT and
// DELETE with 400 and field code constraint.notexist
// (UserGroupServiceImpl.java:164-166, :179-181, :221-223). A name taken by
// any TPS group of the tenant answers 400 constraint.notunique (:128-131,
// :183-187); one taken only by another user group fails the unique index
// with 409 AK000002 (DataIntegrityViolationExceptionParser.java:20, :99).
// A group a remote access template references refuses the delete from a
// JPA @PreRemove with 500 AK000001 "is still referred externally"
// (ExternalReferenceVerificationListener.java:42-56). GET /user-groups is
// a plain, unpaged array; the duplicate guard reads it whole, and the
// backend refuses a name another kind of group holds. Writes apply at once:
// user-manager provisions nothing.
var userGroupDescriptor = Descriptor{
	Collection:     "user-groups",
	TenantLevel:    true,
	NotFound:       []Signature{{Status: 400, FieldCode: "constraint.notexist"}},
	DeleteNotFound: []Signature{{Status: 400, FieldCode: "constraint.notexist"}},
	InUse:          []Signature{{Status: 500, Code: "AK000001", Message: "is still referred externally"}},
	Duplicate: []Signature{
		{Status: 400, FieldCode: "constraint.notunique"},
		{Status: 409, Code: "AK000002", Message: "already exists"},
	},
	DocState:   DocStateMissingIsAdded,
	Uniqueness: Uniqueness{Key: "name", Scope: ScopeCollection},
	Paging:     PagingUnpaged,
	Service:    ServiceUserManager,
	Flags: []FlagRule{
		{Flag: "RELEASE-ZTNA-ALWAYS-ON", Effect: FlagIncludeField, Field: "type", UISource: "src/views/groups/createUserGroups/index.js:206"},
	},
}

// UserGroupDescriptor returns the user group write descriptor.
func UserGroupDescriptor() Descriptor { return userGroupDescriptor.clone() }

// CreateUserGroup creates a user group.
func (ac *AlkiraClient) CreateUserGroup(ctx context.Context, g *UserGroupConfig) (*UserGroupConfig, *WriteResult, error) {
	core, err := NewCore[UserGroupConfig](ac, userGroupDescriptor)
	if err != nil {
		return nil, nil, err
	}
	return core.Create(ctx, g, WriteOptions{})
}

// GetUserGroup reads one user group and its raw body.
func (ac *AlkiraClient) GetUserGroup(ctx context.Context, id string) (*UserGroupConfig, []byte, error) {
	core, err := NewCore[UserGroupConfig](ac, userGroupDescriptor)
	if err != nil {
		return nil, nil, err
	}
	return core.Get(ctx, id)
}

// UpdateUserGroup applies a merge patch to a user group.
func (ac *AlkiraClient) UpdateUserGroup(ctx context.Context, id string, patch json.RawMessage) (*UserGroupConfig, *WriteResult, error) {
	core, err := NewCore[UserGroupConfig](ac, userGroupDescriptor)
	if err != nil {
		return nil, nil, err
	}
	return core.Update(ctx, id, patch, ListEdits{})
}

// DeleteUserGroup deletes a user group with its memberships and zero trust
// access profile associations.
func (ac *AlkiraClient) DeleteUserGroup(ctx context.Context, id string) (*WriteResult, error) {
	core, err := NewCore[UserGroupConfig](ac, userGroupDescriptor)
	if err != nil {
		return nil, err
	}
	return core.Delete(ctx, id)
}

// ListUserGroups reads every user group; the collection is not paged
// (UserGroupController.java:123).
func (ac *AlkiraClient) ListUserGroups(ctx context.Context) ([]UserGroupConfig, error) {
	ctx, cancel := withWriteDeadline(ctx)
	defer cancel()
	raw, err := ac.doGet(ctx, ac.URI+"/user-groups")
	if err != nil {
		return nil, err
	}
	var out []UserGroupConfig
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("user groups: %w", err)
	}
	return out, nil
}
