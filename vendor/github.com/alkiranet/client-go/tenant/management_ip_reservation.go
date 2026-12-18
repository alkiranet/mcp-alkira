// Copyright (C) 2026 Alkira Inc. All Rights Reserved.

package tenant

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// IPReservationConfig is the write model of an IP reservation (TPS
// model/IPReservation.java), with a UUID id. TPS forwards every call to
// resource-manager, which reserves the block from IPAM in the create
// request itself (RM IPReservationServiceImpl.java:297-360). An update
// changes only name and segment; RM ignores every other field
// (RM IPReservationServiceImpl.java:162-184), so they are immutable here.
type IPReservationConfig struct {
	ID   string `json:"id,omitempty" ak:"readonly"`
	Name string `json:"name" ak:"required,maxlen=256,charset=name,trimmed,src=IPReservation.java:27-31"`
	// Type PUBLIC is refused through this path (TPS IPReservationServiceImpl.java:61-63; RM :717-721).
	Type string `json:"type" ak:"required,immutable,enum=OVERLAY,src=IPReservation.java:42-43|:95-101"`
	// PrefixType PUBLIC is refused on create and update (IPReservation.java:105-114).
	PrefixType string `json:"prefixType" ak:"required,immutable,enum=SEGMENT|APIPA|AZURE_APIPA,src=IPReservation.java:49-50|:105-114"`
	// Prefix is a /30 or /32; without it RM picks a free block of PrefixLen.
	Prefix            *string `json:"prefix,omitempty" ak:"immutable"`
	PrefixLen         *int64  `json:"prefixLen,omitempty" ak:"immutable,range=30..30|32..32,src=RM IPReservationServiceImpl.java:738-742"`
	FirstIpAssignedTo *string `json:"firstIpAssignedTo,omitempty" ak:"immutable,enum=CUSTOMER|CXP,src=IPReservation.java:116-119"`
	NodeID            *string `json:"nodeId,omitempty" ak:"immutable"`
	CXP               string  `json:"cxp" ak:"required,immutable,src=RM IPReservation.java:91-92"`
	ScaleGroupID      string  `json:"scaleGroupId" ak:"required,immutable,src=RM IPReservation.java:97-98"`
	Segment           string  `json:"segment" ak:"required,maxlen=256,charset=name,trimmed,src=IPReservation.java:84-88"`

	TenantID        *int64 `json:"tenantId,omitempty" ak:"readonly"`
	TenantNetworkID *int64 `json:"tenantNetworkId,omitempty" ak:"readonly"`
	SegmentID       *int64 `json:"segmentId,omitempty" ak:"readonly"`
	CustomerEndIP   string `json:"customerEndIp,omitempty" ak:"readonly"`
	CxpEndIP        string `json:"cxpEndIp,omitempty" ak:"readonly"`
	CreatedBy       string `json:"createdBy,omitempty" ak:"readonly"`
	UpdatedBy       string `json:"updatedBy,omitempty" ak:"readonly"`
	ReferenceCount  *int64 `json:"referenceCount,omitempty" ak:"readonly"`
	Limit           *int64 `json:"limit,omitempty" ak:"readonly"`
	State           string `json:"state,omitempty" ak:"readonly"`
	DocState        string `json:"docState,omitempty" ak:"readonly"`
}

// ipReservationCheck holds RM's prefix rules: a prefix or a prefixLen, and
// a /30 names the end the first address goes to and the node
// (RM IPReservationServiceImpl.java:654-660, :730-745).
func ipReservationCheck(body map[string]any) error {
	prefix, _ := body["prefix"].(string)
	plen := fmt.Sprint(body["prefixLen"])
	if prefix == "" && body["prefixLen"] == nil {
		return fmt.Errorf("prefix or prefixLen is required")
	}
	if prefix != "" && !strings.HasSuffix(prefix, "/30") && !strings.HasSuffix(prefix, "/32") {
		return fmt.Errorf("prefix must be a /30 or a /32")
	}
	if strings.HasSuffix(prefix, "/30") || prefix == "" && plen == "30" {
		for _, k := range []string{"firstIpAssignedTo", "nodeId"} {
			if s, _ := body[k].(string); s == "" {
				return fmt.Errorf("%s is required for a /30", k)
			}
		}
	}
	return nil
}

var ipReservationNotFound = []Signature{
	{Status: 404, Code: "AK000003"},
	{Status: 404, Message: "IPReservation with id"},
}

// ipReservationDescriptor: GET /ip-reservations is always the whole list in
// one Paginated body with the total in hits (TPS RMIPReservationServiceImpl.java:55-95),
// so the paged read ends after one page. Not-found and in-use answers are
// resource-manager bodies passed through without an ErrorDetails code (RM
// CustomExceptionHandler.java:45-54), so their text identifies them; a
// duplicate name (400 "... name already exists") stays unclassified. TPS
// answers 500 to a DELETE that succeeded, since it logs the null body of the
// delete (IPReservationController.java:98-104), so the confirming read
// settles the outcome. A reservation in use by a tunnel is marked for deletion and
// removed at the next provision (RM IPReservationServiceImpl.java:202-227,
// :472-501); others are removed at once. RM refuses a create while
// ADVANCED-IPSEC-CONNECTOR is off (:747-752), and the portal shows the page
// only with it.
var ipReservationDescriptor = Descriptor{
	Collection: "ip-reservations",
	FamilyType: FamilyCheck{Field: "prefixType"},
	DocState:   DocStateMissingIsAdded,
	Uniqueness: Uniqueness{Key: "name", Scope: ScopeCollection},
	Service:    ServiceTPS,
	NotFound:   ipReservationNotFound,

	DeleteNotFound: ipReservationNotFound,
	InUse:          []Signature{{Status: 403, Message: "is in use and cannot be deleted"}},
	CrossCheck:     ipReservationCheck,
	Flags: []FlagRule{
		{Flag: "ADVANCED-IPSEC-CONNECTOR", Effect: FlagTypeAvailable, UISource: "src/layout/menuItems.js:500-507"},
	},
}

// IPReservationDescriptor returns the IP reservation write descriptor.
func IPReservationDescriptor() Descriptor { return ipReservationDescriptor.clone() }

// CreateIPReservation creates an IP reservation.
func (ac *AlkiraClient) CreateIPReservation(ctx context.Context, obj *IPReservationConfig) (*IPReservationConfig, *WriteResult, error) {
	return mgmtCreate(ctx, ac, ipReservationDescriptor, obj)
}

// GetIPReservation reads one IP reservation and its raw body.
func (ac *AlkiraClient) GetIPReservation(ctx context.Context, id string) (*IPReservationConfig, []byte, error) {
	return mgmtGet[IPReservationConfig](ctx, ac, ipReservationDescriptor, id)
}

// UpdateIPReservation applies a merge patch to an IP reservation.
func (ac *AlkiraClient) UpdateIPReservation(ctx context.Context, id string, patch json.RawMessage) (*IPReservationConfig, *WriteResult, error) {
	return mgmtUpdate[IPReservationConfig](ctx, ac, ipReservationDescriptor, id, patch)
}

// DeleteIPReservation deletes an IP reservation.
func (ac *AlkiraClient) DeleteIPReservation(ctx context.Context, id string) (*WriteResult, error) {
	return mgmtDelete[IPReservationConfig](ctx, ac, ipReservationDescriptor, id)
}

// ListIPReservationPaged reads every IP reservation through paged reads.
func (ac *AlkiraClient) ListIPReservationPaged(ctx context.Context) ([]IPReservationConfig, error) {
	return mgmtList[IPReservationConfig](ctx, ac, ipReservationDescriptor)
}
