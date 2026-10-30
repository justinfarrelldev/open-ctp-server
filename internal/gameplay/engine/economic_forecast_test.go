package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func economicForecastState(t *testing.T) State {
	t.Helper()
	state := task10State()
	set, err := rules.ServerOwnedSyntheticRuleset()
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := rules.CompileRuntime(set.CanonicalJSON, set.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	runtime.PopulationVersion = rules.SharedPopulationVersion
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules = RulesPin{Version: set.CompatibilityVersion, Definitions: raw, ContentHash: hash}
	zero := 0
	state.Nations = []Nation{{ID: "nation-a", Gold: 100, Workday: &zero, Wages: &zero, Rations: &zero}, {ID: "nation-b"}}
	// Synthetic terrain: center and each worked cell F2/P3/G1. POP_SLAVE
	// remains a terrain worker (CityData::CollectResources WorkerCount+SlaveCount).
	state.Tiles = []Tile{{ID: "a", Terrain: "grassland"}, {ID: "b", Terrain: "grassland"}, {ID: "c", Terrain: "grassland"}}
	state.Cities = []City{{ID: "home", OwnerID: "player-a", TileID: "a", Population: 3, WorkedTileIDs: []string{"b", "c"}, Specialists: map[string]int{"POP_SLAVE": 1}, StoredFood: 17, StoredProduction: 11}}
	return state
}

// Source purpose: AssignPopulation absolute probes and TestSliderSettings fresh
// resources; arithmetic here is explicitly SHARED synthetic economy, not native
// PopDB/CitySize/global-happiness parity. Turn/seed come from fixtureState.
func TestEconomicForecastFreshOwnMetricsAndNoMutation(t *testing.T) {
	state := economicForecastState(t)
	before, _ := CanonicalStateJSON(state)
	inspector, err := NewInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	req := OwnEconomicForecastRequest{Version: SharedEconomicForecastVersion, PlayerID: "player-a", Revision: state.Revision, Turn: state.Phase.Turn, RulesHash: state.Rules.ContentHash}
	quote, err := inspector.OwnEconomicForecast(context.Background(), req)
	if err != nil || quote == nil || len(quote.Cities) != 1 {
		t.Fatalf("quote=%+v err=%v", quote, err)
	}
	city := quote.Cities[0]
	// 3 terrain cells: food6-consumption6=0; production9; gross gold3;
	// wages3*4=12, signed net-before-cost3 (clamped live gold is zero).
	if city.NetFood != 0 || city.GrossProduction != 9 || city.NetProduction != 9 || city.GrossGold != 3 || city.NetGold != 3 || city.WagesNeeded != 12 || city.Happiness != 75 {
		t.Fatalf("literal current metrics: %+v", city)
	}
	req.CityID = "home"
	req.Specialists = map[string]int{"POP_SLAVE": 1, "POP_FARMER": 2}
	candidate, err := inspector.OwnEconomicForecast(context.Background(), req)
	if err != nil || candidate == nil {
		t.Fatal(err)
	}
	// Both discretionary workers replaced: center plus one slave terrain worker
	// F4/P6/G2 + farmer6. Shared center is free, unlike native radius utilization.
	got := candidate.Cities[0]
	if got.NetFood != 4 || got.GrossProduction != 6 || got.GrossGold != 2 || got.Specialists["POP_SLAVE"] != 1 {
		t.Fatalf("worker-dependent absolute probe: %+v", got)
	}
	repeat, err := inspector.OwnEconomicForecast(context.Background(), req)
	a, _ := json.Marshal(candidate)
	b, _ := json.Marshal(repeat)
	if err != nil || !bytes.Equal(a, b) {
		t.Fatal("probe compounded derived yields", err)
	}
	after, _ := CanonicalStateJSON(state)
	if !bytes.Equal(before, after) {
		t.Fatal("forecast changed canonical food/shields/sliders/RNG")
	}
	candidate.Cities[0].Specialists["POP_SLAVE"] = 99
	again, _ := inspector.OwnEconomicForecast(context.Background(), req)
	if again.Cities[0].Specialists["POP_SLAVE"] != 1 {
		t.Fatal("quote aliases source")
	}
}

func TestEconomicForecastAuthorityFreshnessMissingAndCancellation(t *testing.T) {
	state := economicForecastState(t)
	inspector, _ := NewInspector(state)
	base := OwnEconomicForecastRequest{Version: SharedEconomicForecastVersion, PlayerID: "player-a", Revision: state.Revision, Turn: state.Phase.Turn, RulesHash: state.Rules.ContentHash}
	for _, change := range []func(*OwnEconomicForecastRequest){
		func(r *OwnEconomicForecastRequest) { r.Revision++ }, func(r *OwnEconomicForecastRequest) { r.RulesHash = "foreign" }, func(r *OwnEconomicForecastRequest) { r.Turn++ }, func(r *OwnEconomicForecastRequest) { r.Version = "future" },
		func(r *OwnEconomicForecastRequest) { r.CityID = "foreign" }, func(r *OwnEconomicForecastRequest) {
			r.CityID = "home"
			r.Specialists = map[string]int{"POP_FARMER": 1}
		},
		func(r *OwnEconomicForecastRequest) {
			r.CityID = "home"
			r.Specialists = map[string]int{"POP_SLAVE": 1, "POP_FARMER": math.MaxInt}
		},
	} {
		req := base
		change(&req)
		if out, err := inspector.OwnEconomicForecast(context.Background(), req); err == nil || out != nil {
			t.Fatalf("bad request accepted: %+v", req)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := inspector.OwnEconomicForecast(ctx, base); err == nil {
		t.Fatal("cancellation ignored")
	}
	state.Nations[0].Wages = nil
	inspector, _ = NewInspector(state)
	if quote, err := inspector.OwnEconomicForecast(context.Background(), base); err != nil || quote != nil {
		t.Fatal("unknown wages became zero", err)
	}
}

func TestSharedPopulationOrdinaryAuthorityPreservesSlavesAndLegacy(t *testing.T) {
	state := economicForecastState(t)
	for _, specialists := range []map[string]int{{"POP_FARMER": 1}, {"POP_SLAVE": 2}, {"POP_SLAVE": 1, "POP_FARMER": math.MaxInt, "POP_LABORER": math.MaxInt}} {
		body, _ := json.Marshal(SetSpecialistsPayload{CityID: "home", Specialists: specialists})
		if _, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "bad", ActorPlayerID: "player-a", Type: CommandSetSpecialists, Payload: body}, state.Rules, fixtureSources()); err == nil {
			t.Fatal("ordinary authority changed slaves/overflowed population")
		}
	}
	body, _ := json.Marshal(SetSpecialistsPayload{CityID: "home", Specialists: map[string]int{"POP_SLAVE": 1, "POP_FARMER": 2}})
	next, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "good", ActorPlayerID: "player-a", Type: CommandSetSpecialists, Payload: body}, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	inspector, _ := NewInspector(next)
	yield, err := cityYieldWithRuntime(next, next.Cities[0], inspector.runtime)
	if err != nil || yield.Food != 10 || yield.Production != 6 {
		t.Fatalf("ordinary worker cap: %+v %v", yield, err)
	}
	var runtime rules.RuntimeRules
	_ = json.Unmarshal(state.Rules.Definitions, &runtime)
	runtime.PopulationVersion = ""
	raw, hash, _ := rules.CanonicalRuntimeDefinitions(runtime)
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	body = []byte(`{"city_id":"home","specialists":{"POP_FARMER":2}}`)
	legacy, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "legacy", ActorPlayerID: "player-a", Type: CommandSetSpecialists, Payload: body}, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal("legacy migrated", err)
	}
	legacyInspector, _ := NewInspector(legacy)
	legacyYield, err := cityYieldWithRuntime(legacy, legacy.Cities[0], legacyInspector.runtime)
	if err != nil || legacyYield.Food != 12 || legacyYield.Production != 9 {
		t.Fatalf("old pin acquired worker cap: %+v %v", legacyYield, err)
	}
}
