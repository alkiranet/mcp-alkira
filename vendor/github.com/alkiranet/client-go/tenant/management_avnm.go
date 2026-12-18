// Copyright (C) 2026 Alkira Inc. All Rights Reserved.

package tenant

import (
	"context"
	"encoding/json"
)

// AzureVnmConfig is the write model of an Azure Virtual Network Manager
// (TPS model/AzureVirtualNetworkManager.java). A create, update or delete
// calls the orchestrator at once, which creates, changes or deletes the
// manager in the customer's Azure subscription
// (AzureVirtualNetworkManagerServiceImpl.java:296-303, :318-325, :336-367);
// nothing waits for a network provision. avnmState follows the Azure
// operation: REQUESTED, PENDING, ACTIVE, FAILED, DELETING, DELETED.
type AzureVnmConfig struct {
	ID          json.Number `json:"id,omitempty" ak:"readonly"`
	Name        string      `json:"name" ak:"required,immutable,maxlen=256,charset=slug,src=AzureVirtualNetworkManager.java:43-47"`
	Description *string     `json:"description,omitempty" ak:"maxlen=512,charset=name,src=AzureVirtualNetworkManager.java:49-52"`
	CXP         string      `json:"cxp" ak:"required,immutable,maxlen=128,trimmed,src=AzureVirtualNetworkManager.java:54-57"`
	Region      string      `json:"region" ak:"required,immutable,maxlen=128,src=AzureVirtualNetworkManager.java:59-63"`
	// SubscriptionID and subscriptionsInScope take lowercase UUIDs only.
	SubscriptionID string `json:"subscriptionId" ak:"required,immutable,src=AzureVirtualNetworkManager.java:69-71"`
	ResourceGroup  string `json:"resourceGroup" ak:"required,immutable,maxlen=256,src=AzureVirtualNetworkManager.java:73-77"`
	// CredentialID references an Azure credential (type AZUREVNET). TPS
	// checks a new value on update but keeps the stored one
	// (AzureVirtualNetworkManagerServiceImpl.java:312-331), so it cannot change.
	CredentialID         string   `json:"credentialId" ak:"required,immutable"`
	SubscriptionsInScope []string `json:"subscriptionsInScope" ak:"required,minitems=1,maxitems=50,src=AzureVirtualNetworkManager.java:92-98|AddAvnm/index.js:324-332"`

	AvnmState           string `json:"avnmState,omitempty" ak:"readonly"`
	FailureReason       string `json:"failureReason,omitempty" ak:"readonly"`
	AvnmID              string `json:"avnmId,omitempty" ak:"readonly"`
	LastConfigUpdatedAt *int64 `json:"lastConfigUpdatedAt,omitempty" ak:"readonly"`
}

// azureVnmDescriptor: a missing id answers 404 AK000003 on GET and DELETE
// (AbstractNetworkCRUDService.java:162-164, :291); a PUT of one fails on a
// null dereference, so the pre-GET answers not found first. A taken name
// answers 400 with field code constraint.invalid (AzureVirtualNetworkManagerServiceImpl.java:501-504),
// the code of other field errors too, so only the create guard classifies
// it. A manager that a
// direct inter-connector communication group names refuses the delete with
// 403 AK000001 (:339-359). The manager has no docState; a delete moves it
// to DELETING and the row goes when Azure reports it deleted (:205-221).
var azureVnmDescriptor = Descriptor{
	Collection: "azure-virtual-network-managers",
	FamilyType: FamilyCheck{Field: "subscriptionsInScope"},
	InUse:      []Signature{{Status: 403, Code: "AK000001", Message: "being referred"}},
	DocState:   DocStateMissingIsAdded,
	Uniqueness: Uniqueness{Key: "name", Scope: ScopeCollection},
	Service:    ServiceTPS,
}

// AzureVnmDescriptor returns the Azure virtual network manager write descriptor.
func AzureVnmDescriptor() Descriptor { return azureVnmDescriptor.clone() }

// CreateAzureVnm creates an Azure virtual network manager.
func (ac *AlkiraClient) CreateAzureVnm(ctx context.Context, obj *AzureVnmConfig) (*AzureVnmConfig, *WriteResult, error) {
	return mgmtCreate(ctx, ac, azureVnmDescriptor, obj)
}

// GetAzureVnm reads one Azure virtual network manager and its raw body.
func (ac *AlkiraClient) GetAzureVnm(ctx context.Context, id string) (*AzureVnmConfig, []byte, error) {
	return mgmtGet[AzureVnmConfig](ctx, ac, azureVnmDescriptor, id)
}

// UpdateAzureVnm applies a merge patch to an Azure virtual network manager.
func (ac *AlkiraClient) UpdateAzureVnm(ctx context.Context, id string, patch json.RawMessage) (*AzureVnmConfig, *WriteResult, error) {
	return mgmtUpdate[AzureVnmConfig](ctx, ac, azureVnmDescriptor, id, patch)
}

// DeleteAzureVnm deletes an Azure virtual network manager.
func (ac *AlkiraClient) DeleteAzureVnm(ctx context.Context, id string) (*WriteResult, error) {
	return mgmtDelete[AzureVnmConfig](ctx, ac, azureVnmDescriptor, id)
}

// ListAzureVnmPaged reads every Azure virtual network manager through paged reads.
func (ac *AlkiraClient) ListAzureVnmPaged(ctx context.Context) ([]AzureVnmConfig, error) {
	return mgmtList[AzureVnmConfig](ctx, ac, azureVnmDescriptor)
}
