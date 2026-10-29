package retail

import (
	"context"
	"testing"
)

func regardDecays() [RegardCategoryCount]*RegardDecay {
	var result [RegardCategoryCount]*RegardDecay
	for index := range result {
		result[index] = &RegardDecay{Positive: 0.8, Negative: 0.5}
	}
	return result
}
func TestSourceRegardDoubleDecayAndSameRoundRestartGuard(t *testing.T) {
	// Foreigner::RecomputeRegard compound-assignment truncates double products
	// toward zero; AI-027 additionally prevents duplicate same-round decay.
	state := DiplomaticRegardState{LastDecayRound: -1}
	state.Events[RegardScenario] = []DiplomaticRegardEvent{{Delta: 29, Turn: 2, Duration: -1, Explanation: "positive"}, {Delta: -29, Turn: 2, Duration: -1, Explanation: "negative"}}
	facts := DiplomaticRegardRecompute{Round: 3, Decay: true, Base: 500, Decays: regardDecays()}
	result, err := RecomputeDiplomaticRegard(context.Background(), state, facts)
	if err != nil {
		t.Fatal(err)
	}
	if result.Total != 509 || result.Public[RegardScenario] != 509 || result.Events[RegardScenario][0].Delta != 23 || result.Events[RegardScenario][1].Delta != -14 || result.BestExplanation != "positive" {
		t.Fatalf("double/truncation result=%+v", result)
	}
	repeated, err := RecomputeDiplomaticRegard(context.Background(), result, facts)
	if err != nil || repeated.Total != 509 || repeated.Events[RegardScenario][0].Delta != 23 {
		t.Fatal("retry/restart decayed one round twice")
	}
	facts.Round = 4
	next, err := RecomputeDiplomaticRegard(context.Background(), result, facts)
	if err != nil || next.Total != 511 {
		t.Fatal("next source decay did not produce18 and-7")
	}
	if state.Events[RegardScenario][0].Delta != 29 {
		t.Fatal("recompute mutated supplied history")
	}
}
func TestSourceRegardEventTurnProtectionFiniteExpiryAndNoDecayUpdate(t *testing.T) {
	event, err := NewDiplomaticRegardEvent(40000, 100, 1, "finite")
	if err != nil || event.Turn != 40001 {
		t.Fatal("source LogRegardEvent turn+1 protection narrowed")
	}
	state := DiplomaticRegardState{LastDecayRound: -1}
	state.Events[RegardDiplomacy] = []DiplomaticRegardEvent{event}
	for _, round := range []int64{40000, 40001, 40002, 40003} {
		result, err := RecomputeDiplomaticRegard(context.Background(), state, DiplomaticRegardRecompute{Round: round, Decay: true, Base: 500, Decays: regardDecays()})
		if err != nil {
			t.Fatal(err)
		}
		want := int64(600)
		if round == 40003 {
			want = 500
		}
		if result.Total != want {
			t.Fatalf("strict source expiry at%d=%d want%d", round, result.Total, want)
		}
	}
	result, err := RecomputeDiplomaticRegard(context.Background(), state, DiplomaticRegardRecompute{Round: 40003, Base: 500, Decays: regardDecays()})
	if err != nil || result.Total != 600 || result.LastDecayRound != -1 {
		t.Fatal("source UpdateRegard(-1) expired/decayed history")
	}
}
func TestSafeRegardSaturationExplanationOrderingAndTrust(t *testing.T) {
	state := DiplomaticRegardState{LastDecayRound: -1, BestExplanation: "stale"}
	state.Events[RegardScenario] = []DiplomaticRegardEvent{{Delta: 1000, Turn: 1, Duration: -1, Explanation: "severe"}}
	facts := DiplomaticRegardRecompute{Round: 1, Base: 500, Decays: regardDecays()}
	result, err := RecomputeDiplomaticRegard(context.Background(), state, facts)
	if err != nil || result.Total != 1500 || result.Effective != 1000 || result.Public[RegardScenario] != 1500 {
		t.Fatal("severe threshold event discarded instead of capped")
	}
	state.Events[RegardScenario] = []DiplomaticRegardEvent{{Delta: 100, Turn: 2, Duration: -1, Explanation: "small"}, {Delta: -300, Turn: 1, Duration: -1, Explanation: "large"}}
	facts.Round = 2
	result, err = RecomputeDiplomaticRegard(context.Background(), state, facts)
	if err != nil || result.BestExplanation != "large" || result.Events[RegardScenario][0].Explanation != "large" {
		t.Fatal("absolute-influence ordering lost")
	}
	state.Events[RegardScenario] = nil
	result, err = RecomputeDiplomaticRegard(context.Background(), state, facts)
	if err != nil || result.BestExplanation != "" {
		t.Fatal("empty regard history retained/dereferenced stale explanation")
	}
	for _, test := range []struct{ value, delta, want int64 }{{50, -100, 0}, {990, 20, 1000}, {500, -100, 400}} {
		next, err := ApplyDiplomaticTrustChange(test.value, test.delta)
		if err != nil || next != test.want {
			t.Fatal("source negative-trust bug retained")
		}
	}
	if BaseDiplomaticRegard(DiplomaticTreaties{Alliance: true, Peace: true}) != 900 || BaseDiplomaticRegard(DiplomaticTreaties{TradePact: true}) != 700 || BaseDiplomaticRegard(DiplomaticTreaties{}) != 300 || BaseDiplomaticRegard(DiplomaticTreaties{Peace: true}) != 500 {
		t.Fatal("base treaty priority changed")
	}
}
