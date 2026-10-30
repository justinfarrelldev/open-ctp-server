package ai

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func actualNativeCityPage(input ControllerInput, from CityHistoryCursor, events []engine.Event) CityHistoryPage {
	page := settlementPage(input, from, CityHistoryCursor{Sequence: input.EventSequence, ActorOrdinal: -1}, true)
	for _, event := range events {
		if event.AIObservations == nil {
			continue
		}
		ordinal := 0
		for _, fact := range event.AIObservations.Cities {
			if fact.PlayerID != input.Projection.ViewerPlayerID {
				continue
			}
			fact.Ordinal = ordinal
			ordinal++
			page.Cities = append(page.Cities, CityHistoryEntry{Sequence: event.Sequence, Revision: input.Projection.Revision, Observation: fact})
		}
	}
	return page
}
func nativeOrderedCitiesFixture(t *testing.T, options ...func(*rules.RuntimeRules)) (engine.State, SettlementEventMemory) {
	t.Helper()
	ctx := context.Background()
	state, _ := ownedGovernorBuildFixture(t)
	var runtime rules.RuntimeRules
	if err := json.Unmarshal(state.Rules.Definitions, &runtime); err != nil {
		t.Fatal(err)
	}
	runtime.Starter.Domain = engine.DomainLand
	runtime.Units[0].Domain = engine.DomainLand
	runtime.Units[0].Movement = 100
	runtime.Units[0].Effects = []rules.RuntimeStarterEffect{{Kind: engine.EffectSettler, Value: 1}}
	runtime.Movement.Terrains[0].Domains = append(runtime.Movement.Terrains[0].Domains, engine.DomainLand)
	runtime.Movement.Terrains[0].CityStartScore = 7
	runtime.Movement.SettlementScoreVersion = rules.CellSettlementScoreVersion
	runtime.CityTerritory = &rules.RuntimeCityTerritory{Version: rules.CityTerritoryVersion, BorderIntRadius: 1, BorderSquaredRadius: 1, Sizes: []rules.RuntimeCityInfluenceSize{{ID: "all", Population: 0, IntRadius: 0, SquaredRadius: 0}}}
	for _, option := range options {
		option(&runtime)
	}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	state.AIControl.RulesHash = hash
	state.Cities = nil
	state.Armies = nil
	state.Tiles = append(state.Tiles, engine.Tile{ID: "enemy-home", X: 40, Terrain: engine.TerrainPlains, Open: true})
	state.Units = []engine.Unit{{ID: "settler-Z", TypeID: "U0", OwnerID: "own", TileID: "home", Domain: engine.DomainLand, Movement: 100, MaxMovement: 100, Health: 10, MaxHealth: 10, VisibilityRange: 1, Effects: []engine.Effect{{Kind: engine.EffectSettler, Value: 1}}}, {ID: "settler-A", TypeID: "U0", OwnerID: "own", TileID: "other", Domain: engine.DomainLand, Movement: 100, MaxMovement: 100, Health: 10, MaxHealth: 10, VisibilityRange: 1, Effects: []engine.Effect{{Kind: engine.EffectSettler, Value: 1}}}, {ID: "enemy", TypeID: "U1", OwnerID: "enemy", TileID: "enemy-home", Domain: engine.DomainAir, Movement: 100, MaxMovement: 100, Health: 10, MaxHealth: 10}}
	sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("native-city-list"), RNG: noSettlementCheckpointRNG{}}
	in := ownedRallyPassInput(t, state)
	plan, err := PlanObservedSettlement(ctx, in, nil, retail.SettlementPolicy{})
	if err != nil {
		t.Fatal(err)
	}
	memory, err := BeginOrderedSettlementCityHistory(ctx, in, plan.Memory)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"Z", "A"} {
		in = ownedRallyPassInput(t, state)
		work, err := PrepareSettlementHistoryCheckpoint(ctx, in, memory)
		if err != nil {
			t.Fatal(err)
		}
		payload, _ := json.Marshal(engine.FoundCityPayload{UnitID: "settler-" + id, CityID: id})
		command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "found-" + id, ActorPlayerID: "own", Type: engine.CommandFoundCity, Payload: payload, AI: work}
		bad := command
		bad.Payload = []byte(`{"unit_id":"foreign","city_id":"bad"}`)
		if _, _, _, err := engine.Apply(state, bad, state.Rules, sources); err == nil {
			t.Fatal("failed founding committed owner city-list chronology")
		}
		next, events, _, err := engine.Apply(state, command, state.Rules, sources)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, _, err := engine.Apply(next, command, next.Rules, sources); err == nil {
			t.Fatal("stale native-city work CAS founded twice")
		}
		raw, err := engine.CanonicalStateJSON(next)
		if err != nil {
			t.Fatal(err)
		}
		state, err = engine.DecodeCanonicalStateJSON(raw)
		if err != nil {
			t.Fatal(err)
		}
		in = ownedRallyPassInput(t, state)
		saved, err := SettlementHistoryFromWork(ctx, in)
		if err != nil || saved == nil {
			t.Fatal("actual ordinary founding restart lost native baseline/history", err)
		}
		memory, err = ReplaySettlementCityHistory(ctx, in, *saved, actualNativeCityPage(in, saved.Cursor, events))
		if err != nil {
			t.Fatal(err)
		}
	}
	return state, memory
}
func TestNativeCityOrderActualFoundingRestartRejectedStaleCASAndOrdinaryPass(t *testing.T) {
	ctx := context.Background()
	state, memory := nativeOrderedCitiesFixture(t)
	in := ownedRallyPassInput(t, state)
	sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("native-city-list-pass"), RNG: noSettlementCheckpointRNG{}}
	order, known, err := ObservedNativeCityOrder(ctx, in, memory)
	if err != nil || !known || !reflect.DeepEqual(order, []string{"Z", "A"}) {
		t.Fatal("actual founding order replaced by canonical sorted snapshot", order, err)
	}
	if in.Projection.Cities[0].ID != "A" {
		t.Fatal("fixture does not distinguish sorted snapshot from source list")
	}
	work, err := PrepareSettlementHistoryCheckpoint(ctx, in, memory)
	if err != nil {
		t.Fatal(err)
	}
	state, _, _, err = engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "native-cities-pass", ActorPlayerID: "own", Type: engine.CommandPass, AI: work}, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := SettlementHistoryFromWork(ctx, ownedRallyPassInput(t, state))
	if err != nil || !reflect.DeepEqual(saved.CityOrder, []string{"Z", "A"}) {
		t.Fatal("real ordinary pass lost exact native city order", err)
	}
}
