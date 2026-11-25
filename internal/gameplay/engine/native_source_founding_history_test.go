package engine

import "testing"

func TestCompletedPassFindsOriginalFounderDeathAfterAnotherActorFounds(t *testing.T) {
	ref := NativeSourceCallbackReference{Actor: "a", PlayerRound: 2, ParticipantInvocation: 3, FrameGeneration: 10}
	pass := &NativeSourceMatchingPass{Digest: "first", Callback: ref, Founding: &NativeSourceMatchedFounding{ArmyID: "army", Payload: FoundCityPayload{UnitID: "unit"}, OrderConsumed: true, ClearConsumed: true}}
	end := ref
	end.FrameGeneration = 30
	death := ref
	death.Callback, death.SubjectID, death.FrameGeneration = NativeSourceCallbackKillFounder, "unit", 20
	w := &NativeSourceSchedulerWork{MatchingHistory: []*NativeSourceMatchingPass{pass}, AgentDeaths: []NativeSourceAgentDeath{{ArmyID: "army", UnitID: "unit", Callback: death}}}
	if got := historicalFoundingPass(w, end, pass.Digest); got != pass {
		t.Fatal("validated historical founder death ignored")
	}
	completion := &NativeSourceMatchingPass{Callback: end, Completion: &NativeSourceMatchingCompletion{FoundingDigest: pass.Digest}}
	if completedArmyWriter(w, completion) != nil {
		t.Fatal("a consumed founder is not a surviving mover")
	}
	pass.Paired = &NativeSourcePairedMatch{}
	pass.Move = &NativeSourceMatchedMove{Complete: true}
	if completedArmyWriter(w, completion) != pass {
		t.Fatal("the later completion lost its physical mover")
	}
	w.AgentDeaths[0].Callback.Actor = "b"
	if historicalFoundingPass(w, end, pass.Digest) != nil {
		t.Fatal("another actor's kill certified the old founding")
	}
}
