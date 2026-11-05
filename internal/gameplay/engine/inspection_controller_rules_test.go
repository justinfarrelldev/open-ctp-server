package engine

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

type controllerRuleMutationContext struct {
	context.Context
	calls  int
	mutate func()
}

func (c *controllerRuleMutationContext) Err() error {
	c.calls++
	if c.calls == 2 {
		c.mutate()
	}
	return nil
}
func TestControllerRulePreparationRechecksBorrowedPinAfterContextCallback(t *testing.T) {
	imported, err := rules.ServerOwnedSyntheticRuleset()
	if err != nil {
		t.Fatal(err)
	}
	s := fixtureState()
	s.Rules = RulesPin{Version: imported.CompatibilityVersion, ContentHash: imported.ContentHash, Definitions: append([]byte(nil), imported.CanonicalJSON...)}
	ctx := &controllerRuleMutationContext{Context: context.Background(), mutate: func() { s.Rules.Definitions[0] = '!' }}
	inspector, err := NewInspectorContextWithControllerRules(ctx, s)
	if err != nil {
		t.Fatal(err)
	}
	if inspector.controllerPin == nil || inspector.controllerPin.Definitions[0] == '!' {
		t.Fatal("prepared key borrowed caller bytes")
	}
	_, want := rules.CompileRuntime(s.Rules.Definitions, s.Rules.ContentHash)
	_, got := inspector.ControllerRules()
	if want == nil || got == nil || want.Error() != got.Error() {
		t.Fatal("stale prepared rule graph reused after context mutation", want, got)
	}
}
func TestControllerRulePreparationSyntheticAndUncapturedFallback(t *testing.T) {
	imported, err := rules.ServerOwnedSyntheticRuleset()
	if err != nil {
		t.Fatal(err)
	}
	s := fixtureState()
	s.Rules = RulesPin{Version: imported.CompatibilityVersion, ContentHash: imported.ContentHash, Definitions: imported.CanonicalJSON}
	for _, capture := range []bool{false, true} {
		var i *Inspector
		if capture {
			i, err = NewInspectorContextWithControllerRules(context.Background(), s)
		} else {
			i, err = NewInspectorContext(context.Background(), s)
		}
		if err != nil {
			t.Fatal(err)
		}
		v, err := i.ControllerRules()
		if err != nil || v.SourceEventsVersion() != "" {
			t.Fatal("synthetic static metadata changed", err)
		}
		version, p, err := v.NativeProgram()
		if err != nil || p != nil || version != "" {
			t.Fatal("native source invented", err)
		}
	}
}
