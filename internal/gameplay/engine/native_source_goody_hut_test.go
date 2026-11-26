package engine

import (
	"context"
	"os"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

func TestNativeSourceBeginSchedulerEvaluatesObservedGoodyHut(t *testing.T) {
	path := os.Getenv("CTP_NATIVE_GOODY_HUT_STATE")
	if path == "" {
		t.Skip("requires the generated three-country BeginScheduler checkpoint")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	state, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		t.Fatal(err)
	}
	const actor = "account-8"
	player, _ := playerByIDValue(state, actor)
	slot := state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex]
	if state.Phase.Turn != 1 || state.Revision != 6 || len(slot.NewGoals) != 67 {
		t.Fatal("not the original frontier")
	}
	s := nativeSourceResolutionSession{ctx: context.Background(), state: &state, runtime: runtime, actor: actor, processing: true, purpose: nativeParticipantReadPlan}
	if err := s.runUnrankedSchedulerPrimary(); err != nil {
		t.Fatal(err)
	}
	slot = state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex]
	for _, goal := range slot.Goals {
		if goal.TypeID != "GOAL_GOODY_HUT" {
			continue
		}
		e := goal.Evaluation
		if goal.X != 12 || goal.Y != 22 || e == nil || e.Hut == nil || e.Needed != nil || e.RawPriority != nil || e.Hut.NeededWitness != (retail.Strength{Agents: 1}) {
			t.Fatalf("wrong or falsely exact hut evaluation: %+v", e)
		}
		if err := validateNativeSourceSchedulerState(state, runtime); err != nil {
			t.Fatal(err)
		}
		if len(slot.Work.Squads) != 2 {
			t.Fatal("expected both actual settler squads")
		}
		for _, squad := range slot.Work.Squads {
			if squad.Agents[0].Class&retail.ClassExplore == 0 {
				t.Fatal("source settler lost CanExplore")
			}
			step, known, err := nativeSourceHutStep(s.ctx, state, actor, goal, squad.ID, runtime)
			if err != nil || !known || step.ID != "tile-12-22" {
				t.Fatalf("observed direct hut step: %q %t %v", step.ID, known, err)
			}
		}
		e.Hut.Priority++
		if err := validateNativeSourceSchedulerState(state, runtime); err == nil {
			t.Fatal("tampered hut decision passed replay")
		}
		return
	}
	t.Fatal("Begin did not retain an evaluated Goody Hut")
}

func TestNativeSourceHutSiteAfterTerritoryClaim(t *testing.T) {
	state := sourceEnvironmentGetterFixture(t)
	r := mustNativeRuntime(t, state)
	actor := state.Players[0].ID
	tile := state.Tiles[0]
	tile.Ruin = &Ruin{}
	state.Fog = []FogObservation{{PlayerID: actor, TileID: tile.ID}}
	for _, tc := range []struct {
		owner string
		want  bool
	}{{"", true}, {actor, true}, {"other", false}} {
		tile.OwnerID = tc.owner
		got, err := nativeSourceHutSite(state, actor, tile, r)
		if err != nil || got != tc.want {
			t.Errorf("hut with owner %q: got %v, %v; want %v", tc.owner, got, err, tc.want)
		}
	}
}
