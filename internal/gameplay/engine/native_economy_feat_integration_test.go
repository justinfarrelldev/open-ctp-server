package engine

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Happy::CalcHappiness adds Player::GetTimedHappiness before martial law and
// CalcFeats exactly once after entertainers/buildings/wonders (Happy.cpp710,
// CalcFeats968). A feat is not ALSO timed assassination/player happiness.
func TestNativeEconomyFeatHappinessIsNotAlsoTimedHappiness(t *testing.T) {
	state, runtime := nativeEconomyState(t)
	feat := rules.RuntimeFeatDefinition{ID: "FEAT_NATIVE_HAPPINESS_LITERAL", Duration: 5, Effects: []rules.RuntimeStarterEffect{{Kind: EffectHappiness, Value: 3}}}
	runtime.Feats = append(runtime.Feats, feat)
	raw, hash, err := rules.CanonicalRuntimeDefinitions(*runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	state.Cities[0].NativeEconomy.RulesHash = hash
	if !applyRuntimeFeat(&state, &state.Nations[0], feat) {
		t.Fatal("actual feat application failed")
	}
	inspector, err := NewNativeEconomicInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	result, err := inspector.City(context.Background(), "home", "player-a", nil, nil)
	if err != nil || result == nil || !result.HappinessKnown || result.Happiness != 78 {
		t.Fatalf("source base75 + feat3 must be78, not81: %+v err=%v", result, err)
	}
	next, err := RecalculateRound(state)
	if err != nil {
		t.Fatal(err)
	}
	if got := next.Cities[0].NativeEconomy.Happiness; got != 78 {
		t.Fatalf("actual ordinary city callback double-counted feat: %v", got)
	}
	stored, err := CanonicalStateJSON(next)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeCanonicalStateJSON(stored)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Cities[0].NativeEconomy.Happiness != 78 {
		t.Fatal("restart lost actual single feat contribution")
	}
}
