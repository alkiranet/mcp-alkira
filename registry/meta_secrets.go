package registry

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	ak "github.com/alkiranet/client-go/tenant"
	"github.com/alkiranet/mcp-alkira/handlers"
	"github.com/mark3labs/mcp-go/mcp"
)

// familySecretArgs are the arguments of a family's write tools that carry
// field values.
var familySecretArgs = []string{"body", "patch", "add", "remove"}

// familyArgs and credentialArgs are the top-level arguments a family's or
// the credential write tools may take; any other argument's values are
// never checked for secrets.
var (
	familyArgs     = append([]string{"id", "confirmCode"}, familySecretArgs...)
	credentialArgs = []string{"id", "confirmCode", "credential", "name", "description", "expires", "type"}
)

// unknownArgs returns an error naming the arguments of t outside allowed.
func unknownArgs(t mcp.Tool, allowed []string) error {
	var unknown []string
	for _, k := range slices.Sorted(maps.Keys(t.InputSchema.Properties)) {
		if !slices.Contains(allowed, k) {
			unknown = append(unknown, k)
		}
	}
	if unknown == nil {
		return nil
	}
	return fmt.Errorf("argument %s: not one whose secrets are known", strings.Join(unknown, ", "))
}

// familySecrets returns the secret field paths of tool t of family f. A
// create or update without a value argument is an error: its values could
// not be checked.
func familySecrets(t mcp.Tool, f writeFamily, verb string) ([]string, error) {
	rules := f.rules()
	var out []string
	found := false
	for _, arg := range familySecretArgs {
		node, ok := t.InputSchema.Properties[arg].(map[string]any)
		if !ok {
			continue
		}
		found = true
		paths, err := secretPaths(node, rules, f.urlKeys, "/"+arg)
		if err != nil {
			return nil, err
		}
		out = append(out, paths...)
	}
	if !found && verb != "delete" {
		return nil, fmt.Errorf("no %s argument", strings.Join(familySecretArgs, ", "))
	}
	return sortedPaths(out), nil
}

// credentialSecrets returns the secret field paths of credential tool t, one
// set per credential type its credential argument takes. A create or update
// without a credential object is an error.
func credentialSecrets(t mcp.Tool, verb string) ([]string, error) {
	cred, _ := t.InputSchema.Properties["credential"].(map[string]any)
	kinds, ok := cred["properties"].(map[string]any)
	if !ok && verb != "delete" {
		return nil, errors.New("no credential object argument")
	}
	var out []string
	for typ, node := range kinds {
		kind, ok := ak.CredentialKindOf(typ)
		if !ok {
			return nil, fmt.Errorf("credential type %s has no kind", typ)
		}
		rules, err := kind.Rules()
		if err != nil {
			return nil, fmt.Errorf("credential type %s: %w", typ, err)
		}
		obj, _ := node.(map[string]any)
		paths, err := secretPaths(obj, rules, nil, "/"+handlers.CredentialFamily+"/"+typ)
		if err != nil {
			return nil, err
		}
		out = append(out, paths...)
	}
	return sortedPaths(out), nil
}

// secretPaths returns the paths, below prefix, of the secret properties of
// object schema node, whose fields rules describe: a Secret, WriteOnly or
// Masked field, or a URL key (whose value may carry a password). The whole
// value of a secret field is secret, so nothing below it is listed. An array
// item or map value adds the segment "*". A property without a rule is an
// error: its secrecy is unknown.
func secretPaths(node map[string]any, rules []ak.FieldRule, urlKeys []string, prefix string) ([]string, error) {
	if err := scalarCombinators(node, prefix); err != nil {
		return nil, err
	}
	props, _ := node["properties"].(map[string]any)
	var out []string
	for k, v := range props {
		i := slices.IndexFunc(rules, func(r ak.FieldRule) bool { return r.Name == k })
		if i < 0 {
			return nil, fmt.Errorf("%s/%s: no field rule", prefix, k)
		}
		r := rules[i]
		if r.Secret || r.WriteOnly || r.Masked || slices.ContainsFunc(urlKeys, func(u string) bool { return strings.EqualFold(u, k) }) {
			out = append(out, prefix+"/"+k)
			continue
		}
		child, _ := v.(map[string]any)
		paths, err := secretValuePaths(child, r.Fields, urlKeys, prefix+"/"+k)
		if err != nil {
			return nil, err
		}
		out = append(out, paths...)
	}
	return out, nil
}

// secretValuePaths walks the schema of one value: an object's properties, an
// array's items or a map's values.
func secretValuePaths(node map[string]any, fields []ak.FieldRule, urlKeys []string, prefix string) ([]string, error) {
	if node == nil {
		return nil, nil
	}
	if err := scalarCombinators(node, prefix); err != nil {
		return nil, err
	}
	if _, ok := node["properties"]; ok {
		return secretPaths(node, fields, urlKeys, prefix)
	}
	if items, ok := node["items"].(map[string]any); ok {
		return secretValuePaths(items, fields, urlKeys, prefix+"/*")
	}
	if values, ok := node["additionalProperties"].(map[string]any); ok {
		return secretValuePaths(values, fields, urlKeys, prefix+"/*")
	}
	return nil, nil
}

// scalarCombinators returns an error when a oneOf, anyOf or allOf branch of
// node has properties, items or additionalProperties: values below such a
// branch are not walked.
func scalarCombinators(node map[string]any, prefix string) error {
	for _, comb := range []string{"oneOf", "anyOf", "allOf"} {
		branches, _ := node[comb].([]any)
		for _, b := range branches {
			bm, _ := b.(map[string]any)
			for _, k := range []string{"properties", "items", "additionalProperties"} {
				if _, ok := bm[k]; ok {
					return fmt.Errorf("%s: %s branch has %s", prefix, comb, k)
				}
			}
		}
	}
	return nil
}

// sortedPaths sorts and de-duplicates paths; never nil.
func sortedPaths(paths []string) []string {
	slices.Sort(paths)
	return append([]string{}, slices.Compact(paths)...)
}
