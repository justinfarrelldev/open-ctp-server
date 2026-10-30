package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func barbarianFixture(t *testing.T) (State, *rules.RuntimeRules) {
	t.Helper()
	state := runtimeStartedState(t)
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		t.Fatal(err)
	}
	profiles, err := rules.RetailRiskProfiles()
	if err != nil {
		t.Fatal(err)
	}
	risk := profiles[1]
	runtime.Risk = &risk
	runtime.Units = []rules.RuntimeUnitDefinition{{ID: "warrior", Domain: DomainLand, Attack: 10, Defense: 10, Strength: 1, Armor: 1, Firepower: 1, Health: 10, Movement: 100}}
	state.Tiles = nil
	for y := 0; y < 12; y++ {
		for x := 0; x < 12; x++ {
			state.Tiles = append(state.Tiles, Tile{ID: fmtTile(x, y), X: x, Y: y, Terrain: TerrainPlains, Open: true})
		}
	}
	state.Phase.Turn = 21
	state.Barbarians = &BarbarianState{PlayerID: "barbarian"}
	original := ctp2rng.New(1)
	state.RetailRNG = &original
	return state, runtime
}
func fmtTile(x, y int) string { return string(rune('a'+x)) + ":" + string(rune('a'+y)) }

func TestBarbarianSpawnSourceTurnBoundsCountAndNeutralVictoryExclusion(t *testing.T) {
	for _, tc := range []struct {
		turn  int
		spawn bool
	}{{20, false}, {21, true}, {350, true}, {351, false}} {
		state, runtime := barbarianFixture(t)
		state.Phase.Turn = tc.turn
		if got, err := addBarbarians(&state, fmtTile(6, 6), false, runtime); err != nil || got != tc.spawn {
			t.Fatalf("turn %d spawn=%v err=%v", tc.turn, got, err)
		}
		if tc.spawn {
			if len(state.Units) != 1 {
				t.Fatalf("original Next(max-1)+1 should spawn one, got %d", len(state.Units))
			}
			if state.Units[0].OwnerID != "barbarian" || state.Units[0].TypeID != "warrior" {
				t.Fatal("barbarian unit not server owned")
			}
			if got := activeNationIDs(state); len(got) != 2 {
				t.Fatalf("neutral barbarians counted as an empire: %v", got)
			}
		}
	}
}

func TestBarbarianRiskControlsHutIntervalsAndGoldAmounts(t *testing.T) {
	profiles, err := rules.RetailRiskProfiles()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range profiles {
		state, runtime := barbarianFixture(t)
		runtime.Risk = &p
		state.Tiles[0].Ruin = &Ruin{Profile: VillageRuinProfile, TypeRoll: p.HutBarbarian, ValueRoll: 9999}
		exploreRuin(&state, "player-a", state.Tiles[0].ID, runtime)
		want := p.MinGold + (p.MaxGold-p.MinGold)*9999/10000
		if state.Nations[0].Gold != want {
			t.Fatalf("%s gold=%d want %d", p.ID, state.Nations[0].Gold, want)
		}
	}
	state, runtime := barbarianFixture(t)
	center := fmtTile(6, 6)
	for i := range state.Tiles {
		if state.Tiles[i].ID == center {
			state.Tiles[i].Ruin = &Ruin{Profile: VillageRuinProfile, TypeRoll: 0, ValueRoll: 123}
		}
	}
	exploreRuin(&state, "player-a", center, runtime)
	if len(state.Units) < 1 {
		t.Fatal("barbarian hut did not spawn hostiles")
	}
}

func TestBarbarianUnitSelectionSafelyHandlesNoEligibleUnits(t *testing.T) {
	state, runtime := barbarianFixture(t)
	runtime.Units[0].Attack = 0
	if added, err := addBarbarians(&state, fmtTile(6, 6), true, runtime); err != nil || added {
		t.Fatal("spawned ineligible unit", err)
	}
	if len(state.Players) != 2 {
		t.Fatal("empty spawn created a neutral turn that cannot act")
	}
}
