package engine

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeSlaveRadiusState(t *testing.T) (State, *rules.RuntimeRules) {
	t.Helper()
	state, runtime := nativeEconomyState(t)
	for n := range runtime.Movement.Terrains {
		if runtime.Movement.Terrains[n].ID == "TERRAIN_PLAINS" {
			runtime.Movement.Terrains[n].Food = 1
			runtime.Movement.Terrains[n].Production = 1
			runtime.Movement.Terrains[n].Gold = 1
		}
	}
	runtime.NativeEconomy.Constants.BaseWages = 0
	runtime.NativeEconomy.Constants.UnitWages = 0
	runtime.NativeEconomy.Constants.BaseRations = 0
	runtime.NativeEconomy.Constants.UnitRations = 0
	raw, hash, err := rules.CanonicalRuntimeDefinitions(*runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	state.Cities[0].NativeEconomy.RulesHash = hash
	zero := 0
	state.Nations[0].SciencePercent = &zero
	state.Tiles = nil
	for y := -2; y <= 2; y++ {
		for x := -2; x <= 2; x++ {
			if x*x+y*y > 5 {
				continue
			}
			id := "cell-" + string(rune(x+3)) + string(rune(y+3))
			if x == 0 && y == 0 {
				id = "a"
			}
			state.Tiles = append(state.Tiles, Tile{ID: id, X: x, Y: y, Terrain: "TERRAIN_PLAINS", InfluenceCityID: "home", OwnerID: "player-a", Open: true})
		}
	}
	state.Cities[0].Population = 7
	state.Cities[0].Specialists = map[string]int{"POP_SLAVE": 2}
	return state, runtime
}

// AI-065 source: AdjustSizeIndices supplies WorkerCount only, whereas
// CollectResources uses WorkerCount+SlaveCount. Original workers5/slaves2 picks
// first ring, max terrain9 yet produces1+ceil(7/6*8)=11. Corrected total7 chooses
// six full workers/radius2 (food9) plus one of12 partial workers (food1)=10.
func TestNativeEconomySlavesSelectPhysicalWorkerRingsWithoutAmplification(t *testing.T) {
	state, _ := nativeSlaveRadiusState(t)
	inspector, err := NewNativeEconomicInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	result, err := inspector.collect(context.Background(), state.Cities[0], 5)
	if err != nil || result.Food != 10 || result.Production != 10 || result.Gold != 10 {
		t.Fatalf("corrected6full+1partial literal: %+v %v", result, err)
	}
	for slaves := 0; slaves <= 7; slaves++ {
		city := state.Cities[0]
		city.Specialists = map[string]int{"POP_SLAVE": slaves}
		result, err := inspector.collect(context.Background(), city, 7-slaves)
		if err != nil || result.Food != 10 {
			t.Fatalf("physical worker conservation slaves%d: %+v %v", slaves, result, err)
		}
	}
	city := state.Cities[0]
	city.Population = 50
	city.Specialists = map[string]int{"POP_SLAVE": 50}
	result, err = inspector.collect(context.Background(), city, 0)
	if err != nil || result.Food != 21 || result.Food > len(state.Tiles) {
		t.Fatalf("all-slave collection exceeds actual21 terrain output: %+v %v", result, err)
	}
}

func TestNativeEconomySlaveRingCorrectionOrdinaryBothControllersRestart(t *testing.T) {
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		t.Run(controller, func(t *testing.T) {
			state, _ := nativeSlaveRadiusState(t)
			for n := range state.Players {
				if state.Players[n].ID == "player-a" {
					state.Players[n].Controller = controller
				}
			}
			command := Command{SchemaVersion: CommandSchemaV1, ID: "native-slave-round", ActorPlayerID: "player-a", Type: CommandRoundComplete, Payload: []byte(`{}`)}
			next, _, _, err := Apply(state, command, state.Rules, fixtureSources())
			if err != nil {
				t.Fatal(err)
			}
			raw, err := CanonicalStateJSON(next)
			if err != nil {
				t.Fatal(err)
			}
			restored, err := DecodeCanonicalStateJSON(raw)
			if err != nil {
				t.Fatal(err)
			}
			city := restored.Cities[0]
			if city.Specialists["POP_SLAVE"] != 2 || city.NativeEconomy.GrossProduction != 10 || city.NativeEconomy.ProducedFood != 10 || city.Yields.Production != 10 || city.NativeEconomy.GrossGold != 10 {
				body, _ := json.Marshal(city)
				t.Fatalf("ordinary human/AI source-safe ring body/restart: %s", body)
			}
		})
	}
}
