package retail

import (
	"context"
	"errors"
	"math"
	"reflect"
	"testing"
)

func TestRegardCategorySumIsOrderIndependentUnderSafeSaturation(t *testing.T) {
	state := DiplomaticRegardState{LastDecayRound: -1}
	state.Events[RegardMilitarySafety] = []DiplomaticRegardEvent{{Delta: 2000, Turn: 2, Duration: -1}, {Delta: -1500, Turn: 1, Duration: -1}}
	facts := DiplomaticRegardRecompute{Round: 2, Base: 500, EffectiveModifier: math.MaxInt32, Decays: regardDecays()}
	one, err := RecomputeDiplomaticRegard(context.Background(), state, facts)
	if err != nil || one.Total != 1000 || one.Effective != 1000 {
		t.Fatal("wide safe category sum/modified clamp changed")
	}
	state.Events[RegardMilitarySafety][0], state.Events[RegardMilitarySafety][1] = state.Events[RegardMilitarySafety][1], state.Events[RegardMilitarySafety][0]
	two, err := RecomputeDiplomaticRegard(context.Background(), state, facts)
	if err != nil || !reflect.DeepEqual(one, two) {
		t.Fatal("severity/order changed admitted regard totals/history")
	}
}
func TestRegardZeroDecayRemovalAndExplanationReset(t *testing.T) {
	state := DiplomaticRegardState{LastDecayRound: -1}
	state.Events[RegardGold] = []DiplomaticRegardEvent{{Delta: 1, Turn: 1, Duration: -1, Explanation: "transient"}}
	facts := DiplomaticRegardRecompute{Round: 2, Decay: true, Base: 500, Decays: regardDecays()}
	next, err := RecomputeDiplomaticRegard(context.Background(), state, facts)
	if err != nil || len(next.Events[RegardGold]) != 1 || next.Events[RegardGold][0].Delta != 0 || next.BestExplanation != "" {
		t.Fatal("source zero-after-decay chronology changed")
	}
	facts.Round = 3
	next, err = RecomputeDiplomaticRegard(context.Background(), next, facts)
	if err != nil || len(next.Events[RegardGold]) != 0 || next.BestExplanation != "" {
		t.Fatal("old zero event not removed on next decay")
	}
}
func TestRegardMissingInvalidDecayStaleRoundStorageAndCancellation(t *testing.T) {
	facts := DiplomaticRegardRecompute{Round: 3, Decay: true, Base: 500, Decays: regardDecays()}
	state := DiplomaticRegardState{LastDecayRound: -1}
	invalid := facts
	invalid.Decays[RegardScenario] = nil
	if _, err := RecomputeDiplomaticRegard(context.Background(), state, invalid); err == nil {
		t.Fatal("missing source decay pointer became zero")
	}
	invalid = facts
	invalid.Decays[RegardScenario] = &RegardDecay{Positive: math.NaN()}
	if _, err := RecomputeDiplomaticRegard(context.Background(), state, invalid); err == nil {
		t.Fatal("NaN coefficient admitted")
	}
	state.LastDecayRound = 4
	if _, err := RecomputeDiplomaticRegard(context.Background(), state, facts); err == nil {
		t.Fatal("stale decay round accepted")
	}
	state.LastDecayRound = -1
	state.Events[RegardGold] = make([]DiplomaticRegardEvent, MaxDiplomaticRegardEvents+1)
	if _, err := RecomputeDiplomaticRegard(context.Background(), state, facts); err == nil {
		t.Fatal("unbounded event history admitted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := RecomputeDiplomaticRegard(ctx, state, facts); !errors.Is(err, context.Canceled) {
		t.Fatal("pre-canceled regard recompute ignored")
	}
	if _, err := NewDiplomaticRegardEvent(math.MaxInt64, 1, -1, ""); err == nil {
		t.Fatal("overflowing LogRegardEvent round admitted")
	}
}
