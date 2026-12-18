// Copyright (C) 2026 Alkira Inc. All Rights Reserved.

package tenant

import (
	"context"
	"encoding/json"
	"fmt"
)

// FlowCollectorConfig is the write model of a flow collector (TPS
// model/flowcollector/FlowCollector.java). A PUT replaces every writable
// field (FlowCollectorServiceImpl.java:519-531); this update resends the
// stored body with the patch applied.
type FlowCollectorConfig struct {
	ID   json.Number `json:"id,omitempty" ak:"readonly"`
	Name string      `json:"name" ak:"required,maxlen=256,charset=name,trimmed,src=FlowCollector.java:51-55"`
	// CollectorType, TransportProtocol and ExportType have one value each;
	// the portal sends them (GenericCollectorForm.js:125-144).
	CollectorType     *string `json:"collectorType,omitempty" ak:"default=GENERIC,enum=GENERIC,src=FlowCollector.java:61-62|:136-138"`
	Segment           *string `json:"segment,omitempty" ak:"maxlen=256,src=FlowCollector.java:64"`
	DestinationIP     *string `json:"destinationIp,omitempty" ak:"exclusive=destination:ip"`
	DestinationFqdn   *string `json:"destinationFqdn,omitempty" ak:"exclusive=destination:fqdn"`
	DestinationPort   *int64  `json:"destinationPort" ak:"required,range=1..65535,src=FlowCollector.java:74-75|GenericCollectorForm.js:125-144"`
	TransportProtocol *string `json:"transportProtocol,omitempty" ak:"default=UDP,enum=UDP,src=FlowCollector.java:77-78|:140-142"`
	ExportType        *string `json:"exportType,omitempty" ak:"default=IPFIX,enum=IPFIX,src=FlowCollector.java:80-81|:144-146"`
	// FlowRecordTemplateID names a GET /flow-collector-templates row; 1 is the only one.
	FlowRecordTemplateID *int64   `json:"flowRecordTemplateId" ak:"default=1,src=FlowCollector.java:83-84|FlowCollectorTemplate.java:22-42"`
	Cxps                 []string `json:"cxps" ak:"required,minitems=1,src=FlowCollector.java:86-87"`
	Enabled              *bool    `json:"enabled" ak:"required,src=FlowCollector.java:89-90"`

	SegmentID           *int64          `json:"segmentId,omitempty" ak:"readonly"`
	InternalName        string          `json:"internalName,omitempty" ak:"readonly"`
	State               string          `json:"state,omitempty" ak:"readonly"`
	PreviousState       string          `json:"previousState,omitempty" ak:"readonly"`
	DocState            string          `json:"docState,omitempty" ak:"readonly"`
	Metadata            json.RawMessage `json:"metadata,omitempty" ak:"readonly"`
	ProductID           string          `json:"productId,omitempty" ak:"readonly"`
	RouteTag            *int64          `json:"routeTag,omitempty" ak:"readonly"`
	LastConfigUpdatedAt *int64          `json:"lastConfigUpdatedAt,omitempty" ak:"readonly"`
	ValidationState     json.RawMessage `json:"validationState,omitempty" ak:"readonly"`
	TenantID            *int64          `json:"tenantId,omitempty" ak:"readonly"`
	TenantNetworkID     *int64          `json:"tenantNetworkId,omitempty" ak:"readonly"`
}

// flowCollectorCheck holds FlowCollectorValidator.java:13-24: exactly one
// of destinationIp and destinationFqdn, and a segment only with an IP.
func flowCollectorCheck(body map[string]any) error {
	ip, _ := body["destinationIp"].(string)
	fqdn, _ := body["destinationFqdn"].(string)
	switch {
	case ip == "" && fqdn == "":
		return fmt.Errorf("one of destinationIp and destinationFqdn is required")
	case ip != "" && fqdn != "":
		return fmt.Errorf("destinationIp and destinationFqdn are exclusive")
	}
	if s, _ := body["segment"].(string); s != "" && fqdn != "" {
		return fmt.Errorf("segment can be set only with destinationIp")
	}
	return nil
}

// flowCollectorDescriptor: a missing id answers 404 AK000003
// (FlowCollectorServiceImpl.java:438; AbstractNetworkCRUDService.java:291).
// A taken name answers 400 constraint.notunique (:249-252); a collector a
// policy or rule names refuses the delete with 400 AK000002 and no field
// errors (:736-738). A deployed collector is marked for
// deletion until the next provision (:734-759) and its GET needs
// includeMarkedForDeletion; TPS refuses an update while it is SCHEDULED,
// FAILED or IN_PROGRESS (ProvisionedEntityValidatorImpl.java:35-52). The
// paged list also returns marked rows, as the name check counts them.
var flowCollectorDescriptor = Descriptor{
	Collection:         "flow-collectors",
	FamilyType:         FamilyCheck{Field: "flowRecordTemplateId"},
	InUse:              []Signature{{Status: 400, Code: "AK000002", Message: "is being used in a policy or a rule"}},
	Duplicate:          []Signature{{Status: 400, FieldCode: "constraint.notunique"}},
	Provisionable:      true,
	MarkedRowLifecycle: true,
	DocState:           DocStateField,
	Uniqueness:         Uniqueness{Key: "name", Scope: ScopeCollection},
	StateGuard:         StateGuardD13,
	Service:            ServiceTPS,
	CrossCheck:         flowCollectorCheck,
}

// FlowCollectorDescriptor returns the flow collector write descriptor.
func FlowCollectorDescriptor() Descriptor { return flowCollectorDescriptor.clone() }

// CreateFlowCollector creates a flow collector.
func (ac *AlkiraClient) CreateFlowCollector(ctx context.Context, obj *FlowCollectorConfig) (*FlowCollectorConfig, *WriteResult, error) {
	return mgmtCreate(ctx, ac, flowCollectorDescriptor, obj)
}

// GetFlowCollector reads one flow collector and its raw body.
func (ac *AlkiraClient) GetFlowCollector(ctx context.Context, id string) (*FlowCollectorConfig, []byte, error) {
	return mgmtGet[FlowCollectorConfig](ctx, ac, flowCollectorDescriptor, id)
}

// UpdateFlowCollector applies a merge patch to a flow collector.
func (ac *AlkiraClient) UpdateFlowCollector(ctx context.Context, id string, patch json.RawMessage) (*FlowCollectorConfig, *WriteResult, error) {
	return mgmtUpdate[FlowCollectorConfig](ctx, ac, flowCollectorDescriptor, id, patch)
}

// DeleteFlowCollector deletes a flow collector.
func (ac *AlkiraClient) DeleteFlowCollector(ctx context.Context, id string) (*WriteResult, error) {
	return mgmtDelete[FlowCollectorConfig](ctx, ac, flowCollectorDescriptor, id)
}

// ListFlowCollectorPaged reads every flow collector through paged reads.
func (ac *AlkiraClient) ListFlowCollectorPaged(ctx context.Context) ([]FlowCollectorConfig, error) {
	return mgmtList[FlowCollectorConfig](ctx, ac, flowCollectorDescriptor)
}
