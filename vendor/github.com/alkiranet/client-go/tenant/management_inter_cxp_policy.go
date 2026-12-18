// Copyright (C) 2026 Alkira Inc. All Rights Reserved.

package tenant

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
)

// InterCxpRoutePolicyConfig is the write model of an inter-CXP route
// policy (TPS model/intercxproutepolicy/InterCxpRoutePolicy.java). A
// network holds many; each controls the routes of one segment that one
// source CXP sends to the destination CXPs.
type InterCxpRoutePolicyConfig struct {
	ID          json.Number `json:"id,omitempty" ak:"readonly"`
	Name        string      `json:"name" ak:"required,maxlen=256,charset=name,src=InterCxpRoutePolicy.java:60-64"`
	Description *string     `json:"description,omitempty" ak:"maxlen=512,charset=name,src=InterCxpRoutePolicy.java:66-69"`
	// Segment, sourceCxps and direction cannot change after create
	// (InterCxpRoutePolicyServiceImpl.java:748-770).
	Segment    string   `json:"segment" ak:"required,immutable,src=InterCxpRoutePolicy.java:71-72"`
	SourceCxps []string `json:"sourceCxps" ak:"required,immutable,minitems=1,maxitems=1,src=InterCxpRoutePolicy.java:77-79"`
	DestCxps   []string `json:"destCxps" ak:"required,minitems=1,src=InterCxpRoutePolicy.java:81-82"`
	Direction  *string  `json:"direction,omitempty" ak:"immutable,default=OUTBOUND,enum=OUTBOUND,src=InterCxpRoutePolicyValidator.java:27-30"`
	Enabled    *bool    `json:"enabled" ak:"required,src=InterCxpRoutePolicy.java:87-88"`
	// Rules apply in array order; TPS renumbers sequenceNo on every save
	// (InterCxpRoutePolicyTranslator.java:166-175).
	Rules []InterCxpRoutePolicyRule `json:"rules" ak:"required,minitems=1,maxitems=20,distinct=name,src=InterCxpRoutePolicyValidator.java:32-44|routePolicyUtil.js:9"`

	State               string `json:"state,omitempty" ak:"readonly"`
	PreviousState       string `json:"previousState,omitempty" ak:"readonly"`
	DocState            string `json:"docState,omitempty" ak:"readonly"`
	LastConfigUpdatedAt *int64 `json:"lastConfigUpdatedAt,omitempty" ak:"readonly"`
	UpdatedBy           string `json:"updatedBy,omitempty" ak:"readonly"`
}

// InterCxpRoutePolicyRule is one rule (InterCxpRoutePolicyRule.java).
type InterCxpRoutePolicyRule struct {
	SequenceNo *int64                    `json:"sequenceNo,omitempty" ak:"readonly"`
	Name       string                    `json:"name" ak:"required,maxlen=256,charset=name,src=InterCxpRoutePolicyRule.java:36-40"`
	Match      *InterCxpRoutePolicyMatch `json:"match" ak:"required"`
	Action     string                    `json:"action" ak:"required,enum=ALLOW|DENY,src=InterCxpRoutePolicyRule.java:46-47"`
	Set        *InterCxpRoutePolicySet   `json:"set,omitempty"`
}

// InterCxpRoutePolicyMatch selects routes: all, or at least one list
// (InterCxpRoutePolicyValidator.java:49-101). serviceGroupIds needs the
// tenant feature RELEASE-INTER-CXP-ROUTE-POLICY-SERVICE-GROUP-SUPPORT.
type InterCxpRoutePolicyMatch struct {
	All                      *bool   `json:"all,omitempty"`
	PrefixListIDs            []int64 `json:"prefixListIds,omitempty" ak:"maxitems=1,src=InterCxpRoutePolicyRuleMatch.java:25-35"`
	CommunityListIDs         []int64 `json:"communityListIds,omitempty" ak:"maxitems=1,src=InterCxpRoutePolicyRuleMatch.java:25-35"`
	ExtendedCommunityListIDs []int64 `json:"extendedCommunityListIds,omitempty" ak:"maxitems=1,src=InterCxpRoutePolicyRuleMatch.java:25-35"`
	AsPathListIDs            []int64 `json:"asPathListIds,omitempty" ak:"maxitems=1,src=InterCxpRoutePolicyRuleMatch.java:25-35"`
	ConnectorGroupIDs        []int64 `json:"connectorGroupIds,omitempty" ak:"maxitems=25,src=InterCxpRoutePolicyRuleMatch.java:37-47"`
	SegmentResourceIDs       []int64 `json:"segmentResourceIds,omitempty" ak:"maxitems=20,src=InterCxpRoutePolicyRuleMatch.java:37-47"`
	ServiceGroupIDs          []int64 `json:"serviceGroupIds,omitempty" ak:"maxitems=25,src=InterCxpRoutePolicyRuleMatch.java:37-47"`
}

// InterCxpRoutePolicySet changes the routes an ALLOW rule matches
// (InterCxpRoutePolicySetParams.java). resetLocalPrefToDefault, even
// false, needs the tenant feature
// RELEASE-INTER-CXP-ROUTE-POLICY-SERVICE-GROUP-SUPPORT
// (InterCxpRoutePolicyServiceImpl.java:692-697, :883-890).
type InterCxpRoutePolicySet struct {
	AsPathPrepend           *string `json:"asPathPrepend,omitempty"`
	Community               *string `json:"community,omitempty"`
	ExtendedCommunity       *string `json:"extendedCommunity,omitempty"`
	ResetLocalPrefToDefault *bool   `json:"resetLocalPrefToDefault,omitempty"`
}

// interCxpRoutePolicyCheck holds the cross-field rules of
// InterCxpRoutePolicyValidator.java:49-146.
func interCxpRoutePolicyCheck(body map[string]any) error {
	src, _ := body["sourceCxps"].([]any)
	dst, _ := body["destCxps"].([]any)
	seen := map[any]bool{}
	for _, d := range dst {
		if slices.Contains(src, d) {
			return fmt.Errorf("destCxps must not hold the source CXP %v", d)
		}
		if seen[d] {
			return fmt.Errorf("destCxps holds %v twice", d)
		}
		seen[d] = true
	}
	rules, _ := body["rules"].([]any)
	for i, r := range rules {
		rm, _ := r.(map[string]any)
		m, _ := rm["match"].(map[string]any)
		has := func(k string) bool { l, _ := m[k].([]any); return len(l) > 0 }
		lists := []string{"prefixListIds", "communityListIds", "extendedCommunityListIds", "asPathListIds", "connectorGroupIds", "segmentResourceIds", "serviceGroupIds"}
		n := 0
		for _, k := range lists {
			if has(k) {
				n++
			}
		}
		all, _ := m["all"].(bool)
		switch {
		case all && n > 0:
			return fmt.Errorf("rules[%d].match: all excludes every list", i)
		case !all && n == 0:
			return fmt.Errorf("rules[%d].match: set all or at least one list", i)
		}
		for _, pair := range [][2]string{{"connectorGroupIds", "segmentResourceIds"}, {"connectorGroupIds", "extendedCommunityListIds"},
			{"segmentResourceIds", "extendedCommunityListIds"}, {"serviceGroupIds", "connectorGroupIds"}, {"serviceGroupIds", "segmentResourceIds"},
			{"serviceGroupIds", "extendedCommunityListIds"}} {
			if has(pair[0]) && has(pair[1]) {
				return fmt.Errorf("rules[%d].match: %s and %s are exclusive", i, pair[0], pair[1])
			}
		}
		set, _ := rm["set"].(map[string]any)
		if rm["action"] == "DENY" && len(set) > 0 {
			return fmt.Errorf("rules[%d]: a DENY rule takes no set", i)
		}
		if reset, _ := set["resetLocalPrefToDefault"].(bool); reset {
			if p, _ := set["asPathPrepend"].(string); p == "" || !has("serviceGroupIds") && !has("prefixListIds") && !has("segmentResourceIds") {
				return fmt.Errorf("rules[%d]: resetLocalPrefToDefault needs asPathPrepend and a match on serviceGroupIds, prefixListIds or segmentResourceIds", i)
			}
		}
	}
	return nil
}

// interCxpRoutePolicyDescriptor: a missing id, and a policy marked for
// deletion, answer 404 AK000003 (InterCxpRoutePolicyServiceImpl.java:365-374,
// :1056-1062); TPS serves marked rows to no GET by id, so the pre-GET sees
// them as not found. A taken name, or another policy for the same segment,
// direction and CXP pair, answers 400 constraint.exists (:699-707, :772-788).
// A deployed policy is marked for deletion until the next provision
// (:329-359). Nothing references a policy. TPS runs no entity-state check
// on update (:316-325).
var interCxpRoutePolicyDescriptor = Descriptor{
	Collection:         "intercxp-route-policies",
	FamilyType:         FamilyCheck{Field: "sourceCxps"},
	Duplicate:          []Signature{{Status: 400, FieldCode: "constraint.exists"}},
	Provisionable:      true,
	MarkedRowLifecycle: true,
	DocState:           DocStatePlainGet,
	Uniqueness:         Uniqueness{Key: "name", Scope: ScopeCollection},
	Service:            ServiceTPS,
	CrossCheck:         interCxpRoutePolicyCheck,
}

// InterCxpRoutePolicyDescriptor returns the inter-CXP route policy write descriptor.
func InterCxpRoutePolicyDescriptor() Descriptor { return interCxpRoutePolicyDescriptor.clone() }

// CreateInterCxpRoutePolicy creates an inter-CXP route policy.
func (ac *AlkiraClient) CreateInterCxpRoutePolicy(ctx context.Context, obj *InterCxpRoutePolicyConfig) (*InterCxpRoutePolicyConfig, *WriteResult, error) {
	return mgmtCreate(ctx, ac, interCxpRoutePolicyDescriptor, obj)
}

// GetInterCxpRoutePolicy reads one inter-CXP route policy and its raw body.
func (ac *AlkiraClient) GetInterCxpRoutePolicy(ctx context.Context, id string) (*InterCxpRoutePolicyConfig, []byte, error) {
	return mgmtGet[InterCxpRoutePolicyConfig](ctx, ac, interCxpRoutePolicyDescriptor, id)
}

// UpdateInterCxpRoutePolicy applies a merge patch to an inter-CXP route policy.
func (ac *AlkiraClient) UpdateInterCxpRoutePolicy(ctx context.Context, id string, patch json.RawMessage) (*InterCxpRoutePolicyConfig, *WriteResult, error) {
	return mgmtUpdate[InterCxpRoutePolicyConfig](ctx, ac, interCxpRoutePolicyDescriptor, id, patch)
}

// DeleteInterCxpRoutePolicy deletes an inter-CXP route policy.
func (ac *AlkiraClient) DeleteInterCxpRoutePolicy(ctx context.Context, id string) (*WriteResult, error) {
	return mgmtDelete[InterCxpRoutePolicyConfig](ctx, ac, interCxpRoutePolicyDescriptor, id)
}

// ListInterCxpRoutePolicyPaged reads every inter-CXP route policy through paged reads.
func (ac *AlkiraClient) ListInterCxpRoutePolicyPaged(ctx context.Context) ([]InterCxpRoutePolicyConfig, error) {
	return mgmtList[InterCxpRoutePolicyConfig](ctx, ac, interCxpRoutePolicyDescriptor)
}
