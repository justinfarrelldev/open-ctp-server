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
