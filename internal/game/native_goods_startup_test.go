package game

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
	"github.com/justinfarrelldev/open-ctp-server/internal/world"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// Actual generated world assembly must capture the source goods array BEFORE
// any source0/player/unit constructors. This must not consume an extra RNG draw.
func TestNativeGoodsActualFourModeStartupUsesFreshWorldValues(t *testing.T) {
	pin := actualNativeStartupPin(t)
	originalPin := pin
	rt, err := rules.CompileRuntime(pin.Definitions, pin.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	directory := filepath.Join(os.Getenv("CTP_ORIGINAL_AI_INSTALLATION"), "ctp2_data/default/gamedata")
	goods, err := os.ReadFile(filepath.Join(directory, "goods.txt"))
	if err != nil {
		t.Fatal(err)
	}
	constants, err := os.ReadFile(filepath.Join(directory, "Const.txt"))
	if err != nil {
		t.Fatal(err)
	}
	rt.NativeGoods, err = rules.CompileNativeGoods(goods, constants)
	if err != nil {
		t.Fatal(err)
	}
	pin.Definitions, pin.ContentHash, err = rules.CanonicalRuntimeDefinitions(rt)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := startingAdvanceSnapshot()
	snapshot.GameID = 771
	snapshot.Config.MapShape = topology.Flat
	snapshot.Tiles = nil
	for x := 0; x <= 10; x++ {
		good := ""
		if x < 3 {
			good = "TERRAIN_PLAINS_GOOD_ONE"
		}
		snapshot.Tiles = append(snapshot.Tiles, world.WorldTile{X: x, Terrain: "plains", GoodID: good})
	}
	random := ctp2rng.New(123)
	snapshot.Turn.OriginalRNG = &random
	players := []GamePlayer{{AccountID: 7, Country: "Romans", Controller: engine.ControllerHuman}, {AccountID: 8, Country: "Greeks", Controller: engine.ControllerAI}}
	options := NativeConstructionOptions{NeutralPlayerID: "account-900", Genders: map[int64]string{7: rules.NativeGenderFemale, 8: rules.NativeGenderMale}}
	baseline, err := initialGameplayStateWithNativeSetup(context.Background(), snapshot, turns.ModeSequential, originalPin, players, options)
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{turns.ModeSequential, turns.ModeLongTurn, turns.ModeSimultaneous, turns.ModeHybrid} {
		state, err := initialGameplayStateWithNativeSetup(context.Background(), snapshot, mode, pin, players, options)
		if err != nil {
			t.Fatal(mode, err)
		}
		if !reflect.DeepEqual(state.RetailRNG, baseline.RetailRNG) {
			t.Fatal("world value capture changed actual global RNG", mode)
		}
		if state.NativeGoodValues == nil {
			t.Fatal("real startup omitted goods values", mode)
		}
		value, err := engine.SourceGoodValue(state, "TERRAIN_PLAINS_GOOD_ONE")
		if err != nil || value != .01 {
			t.Fatal(mode, value, err)
		}
		raw, err := engine.CanonicalStateJSON(state)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := engine.DecodeCanonicalStateJSON(raw); err != nil {
			t.Fatal("source world startup restart", err)
		}
	}
}
