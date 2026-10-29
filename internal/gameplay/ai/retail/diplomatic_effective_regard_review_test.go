package retail

import (
	"context"
	"errors"
	"testing"
)

func TestEffectiveRegardUnknownWarAndEstimatedCachedDesireAreExplicit(t *testing.T) {
	facts := effectiveRegardFacts(950)
	facts.War = nil
	for _, threshold := range []int64{100, 500, 900} {
		got, err := TestEffectiveRegard(context.Background(), threshold, facts)
		if err != nil || got.Known {
			t.Fatal("missing own war history silently treated as peace/war despite different branch outcomes")
		}
	}
	facts = effectiveRegardFacts(100)
	facts.War = nil
	got, err := TestEffectiveRegard(context.Background(), 500, facts)
	if err != nil || got != (DiplomaticDecision{Known: true}) {
		t.Fatal("both war/peace branches disallow neutral regard but uncertainty was invented")
	}
	got, err = TestEffectiveRegard(context.Background(), 100, facts)
	if err != nil || got != (DiplomaticDecision{Value: true, Known: true}) {
		t.Fatal("both war/peace branches allow unrestrained hot regard but uncertainty was invented")
	}
	facts.War = goalBool(false)
	facts.Peace = goalBool(true)
	facts.Ceasefire = goalBool(true)
	facts.DesireWar = DiplomaticDecision{Value: true, Known: true, Estimated: true}
	got, err = TestEffectiveRegard(context.Background(), 100, facts)
	if err != nil || got != (DiplomaticDecision{Value: true, Known: true, Estimated: true}) {
		t.Fatal("estimated cached own desire lost its dependency label")
	}
	got, err = TestEffectiveRegard(context.Background(), 500, facts)
	if err != nil || got != (DiplomaticDecision{Known: true}) {
		t.Fatal("irrelevant estimated cache contaminated neutral classification")
	}
}
func TestEffectiveRegardRejectsMalformedActorKnowledgeAndCancellation(t *testing.T) {
	for _, test := range []struct {
		threshold int64
		facts     EffectiveRegardFacts
	}{
		{-1, effectiveRegardFacts(500)}, {1001, effectiveRegardFacts(500)}, {500, effectiveRegardFacts(-1)}, {500, EffectiveRegardFacts{DesireWar: DiplomaticDecision{Value: true}}},
	} {
		if _, err := TestEffectiveRegard(context.Background(), test.threshold, test.facts); err == nil {
			t.Fatal("malformed own effective regard knowledge admitted")
		}
	}
	if _, err := TestEffectiveRegard(nil, 500, EffectiveRegardFacts{}); err == nil {
		t.Fatal("nil context admitted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := TestEffectiveRegard(ctx, 500, EffectiveRegardFacts{}); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled effective regard evaluation ran")
	}
}
