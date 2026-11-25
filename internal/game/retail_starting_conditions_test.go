package game

import (
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/world"
	"testing"
)

func TestRetailSingleHumanDifficultyAppliesOriginalStartingUnitsAndLocationCompensation(t *testing.T) {
	t.Setenv(retailRulesModeEnv, "retail")
	t.Setenv(retailGameDataEnv, startingAdvanceGameDataRoot(t))
	for i, id := range []string{"beginner", "easy", "medium", "hard", "very-hard", "impossible"} {
		pin, err := serverRuntimePinForSetupRules(fmt.Sprintf(`["difficulty:%s"]`, id))
		if err != nil {
			t.Fatal(err)
		}
		snapshot := startingAdvanceSnapshot()
		snapshot.GeneratorVersion = world.RetailSettingsGeneratorVersion
		state, err := initialGameplayState(snapshot, "sequential", pin, []GamePlayer{{AccountID: 7}, {AccountID: 8, Controller: engine.ControllerAI}})
		if err != nil {
			t.Fatal(err)
		}
		counts := map[string]int{}
		for _, u := range state.Units {
			counts[u.OwnerID]++
		}
		if counts["account-7"] != []int{2, 2, 2, 2, 2, 1}[i] || counts["account-8"] != []int{1, 2, 2, 2, 2, 2}[i] {
			t.Fatalf("%s starting units=%v", id, counts)
		}
	}
}

func TestRetailStartingScoreMatchesCellAndWorldSourceRules(t *testing.T) {
	snapshot := world.WorldSnapshot{Config: world.WorldConfig{MapShape: "earth"}}
	for y := 0; y < 5; y++ {
		for x := 0; x < 5; x++ {
			snapshot.Tiles = append(snapshot.Tiles, world.WorldTile{X: x, Y: y, Terrain: "plains"})
		}
	}
	runtime := rules.RuntimeRules{Movement: rules.RuntimeMovement{Terrains: []rules.RuntimeTerrain{{ID: "TERRAIN_PLAINS", StartScore: 80, RiverStartScore: 40}}}}
	spawn := world.PlayerSpawn{X: 2, Y: 2}
	if got := retailStartingLocationScore(snapshot, spawn, runtime); got != 320 {
		t.Fatalf("same-terrain cap score=%d want four*80", got)
	}
	snapshot.Tiles[12].River = true
	snapshot.Tiles[12].GoodID = "resource"
	if got := retailStartingLocationScore(snapshot, spawn, runtime); got != 520 {
		t.Fatalf("river/resource bypass score=%d want 320+80+40+80", got)
	}
}

func TestRetailMultiplayerAndExplicitSettlerOverridesPreserveNetworkCounts(t *testing.T) {
	t.Setenv(retailRulesModeEnv, "retail")
	t.Setenv(retailGameDataEnv, startingAdvanceGameDataRoot(t))
	pin, err := serverRuntimePinForSetupRules(`["difficulty:beginner"]`)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := startingAdvanceSnapshot()
	snapshot.GeneratorVersion = world.RetailSettingsGeneratorVersion
	for _, players := range [][]GamePlayer{{{AccountID: 7}, {AccountID: 8}}, {{AccountID: 7}, {AccountID: 8, Controller: engine.ControllerAI}}} {
		snapshot.Config.StartingSettlers = 3
		state, err := initialGameplayState(snapshot, "sequential", pin, players)
		if err != nil {
			t.Fatal(err)
		}
		if len(state.Units) != 6 {
			t.Fatal("explicit settler count was overridden by retail singleplayer conditions")
		}
	}
	snapshot.Config.StartingSettlers = 1
	state, err := initialGameplayState(snapshot, "sequential", pin, []GamePlayer{{AccountID: 7}, {AccountID: 8}})
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Units) != 2 {
		t.Fatal("multiplayer must use network settler counts")
	}
}

func TestNativeNoCheatStartingUnitsUseSharedLocationThresholdAndPinnedTerrainCap(t *testing.T) {
	players := []GamePlayer{{AccountID: 1, Controller: engine.ControllerAI}, {AccountID: 2, Controller: engine.ControllerHuman}}
	snapshot := world.WorldSnapshot{GeneratorVersion: world.RetailSettingsGeneratorVersion, Config: world.WorldConfig{MapShape: "flat", StartingSettlers: 1}}
	for y := 0; y < 5; y++ {
		for x := 0; x < 10; x++ {
			snapshot.Tiles = append(snapshot.Tiles, world.WorldTile{X: x, Y: y, Terrain: "plains"})
		}
	}
	snapshot.Spawns = []world.PlayerSpawn{{AccountID: 1, X: 2, Y: 2}, {AccountID: 2, X: 7, Y: 2}}
	snapshot.Tiles[27].River = true
	snapshot.Tiles[12].Terrain = "mountain" // projected movement "land" is not the source Cell Land bit
	runtime := rules.RuntimeRules{
		Family: "retail",
		Movement: rules.RuntimeMovement{Configured: true, SettlementScoreVersion: rules.CellSettlementScoreVersion,
			Terrains: []rules.RuntimeTerrain{{ID: "TERRAIN_MOUNTAIN", Domains: []string{"land"}, StartScore: 500}, {ID: "TERRAIN_PLAINS", Domains: []string{"land"}, StartScore: 80, RiverStartScore: 40}}},
		NativeConnectivity:     &rules.RuntimeNativeConnectivity{Version: rules.OriginalNativeConnectivityVersion, Terrains: []rules.NativeConnectivityTerrain{{ID: "TERRAIN_MOUNTAIN", Movement: rules.NativeMoveMountain}, {ID: "TERRAIN_PLAINS", Movement: rules.NativeMoveLand}}},
		NativeDifficultyPolicy: &rules.RuntimeNativeDifficultyPolicy{Version: rules.NativeNoCheatDifficultyVersion, MaxSameTiles: 2},
		StartingAdvances:       &rules.RuntimeStartingAdvances{DifficultyID: "medium", Difficulties: []rules.StartingAdvanceDifficulty{{ID: "medium", Effects: &rules.DifficultyEffects{ControllerPolicy: rules.ControllerNeutralDifficultyV1, AIStartingUnits: 11, ExtraSettlerThreshold: 200}}}},
	}
	for range players {
		counts, err := nativeStartingUnitCounts(snapshot, runtime, players)
		if err != nil || counts[1] != 2 || counts[2] != 1 {
			t.Fatalf("weak/strong start should grant 2/1 regardless of controller, got %v (%v)", counts, err)
		}
		players[0].Controller, players[1].Controller = players[1].Controller, players[0].Controller
	}
	runtime.DifficultyEffects().ExtraSettlerThreshold = 160
	if counts, err := nativeStartingUnitCounts(snapshot, runtime, players); err != nil || counts[1] != 1 || counts[2] != 1 {
		t.Fatalf("equal score must not grant a settler: %v (%v)", counts, err)
	}
	// Known overridden count does not need a compensation score. An unknown
	// score is otherwise an error, never a zero that grants a free settler.
	snapshot.Tiles[12].Terrain = "unknown"
	if counts, err := nativeStartingUnitCounts(snapshot, runtime, players); err == nil || counts != nil {
		t.Fatalf("unknown start terrain returned %v (%v)", counts, err)
	}
	snapshot.Config.StartingSettlers = 3
	if counts, err := nativeStartingUnitCounts(snapshot, runtime, players); err != nil || counts[1] != 3 || counts[2] != 3 {
		t.Fatalf("explicit starting count returned %v (%v)", counts, err)
	}
}
