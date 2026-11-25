package engine

import "testing"

func TestRetirementKeepsOnlySurvivingPlanningWork(t *testing.T) {
	s := State{Phase: PhaseState{ActivePlayerOrder: []string{"a", "c"}}, Players: []Player{{ID: "a", Lifecycle: PlayerActive}, {ID: "b", Lifecycle: PlayerLeft}, {ID: "c", Lifecycle: PlayerActive}}, Policy: TurnPolicyState{Components: [][]string{{"a", "b", "c"}}, Wars: []TurnPolicyWar{{"a", "b"}, {"b", "c"}}, Queue: []TurnPolicyCommand{{ActorID: "b"}, {ActorID: "a", TargetPlayerID: "b"}, {ActorID: "c", CommandID: "keep"}}, EarlyEnds: []string{"a", "b", "c"}}}
	pruneRetiredPlanningWork(&s)
	if len(s.Policy.Components) != 0 || len(s.Policy.Wars) != 0 || len(s.Policy.EarlyEnds) != 2 || len(s.Policy.Queue) != 1 || s.Policy.Queue[0].CommandID != "keep" {
		t.Fatalf("bad survivor projection: %+v", s.Policy)
	}
}
