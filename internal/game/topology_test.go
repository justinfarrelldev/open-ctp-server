package game

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/auth"
	"github.com/justinfarrelldev/open-ctp-server/internal/world"
)

func TestHostMapShape(t *testing.T) {
	game := &Game{ID: 9, Style: "sequential", RulesJSON: "[]", ExclusionsJSON: "{}", StartingSettlers: 1, StartingGold: 100}
	input, err := NormalizeWorldGenerationInput(game, []GamePlayer{{AccountID: 1}, {AccountID: 2}}, 42)
	if err != nil {
		t.Fatal(err)
	}
	if input.HostParams.MapShape != "earth" {
		t.Fatalf("default %q", input.HostParams.MapShape)
	}
	for _, shape := range []string{"earth", "donut", "flat"} {
		record, err := resolveCreateGameRecord(CreateGameArgs{MapShape: &shape}, &auth.Session{})
		if err != nil || record.MapShape != shape {
			t.Fatalf("create shape: %+v %v", record, err)
		}
		_, params, err := buildGamePatchUpdate(gamePatch{MapShape: &shape})
		if err != nil || len(params) != 1 || params[0] != shape {
			t.Fatalf("patch %v %v", params, err)
		}
		game.MapShape = shape
		input, err = NormalizeWorldGenerationInput(game, []GamePlayer{{AccountID: 1}, {AccountID: 2}}, 42)
		if err != nil {
			t.Fatal(err)
		}
		snapshot, _, err := world.GenerateWorld(input)
		if err != nil {
			t.Fatal(err)
		}
		if snapshot.Config.MapShape != shape {
			t.Fatalf("shape lost: %+v", snapshot.Config)
		}
		pin, err := serverRuntimePin()
		if err != nil {
			t.Fatal(err)
		}
		state, err := initialGameplayState(snapshot, "sequential", pin, []GamePlayer{{AccountID: 1}, {AccountID: 2}})
		if err != nil {
			t.Fatal(err)
		}
		if state.Topology == nil || state.Topology.Shape != shape || state.Topology.Width != 24 || state.Topology.Height != 16 {
			t.Fatalf("handoff lost geometry: %+v", state.Topology)
		}
	}
	game.MapShape = "earth-map"
	if _, err = NormalizeWorldGenerationInput(game, []GamePlayer{{AccountID: 1}, {AccountID: 2}}, 42); err == nil {
		t.Fatal("invalid shape accepted")
	}
}
