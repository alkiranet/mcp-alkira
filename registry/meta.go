package registry

import (
	"encoding/json"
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
// them, in process or decoded from JSON), keyed by name. It fails, naming
// each, on a schema it cannot read, on a write tool it cannot place or that
// is annotated read-only, on an update or delete without its read tool, on a
// family whose effects contradict its provisioning, and on an argument or
// field whose secrecy it cannot tell.
func ToolMeta(tools []mcp.Tool) (map[string]Meta, error) {
	var errs []error
	tools, errs = normalised(tools)
	byName := make(map[string]mcp.Tool, len(tools))
	for _, t := range tools {
		byName[t.Name] = t
	}
	families := make(map[string]writeFamily, len(writeFamilies))
	for _, f := range writeFamilies {
		families[f.Name] = f
	}
	checked := map[string]bool{}
	out := make(map[string]Meta, len(tools))
	for _, t := range tools {
		if isReadOnly(t) && writeName(t.Name, families) {
			errs = append(errs, fmt.Errorf("write tool %s: annotated read-only", t.Name))
			continue
		}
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
		if name == handlers.CredentialFamily {
			if verb != "create" {
				r, err := objectRef(byName, t, name, false)
				if err != nil {
					errs = append(errs, fmt.Errorf("write tool %s: %w", t.Name, err))
				}
				m.ObjectRef = r
			}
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
			if err := unknownArgs(t, credentialArgs); err != nil {
				errs = append(errs, fmt.Errorf("write tool %s: %w", t.Name, err))
			}
			secrets, err := credentialSecrets(t, verb)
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
		if verb != "create" {
			r, err := objectRef(byName, t, name, f.noReadTool)
			if err != nil {
				errs = append(errs, fmt.Errorf("write tool %s: %w", t.Name, err))
			}
			m.ObjectRef = r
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
		if err := unknownArgs(t, familyArgs); err != nil {
			errs = append(errs, fmt.Errorf("write tool %s: %w", t.Name, err))
		}
		secrets, err := familySecrets(t, f, verb)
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

// writeName reports whether name is a write tool's name: a write family or
// the credential family, then _create, _update or _delete.
func writeName(name string, families map[string]writeFamily) bool {
	cut := strings.LastIndex(name, "_")
	if cut < 0 {
		return false
	}
	fam, verb := name[:cut], name[cut+1:]
	if verb != "create" && verb != "update" && verb != "delete" {
		return false
	}
	_, ok := families[fam]
	return ok || fam == handlers.CredentialFamily
}

// normalised returns tools with every raw input schema decoded into
// InputSchema, as a JSON round trip of tools/list would, and an error for
// each tool whose schema cannot be read that way; those tools are left out.
func normalised(tools []mcp.Tool) ([]mcp.Tool, []error) {
	var errs []error
	out := make([]mcp.Tool, 0, len(tools))
	for _, t := range tools {
		if len(t.RawInputSchema) == 0 {
			out = append(out, t)
			continue
		}
		if len(t.InputSchema.Properties) > 0 {
			errs = append(errs, fmt.Errorf("tool %s: both an input schema and a raw input schema", t.Name))
			continue
		}
		var s mcp.ToolInputSchema
		if err := json.Unmarshal(t.RawInputSchema, &s); err != nil {
			errs = append(errs, fmt.Errorf("tool %s: raw input schema: %w", t.Name, err))
			continue
		}
		t.InputSchema, t.RawInputSchema = s, nil
		out = append(out, t)
	}
	return out, errs
}

// isReadOnly reports whether t is annotated read-only.
func isReadOnly(t mcp.Tool) bool {
	return t.Annotations.ReadOnlyHint != nil && *t.Annotations.ReadOnlyHint
}

// objectRef returns the reference of update or delete tool t of family name:
// its id argument and the read tool of one object with that tool's only
// required argument. A family without a read tool gets an empty read tool.
func objectRef(byName map[string]mcp.Tool, t mcp.Tool, name string, noReadTool bool) (*ObjectRef, error) {
	if _, ok := t.InputSchema.Properties["id"]; !ok {
		return nil, errors.New("no id argument")
	}
	r := &ObjectRef{IDArg: "id"}
	if noReadTool {
		return r, nil
	}
	read := name + "_get_by_id"
	rt, ok := byName[read]
	switch {
	case !ok || !isReadOnly(rt):
		return nil, fmt.Errorf("read tool %s is not a registered read tool", read)
	case len(rt.InputSchema.Required) != 1:
		return nil, fmt.Errorf("read tool %s requires %q, not exactly one argument", read, rt.InputSchema.Required)
	}
	r.ReadTool, r.ReadIDArg = read, rt.InputSchema.Required[0]
	return r, nil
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
