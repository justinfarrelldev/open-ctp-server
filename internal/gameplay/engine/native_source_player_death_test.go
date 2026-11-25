package engine

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeSourceRemoveDeadPlayersAfterLastCityCapture(t *testing.T) {
	for _, tc := range []struct {
		name     string
		actors   []string
		wantNext string
	}{
		{"remaining peer", []string{"planner", "defeated", "peer"}, "peer"},
		{"conquest", []string{"planner", "defeated"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := nativeSourcePlanningFixture(t, tc.actors, true, func(r *rules.RuntimeRules) {
				r.DifficultyEffects().Score = &rules.DifficultyScoreFactors{OpponentsConquered: 100}
				r.ManagementTimingVersion = rules.OriginalManagementTimingVersion
				queue, err := rules.CompileProductionQueuePolicy([]byte("CHANGE_CURRENTLY_BUILDING_ITEM_PENALTY 25"))
				if err != nil {
					t.Fatal(err)
				}
				r.ProductionQueuePolicy = queue
				r.Victory = []rules.RuntimeVictory{{ID: "bloodlust_conquest"}}
			})
			state.Phase.Mode = turns.ModeSequential
			runtime := mustNativeBirthRuntime(t, state)
			state.Cities = []City{{ID: "last-city", OwnerID: "defeated", FounderID: "defeated", TileID: "t1", Population: 1}}
			if err := initializeNativeCityEconomy(&state, "last-city", runtime); err != nil {
				t.Fatal(err)
			}
			if n := nationForID(&state, "nation-defeated"); n.MaxCityCount == 0 {
				t.Fatal("city insertion missing")
			}
			if id, err := captureCityAtContext(context.Background(), &state, "planner", "t1", runtime); err != nil || id != "last-city" {
				t.Fatalf("capture = %q, %v", id, err)
			}
			next, events, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ActorPlayerID: "planner", ID: "pass", Type: CommandPass}, state.Rules, fixtureSources())
			if err != nil {
				t.Fatal(err)
			}
			dead, _ := playerByIDValue(next, "defeated")
			if dead.Lifecycle != PlayerLeft || containsString(next.Phase.ActivePlayerOrder, dead.ID) {
				t.Fatalf("eliminated player was not retired: %+v, %+v", dead, next.Phase)
			}
			if tc.wantNext != "" {
				if next.Terminal.Ended || len(events) != 1 || events[0].Type != EventNativeActorEnded || next.NativeSourceTurn.Events.SelectedActor != tc.wantNext || next.AsTurnPolicyState().ActivePlayer() != tc.wantNext {
					t.Fatalf("did not skip retired slot: %+v, %+v", next.Terminal, next.NativeSourceTurn.Events)
				}
			} else if next.Terminal != (TerminalState{Ended: true, Reason: "bloodlust_conquest", WinningPlayerID: "planner"}) || len(events) != 1 || events[0].Type != EventTerminal || len(next.NativeSourceTurn.Events.Queue) != 0 || !next.Phase.ResolutionLocked || next.Policy.Deadline != nil || len(next.AIControl.Players) != 0 {
				t.Fatalf("conquest not finalized canonically: %+v, %+v", next.Terminal, events)
			}
			raw, err := CanonicalStateJSON(next)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := DecodeCanonicalStateJSON(raw); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestStartDeathRemovesPoolHandlesNotCompletedRoads(t *testing.T) {
	s := fixtureState()
	s.Overlays = []TileOverlay{{ID: "road", Kind: "improvement", OwnerID: "lost", NativeWork: &NativeTerrainWorkState{Started: true}}, {ID: "work", Kind: "improvement", OwnerID: "lost", Remaining: 1, NativeWork: &NativeTerrainWorkState{Pending: true}}, {ID: "other", Kind: "improvement", OwnerID: "survivor", Remaining: 1}}
	if err := removeDeadPlayerTerrainWork(&s, "lost"); err != nil {
		t.Fatal(err)
	}
	if len(s.Overlays) != 2 || s.Overlays[0].ID != "road" || s.Overlays[1].ID != "other" {
		t.Fatal("StartDeath removed completed or foreign infrastructure", s.Overlays)
	}
}
