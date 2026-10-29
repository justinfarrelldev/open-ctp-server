package ai

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

// Source scheduler squads are NOT canonical gameplay armies: a rally can keep
// multiple army agents in one scheduler squad. Preserve that admitted grouping,
// drop dead missing agents, append new agents and reset execution only at the
// declared source reset boundary, not at every same-turn reconciliation.
func TestOwnedSquadObservationPreservesGroupingOrderAndExplicitExecutionReset(t *testing.T) {
	input := ownArmyFixture()
	input.Units[0].ArmyID = ""
	input.Units[1].ArmyID = ""
	c := input.Units[0]
	c.ID = "c"
	input.Units = append(input.Units, c)
	snapshot, err := ObserveOwnedArmies(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	prior := []retail.AllocationSquad{{ID: "joined", Agents: []retail.AllocationAgent{{ID: "unit:b", Executable: false}, {ID: "unit:a", Executable: true}}}, {ID: "dead", Agents: []retail.AllocationAgent{{ID: "unit:gone"}}}}
	current, err := ObserveOwnedSquads(context.Background(), snapshot, prior, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(current) != 2 || current[0].ID != "joined" || current[0].Agents[0].ID != "unit:b" || current[0].Agents[0].Executable || current[0].Agents[1].ID != "unit:a" || !current[0].Agents[1].Executable || current[1].ID != "squad:unit:c" || current[0].Agents[0].Strength.Attack != 12 {
		t.Fatalf("source own scheduler grouping=%+v", current)
	}
	current, err = ObserveOwnedSquads(context.Background(), snapshot, prior, true)
	if err != nil || !current[0].Agents[0].Executable {
		t.Fatal("source Reset_Squad_Execution did not enable retained own agent")
	}
	if prior[0].Agents[0].Executable {
		t.Fatal("observer reset mutated prior private squad memory")
	}
}
func TestOwnedSquadObservationRejectsForgedTopLevelCount(t *testing.T) {
	snapshot, err := ObserveOwnedArmies(context.Background(), ownArmyFixture())
	if err != nil {
		t.Fatal(err)
	}
	snapshot.Agents[0].Agent.Strength.Agents = 99
	if _, err := ObserveOwnedSquads(context.Background(), snapshot, nil, true); err == nil {
		t.Fatal("scheduler adapter accepted a top-level agent count inconsistent with owned members")
	}
}

func TestOwnedSquadObservationRejectsDuplicateReferencesAndAmbiguousIDs(t *testing.T) {
	snapshot, err := ObserveOwnedArmies(context.Background(), ownArmyFixture())
	if err != nil {
		t.Fatal(err)
	}
	for _, prior := range [][]retail.AllocationSquad{
		{{ID: "one", Agents: []retail.AllocationAgent{{ID: "army:stack"}}}, {ID: "two", Agents: []retail.AllocationAgent{{ID: "army:stack"}}}},
		{{ID: "same"}, {ID: "same"}}, {{ID: ""}},
	} {
		if _, err := ObserveOwnedSquads(context.Background(), snapshot, prior, false); err == nil {
			t.Fatal("malformed private grouping admitted")
		}
	}
}
