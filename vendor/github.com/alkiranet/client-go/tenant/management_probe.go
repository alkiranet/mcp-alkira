// Copyright (C) 2026 Alkira Inc. All Rights Reserved.

package tenant

import (
	"context"
	"encoding/json"
	"fmt"
)

// HealthProbeConfig is the write model of a health probe (TPS
// model/probe/Probe.java), with a UUID id. The prober and billing pick up a
// create, update or delete at once (ProbeServiceImpl.java:202-234,
// :282-288, :386-417); nothing is provisioned.
type HealthProbeConfig struct {
	ID          string  `json:"id,omitempty" ak:"readonly"`
	Name        string  `json:"name" ak:"required,maxlen=256,charset=name,src=Probe.java:54-58"`
	Description *string `json:"description,omitempty" ak:"maxlen=512,charset=description,src=Probe.java:60-62"`
	// Type selects the shape of parameters (Probe.java:67-79).
	Type       string                 `json:"type" ak:"required,enum=TCP|HTTP|HTTPS,src=Probe.java:64-65|:129-133"`
	Parameters *HealthProbeParameters `json:"parameters" ak:"required"`
	Enabled    *bool                  `json:"enabled" ak:"required,src=Probe.java:81-82"`
	// NetworkEntity is the internet application the probe checks; it cannot
	// change (ProbeServiceImpl.java:261-269).
	NetworkEntity    *HealthProbeEntity `json:"networkEntity" ak:"required,immutable"`
	FailureThreshold *int64             `json:"failureThreshold,omitempty" ak:"range=1..50,src=ProbeValidator.java:32-35"`
	SuccessThreshold *int64             `json:"successThreshold,omitempty" ak:"range=1..50,src=ProbeValidator.java:36-39"`
	PeriodSeconds    *int64             `json:"periodSeconds,omitempty" ak:"range=60..360,src=ProbeValidator.java:40-43"`
	TimeoutSeconds   *int64             `json:"timeoutSeconds,omitempty" ak:"range=60..360,src=ProbeValidator.java:44-51"`

	TenantID        *int64 `json:"tenantId,omitempty" ak:"readonly"`
	TenantNetworkID *int64 `json:"tenantNetworkId,omitempty" ak:"readonly"`
	LastUpdated     *int64 `json:"lastUpdated,omitempty" ak:"readonly"`
	InternalName    string `json:"internalName,omitempty" ak:"readonly"`
	ProductID       string `json:"productId,omitempty" ak:"readonly"`
}

// HealthProbeEntity names the probed object. TPS allows only
// INTERNET_APPLICATION (Probe.java:39-40; ProbeValidator.java:53-58).
type HealthProbeEntity struct {
	ID   string `json:"id" ak:"required"`
	Type string `json:"type" ak:"required,enum=INTERNET_APPLICATION,src=Probe.java:39-40|:141-147"`
}

// HealthProbeParameters is the union of the TCP, HTTP and HTTPS parameter
// shapes (TcpProbeParameters.java, HttpProbeParameters.java,
// HttpsProbeParameters.java). headers can carry credentials such as an
// Authorization value: it is secret, so no tool sets it, an update resends
// the stored map and every output masks it.
type HealthProbeParameters struct {
	Port                  *int64                 `json:"port,omitempty" ak:"range=1..65535,src=TcpProbeParameters.java:21-23"`
	URI                   *string                `json:"uri,omitempty" ak:"maxlen=2000,src=HttpProbeParameters.java:25-32"`
	ServerName            *string                `json:"serverName,omitempty" ak:"maxlen=253,src=HttpsProbeParameters.java:24-36"`
	DisableCertValidation *bool                  `json:"disableCertValidation,omitempty"`
	CaCertificate         *string                `json:"caCertificate,omitempty"`
	Validators            []HealthProbeValidator `json:"validators,omitempty"`
	Headers               map[string]string      `json:"headers,omitempty" ak:"secret"`
}

// HealthProbeValidator checks a response (model/probe/Validator.java:22-67).
type HealthProbeValidator struct {
	Type       string                    `json:"type" ak:"required,enum=HTTP_STATUS_CODE|HTTP_RESPONSE_BODY,src=Validator.java:22-67"`
	Parameters *HealthProbeValidatorArgs `json:"parameters" ak:"required"`
}

// HealthProbeValidatorArgs holds statusCode for HTTP_STATUS_CODE (a comma
// list of codes or lo-hi ranges) and regex for HTTP_RESPONSE_BODY.
type HealthProbeValidatorArgs struct {
	StatusCode *string `json:"statusCode,omitempty"`
	Regex      *string `json:"regex,omitempty" ak:"maxlen=256,src=Validator.java:22-67"`
}

// healthProbeCheck holds the parameter shape of each probe type, the
// validator arguments of each validator type, and timeoutSeconds <=
// periodSeconds (ProbeValidator.java:44-51, :81-104).
func healthProbeCheck(body map[string]any) error {
	p, _ := body["parameters"].(map[string]any)
	set := func(k string) bool { return p[k] != nil }
	switch body["type"] {
	case "TCP":
		if !set("port") {
			return fmt.Errorf("parameters.port is required for a TCP probe")
		}
		for _, k := range []string{"uri", "serverName", "disableCertValidation", "caCertificate", "validators", "headers"} {
			if set(k) {
				return fmt.Errorf("parameters.%s does not apply to a TCP probe", k)
			}
		}
	case "HTTP", "HTTPS":
		if !set("uri") {
			return fmt.Errorf("parameters.uri is required for an %s probe", body["type"])
		}
		if set("port") {
			return fmt.Errorf("parameters.port applies only to a TCP probe; an %s probe takes the port from uri", body["type"])
		}
		if body["type"] == "HTTP" {
			for _, k := range []string{"serverName", "disableCertValidation", "caCertificate"} {
				if set(k) {
					return fmt.Errorf("parameters.%s applies only to an HTTPS probe", k)
				}
			}
		}
	}
	vs, _ := p["validators"].([]any)
	for i, v := range vs {
		m, _ := v.(map[string]any)
		a, _ := m["parameters"].(map[string]any)
		want := map[any]string{"HTTP_STATUS_CODE": "statusCode", "HTTP_RESPONSE_BODY": "regex"}[m["type"]]
		if want != "" && a[want] == nil {
			return fmt.Errorf("parameters.validators[%d].parameters.%s is required for type %v", i, want, m["type"])
		}
	}
	period, timeout := int64(60), int64(60)
	if n, ok := body["periodSeconds"].(json.Number); ok {
		period, _ = n.Int64()
	} else if f, ok := body["periodSeconds"].(float64); ok {
		period = int64(f)
	}
	if n, ok := body["timeoutSeconds"].(json.Number); ok {
		timeout, _ = n.Int64()
	} else if f, ok := body["timeoutSeconds"].(float64); ok {
		timeout = int64(f)
	}
	if timeout > period {
		return fmt.Errorf("timeoutSeconds must not exceed periodSeconds")
	}
	return nil
}

// healthProbeDescriptor: a PUT of a missing id answers 404 AK000003
// (ProbeServiceImpl.java:254-257). A GET of a missing id answers 200 with
// an empty body (:193-197); a DELETE of one fails on a null dereference.
// Names are not unique (ProbeEntity.java:40-42). Nothing references a
// probe; a probe keeps its internet application from being deleted.
var healthProbeDescriptor = Descriptor{
	Collection:    "probes",
	EmptyNotFound: true,
	FamilyType:    FamilyCheck{Field: "networkEntity"},
	DocState:      DocStateMissingIsAdded,
	Service:       ServiceTPS,
	CrossCheck:    healthProbeCheck,
}

// HealthProbeDescriptor returns the health probe write descriptor.
func HealthProbeDescriptor() Descriptor { return healthProbeDescriptor.clone() }

// CreateHealthProbe creates a health probe.
func (ac *AlkiraClient) CreateHealthProbe(ctx context.Context, obj *HealthProbeConfig) (*HealthProbeConfig, *WriteResult, error) {
	return mgmtCreate(ctx, ac, healthProbeDescriptor, obj)
}

// GetHealthProbe reads one health probe and its raw body.
func (ac *AlkiraClient) GetHealthProbe(ctx context.Context, id string) (*HealthProbeConfig, []byte, error) {
	return mgmtGet[HealthProbeConfig](ctx, ac, healthProbeDescriptor, id)
}

// UpdateHealthProbe applies a merge patch to a health probe.
func (ac *AlkiraClient) UpdateHealthProbe(ctx context.Context, id string, patch json.RawMessage) (*HealthProbeConfig, *WriteResult, error) {
	return mgmtUpdate[HealthProbeConfig](ctx, ac, healthProbeDescriptor, id, patch)
}

// DeleteHealthProbe deletes a health probe.
func (ac *AlkiraClient) DeleteHealthProbe(ctx context.Context, id string) (*WriteResult, error) {
	return mgmtDelete[HealthProbeConfig](ctx, ac, healthProbeDescriptor, id)
}

// ListHealthProbePaged reads every health probe through paged reads.
func (ac *AlkiraClient) ListHealthProbePaged(ctx context.Context) ([]HealthProbeConfig, error) {
	return mgmtList[HealthProbeConfig](ctx, ac, healthProbeDescriptor)
}
