package handlers

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	ak "github.com/alkiranet/client-go/tenant"
	"github.com/alkiranet/mcp-alkira/internal/schemagen"
)

// maskedSecret is a secret input field that carries Masked.
type maskedSecret struct {
	path string
	rule ak.FieldRule // zero for a field below untyped JSON
	// kept reports that an update keeps the stored value of the field when
	// the patch leaves it out.
	kept bool
}

// validateInput checks raw, the input of a write, against rules before any
// request. A secret field that carries Masked, copied from tool output, would
// replace the real secret, so it is refused with the text advice gives.
// idMatched lists the arrays an update merges by element id.
func (p *WritePipeline) validateInput(rules []ak.FieldRule, raw []byte, mode schemagen.Mode, idMatched []string, advice func(maskedSecret) string) error {
	// Validate reports input that does not decode.
	v, _ := decodeNumbers(raw)
	var errs []error
	for _, m := range maskedSecrets(rules, v, idMatched, maskedSecret{kept: mode == schemagen.Patch}, "") {
		errs = append(errs, fmt.Errorf("%s is %s, the mask tool output shows, not a secret; %s", m.path, Masked, advice(m)))
	}
	if errs != nil {
		slices.SortFunc(errs, func(a, b error) int { return strings.Compare(a.Error(), b.Error()) })
		return errors.Join(errs...)
	}
	return p.schema.Validate(rules, raw, mode)
}

// maskedSecrets returns the secret fields of v that carry Masked: those whose
// value mask replaces in output. at is the position of v; array is its path
// with [] for each index, as idMatched spells it.
func maskedSecrets(rules []ak.FieldRule, v any, idMatched []string, at maskedSecret, array string) []maskedSecret {
	var found []maskedSecret
	switch t := v.(type) {
	case map[string]any:
		for k, e := range t {
			i := slices.IndexFunc(rules, func(r ak.FieldRule) bool { return r.Name == k })
			if i < 0 && rules != nil {
				continue // Validate refuses an unknown field.
			}
			f, sub := maskedSecret{path: k, kept: at.kept}, k
			if at.path != "" {
				f.path, sub = at.path+"."+k, array+"."+k
			}
			if i >= 0 {
				f.rule = rules[i]
			}
			secret, fields := secretField(rules, k)
			switch {
			case secret:
				if holdsMask(e) {
					found = append(found, f)
				}
			case fields != nil && isMap(rules[i].Type):
				// fields are those of each entry, and the entries are named by
				// the caller. A new entry has no stored value to keep.
				entries, _ := e.(map[string]any)
				for name, entry := range entries {
					found = append(found, maskedSecrets(fields, entry, idMatched, maskedSecret{path: f.path + "." + name}, sub+"."+name)...)
				}
			default:
				found = append(found, maskedSecrets(fields, e, idMatched, f, sub)...)
			}
		}
	case []any:
		for i, e := range t {
			m, _ := e.(map[string]any)
			el := maskedSecret{path: fmt.Sprintf("%s[%d]", at.path, i), kept: at.kept && m["id"] != nil && slices.Contains(idMatched, array)}
			found = append(found, maskedSecrets(rules, e, idMatched, el, array+"[]")...)
		}
	}
	return found
}

func isMap(t reflect.Type) bool {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t.Kind() == reflect.Map
}

// holdsMask reports whether v is Masked or a list or object that holds it.
// Output replaces a whole value, so only a string equal to Masked, apart from
// surrounding white space, is the mask; other text with asterisks is a secret.
func holdsMask(v any) bool {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t) == Masked
	case []any:
		return slices.ContainsFunc(t, holdsMask)
	case map[string]any:
		for _, e := range t {
			if holdsMask(e) {
				return true
			}
		}
	}
	return false
}

// familyMaskAdvice says what to send in place of the mask in the body of a
// create or the patch of an update.
func familyMaskAdvice(mode schemagen.Mode) func(maskedSecret) string {
	return func(m maskedSecret) string {
		refused := m.rule.Secret && !(m.rule.WriteOnly && mode == schemagen.Create)
		switch {
		case refused && m.kept:
			return "omit it to keep the stored value: this tool does not set it"
		case refused:
			return "omit it: this tool does not set it"
		case m.kept:
			return "omit it to keep the stored value, or send the real secret"
		case m.rule.Required:
			return "send the real secret"
		}
		return "send the real secret, or omit it"
	}
}
