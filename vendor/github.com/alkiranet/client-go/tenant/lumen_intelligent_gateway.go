// Copyright (C) 2026 Alkira Inc. All Rights Reserved.

package tenant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// LumenIntelligentGatewayFlag gates the Lumen Intelligent Gateway and its
// connector in the portal (karrawa _core/constants/featureFlags.js:75-76)
// and in web-apigw (rbac.yaml, every lumen-intelligent-gateway* path).
const LumenIntelligentGatewayFlag = "RELEASE-CONNECTOR-LUMEN-INTELLIGENT-GATEWAY-IN-AWS-CXPS"

// LumenIntelligentGatewaySummary is a row of GET /lumen-intelligent-gateways.
type LumenIntelligentGatewaySummary struct {
	Id                   json.Number `json:"id"`
	NativeId             string      `json:"nativeId,omitempty"`
	Name                 string      `json:"name"`
	Tier                 string      `json:"tier"`
	Description          string      `json:"description,omitempty"`
	State                string      `json:"state,omitempty"`
	External             bool        `json:"external,omitempty"`
	BillingAccountNumber string      `json:"billingAccountNumber,omitempty"`
	ConnectorIds         []int64     `json:"connectorIds,omitempty"`
}

// NewLumenIntelligentGateway returns the read API of Lumen Intelligent
// Gateways. The collection is always paged and has no name filter; GetByName
// is LumenIntelligentGatewayByName.
func NewLumenIntelligentGateway(ac *AlkiraClient) *AlkiraApi[LumenIntelligentGatewaySummary] {
	uri := fmt.Sprintf("%s/tenantnetworks/%s/lumen-intelligent-gateways", ac.URI, ac.TenantNetworkId)
	return &AlkiraApi[LumenIntelligentGatewaySummary]{ac, uri, PaginationOn}
}

// LumenIntelligentGatewayByName returns the gateway named name as a JSON
// array of zero or one element. The backend takes no name filter, so the
// collection is searched by name (a substring of name or description,
// LumenIntelligentGatewayServiceImpl.applySearch) and matched exactly here.
func (ac *AlkiraClient) LumenIntelligentGatewayByName(name string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("GetByName: Invalid resource name")
	}
	base := fmt.Sprintf("%s/tenantnetworks/%s/lumen-intelligent-gateways", ac.URI, ac.TenantNetworkId)
	matches := []json.RawMessage{}
	for offset := 0; ; {
		q := url.Values{"search": {name}, "offset": {fmt.Sprint(offset)}, "limit": {"100"}}
		data, err := ac.Get(base + "?" + q.Encode())
		if err != nil {
			return "", err
		}
		var page DataWithPagination[json.RawMessage]
		if err := json.Unmarshal(data, &page); err != nil {
			return "", fmt.Errorf("GetByName: failed to unmarshal: %v", err)
		}
		for _, row := range page.Data {
			var r struct {
				Name string `json:"name"`
			}
			if json.Unmarshal(row, &r) == nil && r.Name == name {
				matches = append(matches, row)
			}
		}
		offset += len(page.Data)
		if len(page.Data) == 0 || offset >= page.Pagination.Hits {
			break
		}
	}
	out, err := json.Marshal(matches)
	return string(out), err
}

// LumenIntelligentGatewayConnectorSummary is a row of GET
// /lumen-intelligent-gateway-connectors.
type LumenIntelligentGatewayConnectorSummary struct {
	Id                        json.Number `json:"id"`
	Name                      string      `json:"name"`
	Cxp                       string      `json:"cxp"`
	Group                     string      `json:"group,omitempty"`
	Size                      string      `json:"size"`
	LumenIntelligentGatewayId int64       `json:"lumenIntelligentGatewayId"`
	LoopbackPrefix            string      `json:"loopbackPrefix"`
}

// NewLumenIntelligentGatewayConnector returns the read API of Lumen
// Intelligent Gateway connectors.
func NewLumenIntelligentGatewayConnector(ac *AlkiraClient) *AlkiraApi[LumenIntelligentGatewayConnectorSummary] {
	uri := fmt.Sprintf("%s/tenantnetworks/%s/lumen-intelligent-gateway-connectors", ac.URI, ac.TenantNetworkId)
	return &AlkiraApi[LumenIntelligentGatewayConnectorSummary]{ac, uri, PaginationOn}
}

// LumenOnRampRegions lists the Lumen on-ramp regions of an AWS CXP (TPS
// LumenIntelligentGatewayOnRampRegionController). The backend reads them from
// Lumen on each call and answers 424 when Lumen fails or does not answer.
func (ac *AlkiraClient) LumenOnRampRegions(cxp, offset, limit string) (string, error) {
	if cxp == "" {
		return "", fmt.Errorf("LumenOnRampRegions: cxp is required")
	}
	q := url.Values{"cxp": {cxp}}
	if offset != "" {
		q.Set("offset", offset)
	}
	if limit != "" {
		q.Set("limit", limit)
	}
	data, err := ac.Get(fmt.Sprintf("%s/tenantnetworks/%s/lumen-intelligent-gateway-on-ramp-regions?%s", ac.URI, ac.TenantNetworkId, q.Encode()))
	return string(data), err
}

// LumenLoopbackSubnets lists the /26 loopback subnets a new Lumen
// Intelligent Gateway connector can take as loopbackPrefix (ipam
// GlobalIPBlockController GET /loopbacksubnets), as the portal reads them
// (karrawa _api/multiCloudGateway.js getAvailableLoopbackSubnets).
func (ac *AlkiraClient) LumenLoopbackSubnets() (string, error) {
	data, err := ac.Get(ac.URI + "/loopbacksubnets?type=LUMEN_INTELLIGENT_GATEWAY_LOOPBACK")
	return string(data), err
}

// LumenDefaultBillingAccount returns the tenant's default Lumen billing
// account number, "" when none is set: the account a gateway create without
// billingAccountNumber bills to (LumenIntelligentGatewayServiceImpl.java:272-280).
// It reads the tenant id from GET /tenantnetworks/{id} and the preference
// from GET /tenants/{tenantId}/preferences, as the portal gateway form does
// (karrawa views/multiCloudGateways/AddMultiCloudGateway.js:45-63).
func (ac *AlkiraClient) LumenDefaultBillingAccount(ctx context.Context) (string, error) {
	raw, err := ac.doGet(ctx, ac.URI+"/tenantnetworks/"+pathSegment(ac.TenantNetworkId))
	if err != nil {
		return "", err
	}
	var tn struct {
		TenantID json.Number `json:"tenantId"`
	}
	if err := json.Unmarshal(raw, &tn); err != nil || tn.TenantID == "" {
		return "", fmt.Errorf("tenant network %s: no tenantId in the response", ac.TenantNetworkId)
	}
	raw, err = ac.doGet(ctx, ac.URI+"/tenants/"+pathSegment(tn.TenantID.String())+"/preferences")
	if err != nil {
		return "", err
	}
	var pref struct {
		BAN *string `json:"lumenDefaultBillingAccountNumber"`
	}
	if err := json.Unmarshal(raw, &pref); err != nil {
		return "", fmt.Errorf("tenant preferences: %w", err)
	}
	if pref.BAN == nil {
		return "", nil
	}
	return strings.TrimSpace(*pref.BAN), nil
}

// LumenIntelligentGatewayConfig is the write model of a Lumen Intelligent
// Gateway (TPS model/lumenintelligentgateway/LumenIntelligentGateway.java).
// A create orders the gateway from Lumen at once under the billing account
// (LumenIntelligentGatewayServiceImpl.java:267-336); an update and a delete
// call Lumen at once too (:400-402, :580-581). Nothing is staged for provisioning.
// The portal sends name, tier, description and, on create only,
// billingAccountNumber (karrawa views/multiCloudGateways/AddMultiCloudGateway.js:122-129).
type LumenIntelligentGatewayConfig struct {
	ID json.Number `json:"id,omitempty" ak:"readonly"`
	// Name cannot change after create (LumenIntelligentGatewayServiceImpl.java:342-344).
	Name string `json:"name" ak:"required,immutable,maxlen=32,trimmed,src=LumenIntelligentGateway.java:50-54"`
	// Tier bounds the bandwidth of the gateway's connectors; a lower tier is
	// refused while they use more (LumenIntelligentGatewayServiceImpl.java:382-393).
	Tier        string  `json:"tier" ak:"required,enum=10GBPS|50GBPS|UNLIMITED,src=LumenIntelligentGateway.java:57-61"`
	Description *string `json:"description,omitempty" ak:"maxlen=500,src=LumenIntelligentGateway.java:63-64"`
	// BillingAccountNumber is the Lumen billing account the gateway bills
	// to. Left out, the tenant's default Lumen billing account applies; the
	// backend refuses an account that is not the tenant's, and any change
	// after create (LumenIntelligentGatewayServiceImpl.java:272-282, :346-352).
	BillingAccountNumber *string `json:"billingAccountNumber,omitempty" ak:"immutable"`

	NativeID     string  `json:"nativeId,omitempty" ak:"readonly"`
	State        string  `json:"state,omitempty" ak:"readonly"`
	External     *bool   `json:"external,omitempty" ak:"readonly"`
	ConnectorIDs []int64 `json:"connectorIds,omitempty" ak:"readonly"`
}

var lumenGatewayName = regexp.MustCompile(`^[A-Za-z0-9_' -]{1,32}$`)

// checkLumenIntelligentGateway mirrors the name pattern of
// LumenIntelligentGateway.java:50-54, which no charset= covers.
func checkLumenIntelligentGateway(m map[string]any) error {
	if name, _ := m["name"].(string); !lumenGatewayName.MatchString(name) {
		return errors.New("name must be 1 to 32 of the characters A-Z a-z 0-9 _ ' - and space")
	}
	return nil
}

// lumenIntelligentGatewayDescriptor: GET, PUT and DELETE answer a missing id
// with 404 (LumenIntelligentGatewayServiceImpl.java:259-264); tier
// identifies the family. The gateway is not provisioned: its writes call
// Lumen at once and the delete leaves the row in state DELETING until
// Lumen finishes (LumenIntelligentGatewayTranslator.toModel). Names are
// unique in Lumen (NAME_IN_USE, :314-317), so the create guard reads the
// collection. The create places a billable order and is sent once
// (CreateOnce): on a Lumen timeout TPS keeps the row PENDING and polls Lumen
// (:302-309), so a row found after a lost response does not prove the order.
// A delete is refused while a connector or a Lumen interface uses the
// gateway (:480-486, :550-553) and for a gateway created in Lumen Connect
// (:475-478).
var lumenIntelligentGatewayDescriptor = Descriptor{
	Collection: "lumen-intelligent-gateways",
	FamilyType: FamilyCheck{Field: "tier"},
	InUse: []Signature{
		{Status: 400, Code: "AK000002", Message: "is still in use"},
	},
	Duplicate: []Signature{
		{Status: 400, Code: "AK000002", Message: "already exists"},
	},
	DocState:   DocStatePlainGet,
	Uniqueness: Uniqueness{Key: "name", Scope: ScopeCollection},
	Service:    ServiceTPS,
	CreateOnce: true,
	CrossCheck: checkLumenIntelligentGateway,
	Flags: []FlagRule{
		{Flag: LumenIntelligentGatewayFlag, Effect: FlagTypeAvailable, UISource: "src/_core/constants/featureFlags.js:75-76"},
	},
}

// LumenIntelligentGatewayDescriptor returns the Lumen Intelligent Gateway write descriptor.
func LumenIntelligentGatewayDescriptor() Descriptor { return lumenIntelligentGatewayDescriptor.clone() }

// CreateLumenIntelligentGateway orders a Lumen Intelligent Gateway. The POST
// is sent at most once; a lost response returns an *OutcomeError with
// OutcomeUnknown.
func (ac *AlkiraClient) CreateLumenIntelligentGateway(ctx context.Context, g *LumenIntelligentGatewayConfig) (*LumenIntelligentGatewayConfig, *WriteResult, error) {
	core, err := NewCore[LumenIntelligentGatewayConfig](ac, lumenIntelligentGatewayDescriptor)
	if err != nil {
		return nil, nil, err
	}
	return core.Create(ctx, g, WriteOptions{})
}

// GetLumenIntelligentGateway reads one Lumen Intelligent Gateway and its raw body.
func (ac *AlkiraClient) GetLumenIntelligentGateway(ctx context.Context, id string) (*LumenIntelligentGatewayConfig, []byte, error) {
	core, err := NewCore[LumenIntelligentGatewayConfig](ac, lumenIntelligentGatewayDescriptor)
	if err != nil {
		return nil, nil, err
	}
	return core.Get(ctx, id)
}

// UpdateLumenIntelligentGateway applies a merge patch to a Lumen Intelligent
// Gateway; the backend sends a tier or description change to Lumen at once.
func (ac *AlkiraClient) UpdateLumenIntelligentGateway(ctx context.Context, id string, patch json.RawMessage) (*LumenIntelligentGatewayConfig, *WriteResult, error) {
	core, err := NewCore[LumenIntelligentGatewayConfig](ac, lumenIntelligentGatewayDescriptor)
	if err != nil {
		return nil, nil, err
	}
	return core.Update(ctx, id, patch, ListEdits{})
}

// DeleteLumenIntelligentGateway asks Lumen to delete a Lumen Intelligent Gateway.
func (ac *AlkiraClient) DeleteLumenIntelligentGateway(ctx context.Context, id string) (*WriteResult, error) {
	core, err := NewCore[LumenIntelligentGatewayConfig](ac, lumenIntelligentGatewayDescriptor)
	if err != nil {
		return nil, err
	}
	return core.Delete(ctx, id)
}

// ListLumenIntelligentGatewayPaged reads every Lumen Intelligent Gateway through paged reads.
func (ac *AlkiraClient) ListLumenIntelligentGatewayPaged(ctx context.Context) ([]LumenIntelligentGatewayConfig, error) {
	core, err := NewCore[LumenIntelligentGatewayConfig](ac, lumenIntelligentGatewayDescriptor)
	if err != nil {
		return nil, err
	}
	return core.ListPaged(ctx)
}

// ConnectorLumenIntelligentGatewayConfig is the write model of a Lumen
// Intelligent Gateway connector (TPS
// model/lumenintelligentgateway/LumenIntelligentGatewayConnector.java; GET
// /connectors reports its type as LUMEN_INTELLIGENT_GATEWAY). It is an
// ordinary staged connector: saved as pending and provisioned from the
// portal. The fields follow the portal body (karrawa
// multiCloudGatewayConfig/utils.js:102-135). The model holds no secret.
type ConnectorLumenIntelligentGatewayConfig struct {
	ID          json.Number `json:"id,omitempty" ak:"readonly"`
	Name        string      `json:"name" ak:"required,trimmed,src=utils.js:105"`
	Description *string     `json:"description,omitempty"`
	// CXP must be an AWS CXP and cannot change (LumenIntelligentGatewayConnectorServiceImpl.java:197-200, :221).
	CXP   string  `json:"cxp" ak:"required,immutable,trimmed,src=LumenIntelligentGatewayConnector.java:60-61"`
	Group *string `json:"group,omitempty"`
	// Size is the bandwidth of each instance; the sum over the gateway's
	// connectors must fit its tier (LumenIntelligentGatewayConnectorServiceImpl.java:334-345).
	Size        string  `json:"size" ak:"required,enum=SMALL|MEDIUM|LARGE|2LARGE|5LARGE|10LARGE,src=LumenIntelligentGatewayConnector.java:73-74|LumenIntelligentGatewayServiceImpl.java:69-75"`
	BillingTags []int64 `json:"billingTags,omitempty" ak:"maxitems=5,flag=BILLING-TAGS,src=LumenIntelligentGatewayConnector.java:76-79"`
	Enabled     *bool   `json:"enabled,omitempty" ak:"default=true,src=utils.js:110"`
	// LumenIntelligentGatewayID names a PROVISIONED gateway; it cannot change
	// (LumenIntelligentGatewayConnectorServiceImpl.java:222, :350-355).
	LumenIntelligentGatewayID *int64 `json:"lumenIntelligentGatewayId" ak:"required,immutable,src=LumenIntelligentGatewayConnector.java:87-88"`
	// LoopbackPrefix is a free /26 of the lumen_intelligent_gateway_loopback
	// pool, reserved at save; it cannot change (LumenIntelligentGatewayConnectorValidator.java:62-98,
	// LumenIntelligentGatewayConnectorServiceImpl.java:223, :296-310).
	LoopbackPrefix string  `json:"loopbackPrefix" ak:"required,immutable,trimmed,src=LumenIntelligentGatewayConnector.java:90-91"`
	ScaleGroupID   *string `json:"scaleGroupId,omitempty" ak:"flag=SCALE-GROUPS-FOR-USER-AND-SITES"`
	// SegmentOptions holds exactly one segment, which cannot change
	// (LumenIntelligentGatewayConnectorValidator.java:30-33, LumenIntelligentGatewayConnectorServiceImpl.java:224-225).
	SegmentOptions []ConnectorLumenSegmentOption `json:"segmentOptions" ak:"required,minitems=1,maxitems=1,src=LumenIntelligentGatewayConnector.java:95-97"`
	Instances      []ConnectorLumenInstance      `json:"instances" ak:"required,minitems=1,distinct=name|onRampRegion,src=LumenIntelligentGatewayConnector.java:99-102|LumenIntelligentGatewayConnectorValidator.java:35-53"`

	GroupID         *int64          `json:"groupId,omitempty" ak:"readonly"`
	ImplicitGroupID *int64          `json:"implicitGroupId,omitempty" ak:"readonly"`
	LastEnabled     *int64          `json:"lastEnabled,omitempty" ak:"readonly"`
	ConfigStatus    json.RawMessage `json:"configStatus,omitempty" ak:"readonly"`
	// State and PreviousState come from the GET /connectors row.
	State         string `json:"state,omitempty" ak:"readonly"`
	PreviousState string `json:"previousState,omitempty" ak:"readonly"`
}

// ConnectorLumenSegmentOption is LumenIntelligentGatewaySegmentOptions.java;
// the portal always sends both flags (utils.js:120-126).
type ConnectorLumenSegmentOption struct {
	SegmentName           string `json:"segmentName" ak:"required,trimmed,src=LumenIntelligentGatewaySegmentOptions.java:20-21"`
	AdvertiseOnPremRoutes *bool  `json:"advertiseOnPremRoutes,omitempty" ak:"default=false,src=utils.js:123"`
	DisableInternetExit   *bool  `json:"disableInternetExit,omitempty" ak:"default=false,src=utils.js:124"`
}

// ConnectorLumenInstance is one connector instance
// (LumenIntelligentGatewayInstance.java). An update matches instances by
// id; one sent without id is created. onRampRegion must be one the
// on-ramp regions read lists for the CXP, unused by another connector of
// the gateway, and cannot change once the instance left PENDING
// (LumenIntelligentGatewayConnectorServiceImpl.java:264-292, :371-377, :391-413).
type ConnectorLumenInstance struct {
	ID              *int64 `json:"id,omitempty"`
	Name            string `json:"name" ak:"required,maxlen=256,trimmed,src=LumenIntelligentGatewayInstance.java:24-26"`
	OnRampRegion    string `json:"onRampRegion" ak:"required,trimmed,src=LumenIntelligentGatewayInstance.java:31-32"`
	BandwidthInMbps *int64 `json:"bandwidthInMbps,omitempty" ak:"readonly"`
}

var connectorLumenLoopback = regexp.MustCompile(`^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})/26$`)

// checkConnectorLumenIntelligentGateway mirrors
// LumenIntelligentGatewayConnectorValidator.java:62-98: loopbackPrefix is
// an RFC 1918 /26 network address.
func checkConnectorLumenIntelligentGateway(m map[string]any) error {
	p, _ := m["loopbackPrefix"].(string)
	g := connectorLumenLoopback.FindStringSubmatch(p)
	if g == nil {
		return errors.New("loopbackPrefix must be a /26, such as 10.200.34.0/26")
	}
	var o [4]int
	for i := range o {
		if _, err := fmt.Sscan(g[i+1], &o[i]); err != nil || o[i] > 255 {
			return errors.New("loopbackPrefix must be a /26, such as 10.200.34.0/26")
		}
	}
	if o[3]%64 != 0 {
		return errors.New("loopbackPrefix must be a network address")
	}
	if !(o[0] == 10 || o[0] == 172 && o[1] >= 16 && o[1] <= 31 || o[0] == 192 && o[1] == 168) {
		return errors.New("loopbackPrefix must be an RFC 1918 private prefix")
	}
	return nil
}

// connectorLumenIntelligentGatewayDescriptor: GET, PUT and DELETE answer a
// missing id with 404 AK000003, as every connector does.
// lumenIntelligentGatewayId identifies the family in the GET body and
// LUMEN_INTELLIGENT_GATEWAY in the GET /connectors row, which also carries
// the state the D13 guard reads. Instances merge by id. TPS refuses the
// connector unless the tenant flag is on (Defaults.java:380) and a
// scaleGroupId unless SCALE-GROUPS-FOR-USER-AND-SITES is on
// (LumenIntelligentGatewayConnectorServiceImpl.java:202-208); the portal
// shows scaleGroupId on SUPPORT-SCALE-GROUP-FOR-DX-CONNECTOR
// (multiCloudGatewayConfig/addOrEdit/index.js:142).
var connectorLumenIntelligentGatewayDescriptor = Descriptor{
	Collection:    "lumen-intelligent-gateway-connectors",
	Volatile:      []string{"lastEnabled"},
	FamilyType:    FamilyCheck{Field: "lumenIntelligentGatewayId"},
	ConnectorType: "LUMEN_INTELLIGENT_GATEWAY",
	InUse: []Signature{
		{Status: 400, Code: "AK000002", Message: "associated with"},
		{Status: 400, Code: "AK000002", Message: "is being used by a policy"},
		{Status: 400, Code: "AK000002", Message: "is matched by inter-CXP route policy"},
		{Status: 409, Code: "AK000001", Message: "is still referred externally"},
	},
	Duplicate: []Signature{
		{Status: 400, FieldCode: "constraint.notunique"},
		{Status: 400, FieldCode: "connector.00000003"},
	},
	Provisionable:      true,
	MarkedRowLifecycle: true,
	DocState:           DocStatePlainGet,
	Uniqueness:         Uniqueness{Key: "name", Scope: ScopeConnectorsGroups},
	IDMatchedArrays:    []string{"instances"},
	StateGuard:         StateGuardD13,
	Service:            ServiceTPS,
	CrossCheck:         checkConnectorLumenIntelligentGateway,
	Flags: []FlagRule{
		{Flag: LumenIntelligentGatewayFlag, Effect: FlagTypeAvailable, UISource: "src/_core/constants/featureFlags.js:75-76"},
		{Flag: "BILLING-TAGS", Effect: FlagIncludeField, Field: "billingTags", UISource: "src/views/network/provision/objectConfig/multiCloudGatewayConfig/addOrEdit/index.js:189"},
		{Flag: "SCALE-GROUPS-FOR-USER-AND-SITES", Effect: FlagIncludeField, Field: "scaleGroupId", UISource: "src/views/network/provision/objectConfig/multiCloudGatewayConfig/addOrEdit/index.js:142"},
	},
}

// ConnectorLumenIntelligentGatewayDescriptor returns the Lumen Intelligent Gateway connector write descriptor.
func ConnectorLumenIntelligentGatewayDescriptor() Descriptor {
	return connectorLumenIntelligentGatewayDescriptor.clone()
}

// CreateConnectorLumenIntelligentGateway creates a Lumen Intelligent Gateway connector.
func (ac *AlkiraClient) CreateConnectorLumenIntelligentGateway(ctx context.Context, c *ConnectorLumenIntelligentGatewayConfig) (*ConnectorLumenIntelligentGatewayConfig, *WriteResult, error) {
	core, err := NewCore[ConnectorLumenIntelligentGatewayConfig](ac, connectorLumenIntelligentGatewayDescriptor)
	if err != nil {
		return nil, nil, err
	}
	return core.Create(ctx, c, WriteOptions{})
}

// GetConnectorLumenIntelligentGateway reads one Lumen Intelligent Gateway connector and its raw body.
func (ac *AlkiraClient) GetConnectorLumenIntelligentGateway(ctx context.Context, id string) (*ConnectorLumenIntelligentGatewayConfig, []byte, error) {
	core, err := NewCore[ConnectorLumenIntelligentGatewayConfig](ac, connectorLumenIntelligentGatewayDescriptor)
	if err != nil {
		return nil, nil, err
	}
	return core.Get(ctx, id)
}

// UpdateConnectorLumenIntelligentGateway applies a merge patch to a Lumen Intelligent Gateway connector.
func (ac *AlkiraClient) UpdateConnectorLumenIntelligentGateway(ctx context.Context, id string, patch json.RawMessage) (*ConnectorLumenIntelligentGatewayConfig, *WriteResult, error) {
	core, err := NewCore[ConnectorLumenIntelligentGatewayConfig](ac, connectorLumenIntelligentGatewayDescriptor)
	if err != nil {
		return nil, nil, err
	}
	return core.Update(ctx, id, patch, ListEdits{})
}

// DeleteConnectorLumenIntelligentGateway deletes a Lumen Intelligent Gateway
// connector; a deployed one is marked for deletion until the next provision.
func (ac *AlkiraClient) DeleteConnectorLumenIntelligentGateway(ctx context.Context, id string) (*WriteResult, error) {
	core, err := NewCore[ConnectorLumenIntelligentGatewayConfig](ac, connectorLumenIntelligentGatewayDescriptor)
	if err != nil {
		return nil, err
	}
	return core.Delete(ctx, id)
}

// ListConnectorLumenIntelligentGatewayPaged reads every Lumen Intelligent Gateway connector through paged reads.
func (ac *AlkiraClient) ListConnectorLumenIntelligentGatewayPaged(ctx context.Context) ([]ConnectorLumenIntelligentGatewayConfig, error) {
	core, err := NewCore[ConnectorLumenIntelligentGatewayConfig](ac, connectorLumenIntelligentGatewayDescriptor)
	if err != nil {
		return nil, err
	}
	return core.ListPaged(ctx)
}
