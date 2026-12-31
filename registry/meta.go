package registry

import (
	"errors"
	"fmt"
	"strings"

	ak "github.com/alkiranet/client-go/tenant"
	"github.com/alkiranet/mcp-alkira/handlers"
	"github.com/mark3labs/mcp-go/mcp"
)

// Meta is what a caller needs to gate a tool call: what kind of change it
// makes, whether it bills, whether it takes two steps, and how to read the
// object it changes.
type Meta struct {
	Family       string          `json:"family"`
	Verb         string          `json:"verb"`
	Effect       handlers.Effect `json:"effect"`
	Billable     bool            `json:"billable"`
	TwoStep      bool            `json:"twoStep"`
	SecretFields []string        `json:"secretFields"`
	ObjectRef    *ObjectRef      `json:"objectRef"`
}

// ObjectRef names the object an update or delete changes and how to read it.
type ObjectRef struct {
	// IDArg is the argument of the write tool holding the id.
	IDArg string `json:"idArg"`
	// ReadTool is the read tool of one object, "<family>_get_by_id".
	ReadTool string `json:"readTool"`
	// ReadIDArg is the read tool's only required argument.
	ReadIDArg string `json:"readIdArg"`
	// RestPath is the entity GET below the API root, with the placeholders
	// {tenantNetworkId}, {id} and {type}.
	RestPath string `json:"restPath"`
	// TypeFrom says where {type}'s value comes from; set only when RestPath has {type}.
	TypeFrom *TypeFrom `json:"typeFrom,omitempty"`
	// TypeSegments maps a type value to its URL segment; a value whose
	// segment is identical is left out.
	TypeSegments map[string]string `json:"typeSegments,omitempty"`
}

// TypeFrom is the source of the {type} placeholder: a top-level argument, or
// the single key of an object argument.
type TypeFrom struct {
	Arg         string `json:"arg,omitempty"`
	SingleKeyOf string `json:"singleKeyOf,omitempty"`
}

const credentialRestPath = "/credentials/{type}/meta/{id}"

// ToolMeta returns the metadata of every tool in tools (as tools/list returns
// them), keyed by name. It fails, naming each, on a write tool it cannot
// place, on a family whose effects contradict its provisioning, and on an
// argument field whose secrecy it cannot tell.
func ToolMeta(tools []mcp.Tool) (map[string]Meta, error) {
	byName := make(map[string]mcp.Tool, len(tools))
	for _, t := range tools {
		byName[t.Name] = t
	}
	families := make(map[string]writeFamily, len(writeFamilies))
	for _, f := range writeFamilies {
		families[f.Name] = f
	}
	var errs []error
	checked := map[string]bool{}
	out := make(map[string]Meta, len(tools))
	for _, t := range tools {
		if isReadOnly(t) || t.Name == "tenant_network_validate" {
			out[t.Name] = Meta{Effect: handlers.EffectRead, SecretFields: []string{}}
			continue
		}
		cut := strings.LastIndex(t.Name, "_")
		if cut < 0 {
			errs = append(errs, fmt.Errorf("write tool %s: no family and verb", t.Name))
			continue
		}
		name, verb := t.Name[:cut], t.Name[cut+1:]
		if verb != "create" && verb != "update" && verb != "delete" {
			errs = append(errs, fmt.Errorf("write tool %s: unknown verb %q", t.Name, verb))
			continue
		}
		m := Meta{Family: name, Verb: verb, SecretFields: []string{}}
		if verb != "create" {
			m.ObjectRef = &ObjectRef{IDArg: "id", ReadTool: name + "_get_by_id", ReadIDArg: soleRequired(byName[name+"_get_by_id"])}
		}
		if name == handlers.CredentialFamily {
			m.Effect = handlers.EffectInternal
			m.TwoStep = verb == "delete"
			if m.ObjectRef != nil {
				m.ObjectRef.RestPath = credentialRestPath
				if verb == "delete" {
					m.ObjectRef.TypeFrom = &TypeFrom{Arg: "type"}
				} else {
					m.ObjectRef.TypeFrom = &TypeFrom{SingleKeyOf: "credential"}
				}
				segs, err := credentialTypeSegments(byName)
				if err != nil {
					errs = append(errs, fmt.Errorf("write tool %s: %w", t.Name, err))
				}
				m.ObjectRef.TypeSegments = segs
			}
			secrets, err := credentialSecrets(t)
			if err != nil {
				errs = append(errs, fmt.Errorf("write tool %s: %w", t.Name, err))
			}
			m.SecretFields = secrets
			out[t.Name] = m
			continue
		}
		f, ok := families[name]
		if !ok {
			errs = append(errs, fmt.Errorf("write tool %s: unknown write family %q", t.Name, name))
			continue
		}
		if !checked[name] {
			checked[name] = true
			switch {
			case f.Descriptor.Provisionable && !f.effects.IsZero():
				errs = append(errs, fmt.Errorf("write family %s: provisioned, yet declares effects %+v", name, f.effects))
			case !f.Descriptor.Provisionable && f.effects.IsZero():
				errs = append(errs, fmt.Errorf("write family %s: not provisioned, yet declares no effects", name))
			}
		}
		if f.Descriptor.Provisionable {
			m.Effect = handlers.EffectStaged
		} else {
			m.Effect = f.effects.Of(verb)
		}
		m.Billable = verb == "create" && f.billable
		m.TwoStep = verb == "delete" || verb == "create" && f.createConfirm || verb == "update" && f.updateConfirm
		if m.ObjectRef != nil {
			m.ObjectRef.RestPath = restPath(f.Descriptor)
		}
		secrets, err := familySecrets(t, f)
		if err != nil {
			errs = append(errs, fmt.Errorf("write tool %s: %w", t.Name, err))
		}
		m.SecretFields = secrets
		out[t.Name] = m
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return out, nil
}

// isReadOnly reports whether t is annotated read-only.
func isReadOnly(t mcp.Tool) bool {
	return t.Annotations.ReadOnlyHint != nil && *t.Annotations.ReadOnlyHint
}

// soleRequired returns t's only required argument, or "" when it has none or several.
func soleRequired(t mcp.Tool) string {
	if len(t.InputSchema.Required) != 1 {
		return ""
	}
	return t.InputSchema.Required[0]
}

// restPath is the entity GET the write pipeline issues for d (client-go
// Descriptor.entityURI), below the API root.
func restPath(d ak.Descriptor) string {
	switch {
	case d.TenantLevel:
		return "/" + d.Collection + "/{id}"
	case d.V1Path:
		return "/v1/tenantnetworks/{tenantNetworkId}/" + d.Collection + "/{id}"
	}
	return "/tenantnetworks/{tenantNetworkId}/" + d.Collection + "/{id}"
}

// credentialTypeSegments maps each credential type name the credential tools
// take (the keys of their credential argument and the values of their type
// argument) to the URL segment the credentials pipeline sends for it,
// leaving out the names whose segment is identical; nil when all are.
func credentialTypeSegments(byName map[string]mcp.Tool) (map[string]string, error) {
	var names []string
	for _, verb := range []string{"create", "update", "delete"} {
		props := byName[handlers.CredentialFamily+"_"+verb].InputSchema.Properties
		if cred, ok := props["credential"].(map[string]any); ok {
			kinds, _ := cred["properties"].(map[string]any)
			for k := range kinds {
				names = append(names, k)
			}
		}
		if typ, ok := props["type"].(map[string]any); ok {
			enum, _ := typ["enum"].([]any)
			for _, v := range enum {
				if s, ok := v.(string); ok {
					names = append(names, s)
				}
			}
		}
	}
	var segs map[string]string
	for _, name := range names {
		kind, ok := ak.CredentialKindOf(name)
		if !ok {
			return nil, fmt.Errorf("credential type %s has no kind", name)
		}
		if kind.Type != name {
			if segs == nil {
				segs = map[string]string{}
			}
			segs[name] = kind.Type
		}
	}
	return segs, nil
}
