package handlers

import (
	"strings"
	"testing"

	ak "github.com/alkiranet/client-go/tenant"
	"github.com/alkiranet/mcp-alkira/internal/schemagen"
)

type perSegment struct {
	Name  *string `json:"name,omitempty"`
	Token *string `json:"token,omitempty" ak:"masked"`
}

type segmented struct {
	SegmentOptions map[string]perSegment `json:"segmentOptions,omitempty"`
}

// The mask is refused in a secret field below a map, whose keys are names the
// caller chooses. No write type has such a field.
func TestValidateInput_MaskBelowMap(t *testing.T) {
	rules, err := ak.FieldRules[segmented]()
	if err != nil {
		t.Fatal(err)
	}
	p, err := NewWritePipeline()
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []schemagen.Mode{schemagen.Create, schemagen.Patch} {
		err := p.validateInput(rules, []byte(`{"segmentOptions":{"corp":{"token":"***"}}}`), mode, nil, familyMaskAdvice(mode))
		if err == nil || !strings.Contains(err.Error(), "segmentOptions.corp.token is ***") || strings.Contains(err.Error(), "keep the stored value") {
			t.Errorf("mode %d: %v", mode, err)
		}
		if err := p.validateInput(rules, []byte(`{"segmentOptions":{"corp":{"name":"***","token":"a***b"}}}`), mode, nil, familyMaskAdvice(mode)); err != nil {
			t.Errorf("mode %d: %v", mode, err)
		}
	}
}
