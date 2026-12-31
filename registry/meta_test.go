package registry

import (
	"strings"
	"testing"

	"github.com/alkiranet/mcp-alkira/handlers"
)

func TestFamilies_EffectsDeclaredExactlyForUnprovisioned(t *testing.T) {
	for _, f := range writeFamilies {
		if f.Descriptor.Provisionable != f.effects.IsZero() {
			t.Errorf("write family %s: Provisionable %v but Effects %+v", f.Name, f.Descriptor.Provisionable, f.effects)
		}
	}
}

// The declared effect must say what the write result already tells the model.
// billing_tag and connector_ipsec_tunnel_profile have no AtOnce sentence, so
// their effect is checked only to be a valid unprovisioned one.
func TestFamilies_EffectsMatchResultText(t *testing.T) {
	for _, f := range writeFamilies {
		if f.Descriptor.Provisionable {
			continue
		}
		for _, verb := range []string{"create", "update", "delete"} {
			eff := f.effects.Of(verb)
			if eff != handlers.EffectLive && eff != handlers.EffectInternal {
				t.Errorf("%s_%s: effect %q", f.Name, verb, eff)
				continue
			}
			if f.atOnce == nil {
				if eff != handlers.EffectInternal {
					t.Errorf("%s_%s: %q declared but the family has no result sentence", f.Name, verb, eff)
				}
				continue
			}
			text := f.atOnce(verb)
			switch eff {
			case handlers.EffectLive:
				if !strings.Contains(text, "took effect in") {
					t.Errorf("%s_%s: live, result says %q", f.Name, verb, text)
				}
			case handlers.EffectInternal:
				if !strings.HasPrefix(text, "It was applied at once inside Alkira") {
					t.Errorf("%s_%s: internal, result says %q", f.Name, verb, text)
				}
			}
		}
	}
}

func TestFamilies_OnlyLumenGatewayBillable(t *testing.T) {
	for _, f := range writeFamilies {
		if f.billable != (f.Name == "lumen_intelligent_gateway") {
			t.Errorf("%s: billable %v", f.Name, f.billable)
		}
	}
}

func TestEffects_Of(t *testing.T) {
	e := handlers.Effects{Create: handlers.EffectLive, Update: handlers.EffectInternal, Delete: handlers.EffectStaged}
	for verb, want := range map[string]handlers.Effect{"create": handlers.EffectLive, "update": handlers.EffectInternal, "delete": handlers.EffectStaged, "get": ""} {
		if got := e.Of(verb); got != want {
			t.Errorf("Of(%q) = %q, want %q", verb, got, want)
		}
	}
	if e.IsZero() || !(handlers.Effects{}).IsZero() {
		t.Error("IsZero wrong")
	}
}
