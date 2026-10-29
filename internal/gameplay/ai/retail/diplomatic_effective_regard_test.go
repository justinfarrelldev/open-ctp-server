package retail

import (
	"context"
	"testing"
)

func effectiveRegardFacts(value int64) EffectiveRegardFacts {
	return EffectiveRegardFacts{Regard: &value, War: goalBool(false), Ceasefire: goalBool(false), Peace: goalBool(false), DesireWar: diplomaticKnown(false)}
}

// Diplomat::ComputeEffectiveRegard uses categories, not plain equality: neutral
// is any regard>300, allied/max any regard>=900, and actual war overrides all.
func TestEffectiveRegardSourceCategoryBoundariesAndWarOverride(t *testing.T) {
	for _, test := range []struct {
		threshold, regard int64
		want              bool
	}{
		{100, 100, true}, {100, 101, false}, {300, 300, true}, {300, 301, false}, {500, 300, false}, {500, 301, true}, {700, 699, false}, {700, 700, true}, {900, 899, false}, {900, 900, true}, {1000, 950, true},
	} {
		got, err := TestEffectiveRegard(context.Background(), test.threshold, effectiveRegardFacts(test.regard))
		if err != nil || !got.Known || got.Value != test.want {
			t.Fatalf("threshold%d regard%d=%+v %v", test.threshold, test.regard, got, err)
		}
	}
	for _, threshold := range []int64{0, 100, 300, 500, 700, 900, 1000} {
		facts := EffectiveRegardFacts{War: goalBool(true)}
		got, err := TestEffectiveRegard(context.Background(), threshold, facts)
		if err != nil || !got.Known || got.Value != (threshold < 500) {
			t.Fatalf("actual war threshold%d=%+v %v", threshold, got, err)
		}
	}
}
func TestEffectiveRegardTreatyAndCachedWarDesireGates(t *testing.T) {
	facts := effectiveRegardFacts(100)
	facts.Ceasefire = goalBool(true)
	got, err := TestEffectiveRegard(context.Background(), 100, facts)
	if err != nil || !got.Known || got.Value {
		t.Fatal("ceasefire ignored without own cached desire")
	}
	got, err = TestEffectiveRegard(context.Background(), 300, facts)
	if err != nil || !got.Known || !got.Value {
		t.Fatal("ceasefire incorrectly blocks cold-war category")
	}
	facts.Peace = goalBool(true)
	got, err = TestEffectiveRegard(context.Background(), 300, facts)
	if err != nil || !got.Known || got.Value {
		t.Fatal("peace ignored without own desire")
	}
	facts.DesireWar = diplomaticKnown(true)
	got, err = TestEffectiveRegard(context.Background(), 100, facts)
	if err != nil || !got.Known || !got.Value {
		t.Fatal("own desire did not lift hot treaty restraint")
	}
	facts.DesireWar = DiplomaticDecision{}
	got, err = TestEffectiveRegard(context.Background(), 100, facts)
	if err != nil || got.Known {
		t.Fatal("unknown desire invented under active restraint")
	}
	facts.Peace = goalBool(false)
	facts.Ceasefire = goalBool(false)
	got, err = TestEffectiveRegard(context.Background(), 100, facts)
	if err != nil || !got.Known || !got.Value {
		t.Fatal("irrelevant unknown desire blocked unrestrained source category")
	}
}
