package ai

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// CTPGoal::FollowPathToTask performs only executable actors, even with MP left;
// GotoGoalTaskSolution success disables that source actor for the current pass.
func TestOwnedRallyInheritedExecutionFlagsSuppressPrimaryButNotReadyCounter(t *testing.T) {
	ctx := context.Background()
	state := ownedCarrierTaskState(t)
	state.Tiles = append(state.Tiles, engine.Tile{ID: "middle", X: 1, Terrain: engine.TerrainPlains, Open: true}, engine.Tile{ID: "rendezvous", X: 2, Terrain: engine.TerrainPlains, Open: true})
	for i := range state.Units {
		if state.Units[i].ArmyID == "flight" {
			state.Units[i].TileID = "rendezvous"
		}
	}
	in := ownedRallyPassInput(t, state)
	pass, err := BeginOwnedRallyPassWithExecution(ctx, in, "execution-pass", []string{"army:deck", "army:flight"}, "rendezvous", retail.GoalStrengthObservation{Known: true}, map[string]bool{"army:deck": false, "army:flight": true})
	if err != nil {
		t.Fatal(err)
	}
	step, err := NextOwnedRallyPassCommand(ctx, in, *pass, nil)
	if err != nil || step.Command == nil || step.Command.EntityID != "medium" || step.Next.Protocol.Pending == nil || step.Next.Protocol.Pending.Kind != retail.RallyMoveCounter {
		t.Fatalf("cached nonexecutable primary stole another movement despite MP: %+v/%v", step, err)
	}
	if !step.Next.Slots[0].Disabled || step.Next.Slots[1].Disabled || len(step.Next.Attempts) != 1 || step.Garrison.Update != nil {
		t.Fatal("native execution attempt/cache history incorrect")
	}
	work, err := PrepareOwnedRallyPassCheckpoint(ctx, in, step.Next)
	if err != nil {
		t.Fatal(err)
	}
	draft := in
	draft.Work = &work.Next
	restored, err := OwnedRallyPassFromWork(ctx, draft)
	if err != nil || restored == nil || !restored.Slots[0].Disabled || restored.Slots[1].Disabled {
		t.Fatal("execution flags lost across private work restart", err)
	}
}
func TestOwnedRallyDisabledBodyCannotDebitProposedGarrisonWithoutMovement(t *testing.T) {
	ctx := context.Background()
	in := ownGoalMovementFixture()
	in.Projection.Rules.Movement.Terrains = []rules.RuntimeTerrain{{ID: engine.TerrainPlains, Cost: 100, Domains: []string{engine.DomainLand}}}
	for i := range in.Projection.Tiles {
		in.Projection.Tiles[i].Terrain = engine.TerrainPlains
	}
	for i := range in.Projection.Units {
		in.Projection.Units[i].Movement = 100
	}
	other := in.Projection.Units[0]
	other.ID = "other"
	other.ArmyID = "other"
	other.TileID = "t3"
	in.Projection.Units = append(in.Projection.Units, other)
	pass, err := BeginOwnedRallyPassWithExecution(ctx, in, "disabled-garrison", []string{"army:stack", "army:other"}, "t3", retail.GoalStrengthObservation{Known: true}, map[string]bool{"army:stack": false, "army:other": true})
	if err != nil {
		t.Fatal(err)
	}
	step, err := NextOwnedRallyPassCommand(ctx, in, *pass, ownGoalGarrisonFixture(in))
	if err != nil || step.Command != nil || step.Garrison.Update != nil || step.Next == nil || len(step.Next.Attempts) != 1 {
		t.Fatalf("nonperforming source body debited a city/cache or lost native attempt %+v/%v", step, err)
	}
}
func TestOwnedRallyInheritedExecutionRequiresExactOwnCommitmentFlags(t *testing.T) {
	ctx := context.Background()
	in := ownedRallyPassInput(t, ownedCarrierTaskState(t))
	ids := []string{"army:deck", "army:flight"}
	for _, flags := range []map[string]bool{{"army:deck": true}, {"army:deck": true, "army:flight": true, "army:foreign": true}} {
		if _, err := BeginOwnedRallyPassWithExecution(ctx, in, "execution-pass", ids, "home", retail.GoalStrengthObservation{Known: true}, flags); err == nil {
			t.Fatal("missing/foreign source execution facts defaulted to ready")
		}
	}
}
