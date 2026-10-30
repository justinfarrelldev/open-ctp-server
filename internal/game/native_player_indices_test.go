package game

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/world"
)

func TestInitialGameplayNativePlayerIndicesUseActualConstructorAllocationNotPalette(t *testing.T) {
	snapshot := world.WorldSnapshot{Config: world.WorldConfig{StartingSettlers: 1}, Tiles: []world.WorldTile{{X: 0, Y: 0, Terrain: "plains"}, {X: 1, Y: 0, Terrain: "forest"}}, Spawns: []world.PlayerSpawn{{AccountID: 7, X: 0, Y: 0}, {AccountID: 9, X: 1, Y: 0}}}
	pin, err := serverRuntimePin()
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := rules.CompileRuntime(pin.Definitions, pin.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	runtime.PlayerIndexVersion = rules.OriginalPlayerIndexVersion
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	pin.Definitions = raw
	pin.ContentHash = hash
	state, err := initialGameplayState(snapshot, "sequential", pin, []GamePlayer{{AccountID: 9}, {AccountID: 7}})
	if err != nil {
		t.Fatal(err)
	}
	for _, player := range state.Players {
		want := 1
		if player.ID == "account-9" {
			want = 2
		}
		if player.NativeIndex == nil || *player.NativeIndex != want || player.ColorIndex == nil || *player.NativeIndex == *player.ColorIndex {
			t.Fatal("native source constructor slot missing/conflated with palette", player)
		}
	}
	saved, _ := engine.CanonicalStateJSON(state)
	loaded, err := engine.DecodeCanonicalStateJSON(saved)
	if err != nil {
		t.Fatal(err)
	}
	for _, player := range loaded.Players {
		if player.NativeIndex == nil {
			t.Fatal("actual new-game source identity not durable")
		}
	}
	// Old pins keep unknown identity even when the constructor knows participants.
	runtime.PlayerIndexVersion = ""
	raw, hash, err = rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	pin.Definitions = raw
	pin.ContentHash = hash
	legacy, err := initialGameplayState(snapshot, "sequential", pin, []GamePlayer{{AccountID: 7}, {AccountID: 9}})
	if err != nil {
		t.Fatal(err)
	}
	for _, player := range legacy.Players {
		if player.NativeIndex != nil {
			t.Fatal("old new-game pin silently acquired native identity")
		}
	}
}
