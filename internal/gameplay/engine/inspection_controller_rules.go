package engine

import (
	"bytes"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// ControllerRulesView holds immutable STATIC rule preparation only, not state,
// observations, actor identity, source references or permission to run a factory.
// Its borrowed rule graph is private and never exposed as a mutable pointer.
type ControllerRulesView struct {
	sourceVersion string
	native        *rules.RuntimeNativeController
}

func (v ControllerRulesView) SourceEventsVersion() string { return v.sourceVersion }

// NativeProgram retains the original lazy error boundary: callers may validate
// their current event/frontier reference BEFORE requesting static program data.
// OriginalAIProgram exposes only owned records/static effective values.
func (v ControllerRulesView) NativeProgram() (string, *rules.OriginalAIProgram, error) {
	if v.native == nil {
		return "", nil, nil
	}
	program, err := v.native.Program()
	return v.native.Version, program, err
}

// ControllerRules reuses this inspector's same-snapshot read-only static graph.
// It is deliberately not a world/revision cache or a body/graph admission result.
func (i *Inspector) ControllerRules() (ControllerRulesView, error) {
	if raw := bytes.TrimSpace(i.state.Rules.Definitions); len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return ControllerRulesView{}, nil
	}
	runtime := i.runtime
	pin := i.controllerPin
	if runtime == nil || pin == nil || pin.Version != i.state.Rules.Version || pin.ContentHash != i.state.Rules.ContentHash || !bytes.Equal(pin.Definitions, i.state.Rules.Definitions) {
		// Preserve the old adapter's current-byte strict parse for changed/uncaptured
		// pins and legacy placeholders; display's prepared graph is not authority.
		value, err := rules.CompileRuntime(i.state.Rules.Definitions, i.state.Rules.ContentHash)
		if err != nil {
			return ControllerRulesView{}, err
		}
		runtime = &value
	}
	return ControllerRulesView{sourceVersion: runtime.NativeSourceEventsVersion, native: runtime.NativeController}, nil
}

// SliderActionRules reads only the government expectations and slider elements
// used by the ordinary social-policy form, without lending the pinned graph.
func (i *Inspector) SliderActionRules(governmentID string) ([]rules.RuntimeGovernmentDefinition, *rules.RuntimeAI) {
	if i == nil || i.runtime == nil {
		return nil, nil
	}
	var governments []rules.RuntimeGovernmentDefinition
	if g, ok := i.runtime.Government(governmentID); ok {
		governments = []rules.RuntimeGovernmentDefinition{{ID: g.ID, WorkdayExpectation: g.WorkdayExpectation, WagesExpectation: g.WagesExpectation, RationsExpectation: g.RationsExpectation}}
	}
	if i.runtime.AI == nil {
		return governments, nil
	}
	ai := &rules.RuntimeAI{}
	for _, s := range i.runtime.AI.Strategies {
		ai.Strategies = append(ai.Strategies, rules.RuntimeAIStrategy{ID: s.ID, SliderElements: append([]rules.RuntimeAISliderElement(nil), s.SliderElements...)})
	}
	return governments, ai
}
