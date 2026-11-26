package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

func nativeSourceSettleTargetsFixture(t *testing.T) (State, *rules.RuntimeRules) {
	t.Helper()
	ctx := context.Background()
	const actor = "player-a"
	state := nativeParticipantLifecycleFixture(t)
	runtime := mustNativeBirthRuntime(t, state)
	files := make(map[string][]byte)
	for _, name := range rules.OriginalAIFilenames() {
		files[name] = []byte(`R {}`)
	}
	files["personalities.txt"] = []byte(`MALE { Discovery:Scientist } FEMALE { Discovery:Diplomatic }`)
	files["Goals.txt"] = []byte(`LAND { TargetType:SettleLand }`)
	files["strategies.txt"] = []byte(`STRATEGY_BARBARIAN {} STRATEGY_DIPLOMATIC_DEFAULT { MinSettleScore 1 GoalElement { Goal LAND Priority 500 MaxEval 1 MaxExec 1 } }`)
	catalog, err := rules.CompileOriginalAI(rules.OriginalAIInput{Files: files})
	if err != nil {
		t.Fatal(err)
	}
	runtime.NativeController.Catalog, runtime.NativeController.CatalogHash, err = rules.CanonicalOriginalAI(catalog)
	if err != nil {
		t.Fatal(err)
	}
	runtime.NativePersonalities.CatalogHash = runtime.NativeController.CatalogHash
	runtime.NativePhysicalOrderVersion = rules.NativePhysicalOrderVersion
	runtime.NativeTurnLifecycleVersion = rules.NativeTurnLifecycleVersion
	runtime.NativeSourceEventsVersion = rules.NativeSourceEventsVersion
	runtime.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion
	runtime.Movement = rules.RuntimeMovement{Configured: true, SettlementScoreVersion: rules.CellSettlementScoreVersion, Terrains: []rules.RuntimeTerrain{{ID: TerrainPlains, Cost: 100, Domains: []string{DomainLand}, StartScore: 10}}}
	runtime.NativeEconomy.PipelineVersion = rules.NativeEconomicPipelineV1
	runtime.NativeEconomy.PipelineConstants = &rules.NativeEconomicPipelineConstants{AveragePollutionTurns: 1}
	for _, government := range runtime.NativeEconomy.Governments {
		runtime.NativeEconomy.PipelineGovernments = append(runtime.NativeEconomy.PipelineGovernments, rules.NativeEconomicPipelineGovernment{ID: government.ID})
	}
	runtime.NativeEconomy.Sizes = []rules.NativeEconomyCitySize{
		{ID: "SMALL", Population: 18, IntRadius: 2, MaxSurplusFood: 1, BaseMaxPop: 1},
		{ID: "LARGE", Population: 32, IntRadius: 3, MaxSurplusFood: 1, BaseMaxPop: 1},
	}
	runtime.CityTerritory = &rules.RuntimeCityTerritory{Version: rules.CityTerritoryVersion, BorderIntRadius: 1, Sizes: []rules.RuntimeCityInfluenceSize{
		{ID: "SMALL", Population: 18, IntRadius: 2}, {ID: "LARGE", Population: 32, IntRadius: 3},
	}}
	state.Rules.Definitions, state.Rules.ContentHash, err = rules.CanonicalRuntimeDefinitions(*runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.AIControl.CatalogHash, state.AIControl.RulesHash = runtime.NativeController.CatalogHash, state.Rules.ContentHash
	runtime = mustNativeBirthRuntime(t, state)
	grid, err := topology.New(topology.Flat, 18, 5)
	if err != nil {
		t.Fatal(err)
	}
	state.Topology = &grid
	state.Tiles = nil
	for y := range grid.Height {
		for x := range grid.Width {
			state.Tiles = append(state.Tiles, Tile{ID: fmt.Sprintf("t%d-%d", x, y), X: x, Y: y, Terrain: TerrainPlains})
		}
	}
	state, err = ConstructNativeParticipant(ctx, state, NativeParticipantSetup{PlayerID: actor, NationID: "nation-a", CivilizationID: "CIV", NativeIndex: 1, Controller: ControllerAI, Gender: rules.NativeGenderFemale})
	if err != nil {
		t.Fatal(err)
	}
	program, err := runtime.NativeController.Program()
	if err != nil {
		t.Fatal(err)
	}
	for _, init := range []func(*State) error{
		func(s *State) error { return InitializeNativeDiplomaticGenesis(s, program) },
		InitializeNativePhysicalOrder, InitializeNativeSourceTurn,
	} {
		if err := init(&state); err != nil {
			t.Fatal(err)
		}
	}

	return state, runtime
}

func TestNativeSourceSettleTargetsUsesIntermediateOwnCityGrowth(t *testing.T) {
	ctx := context.Background()
	const actor = "player-a"
	state, runtime := nativeSourceSettleTargetsFixture(t)
	// Own sight supplies the candidate and its footprint without revealing the
	// intervening map or using the town's population as a proxy for visibility.
	state.Overlays = []TileOverlay{{ID: "watch", TileID: "t15-2", OwnerID: actor, Kind: "improvement", VisionRange: 2}}
	state.Cities = []City{{ID: "home", OwnerID: actor, TileID: "t2-2", Population: 18, NativeEconomy: &NativeCityEconomyState{PartialPopulation: 9500}}}
	city := &state.Cities[0]
	recordAICityObservation(&state, AICityCreated, *city, 0)
	selectTargets := func() []NativeSourcePositionGoal {
		t.Helper()
		bounds, known, err := OwnNativeSourceEmpireBounds(state, actor)
		if err != nil || !known || !bounds.Initialized {
			t.Fatalf("own historical bounds: %+v, known %v, err %v", bounds, known, err)
		}
		session := nativeSourceResolutionSession{ctx: ctx, state: &state, runtime: runtime, actor: actor}
		targets, available, err := session.observedSettleTargets(bounds, targetCallbackRead{cursor: state.Nations[0].NativeParticipant})
		if err != nil || !available {
			t.Fatalf("settlement target producer unavailable: %v", err)
		}
		return targets
	}
	if targets := selectTargets(); len(targets) != 0 {
		t.Fatalf("site outside the pre-growth envelope: %+v", targets)
	}
	for _, year := range []struct {
		result     NativeCityEconomicResult
		population int
	}{
		{NativeCityEconomicResult{FoodDelta: 1, GrowthRate: 500}, 19},
		{NativeCityEconomicResult{FoodDelta: -1, GrowthRate: -1}, 18},
	} {
		if err := advanceNativePipelinePopulation(ctx, &state, city, runtime, &year.result, nativeEconomicEffects{}); err != nil {
			t.Fatal(err)
		}
		if city.Population != year.population {
			t.Fatalf("population = %d, want %d", city.Population, year.population)
		}
	}
	// Radius 3 rounds up to 4. With the producer's +10 expansion the
	// intermediate radius admits (15,2); the final radius 2 alone does not.
	targets := selectTargets()
	if len(targets) != 1 || targets[0].TypeID != "LAND" || targets[0].X != 15 || targets[0].Y != 2 || targets[0].SettlementEstimated || targets[0].SettlementValue == nil || *targets[0].SettlementValue != 132 {
		t.Fatalf("unexpected target after grow then shrink: %+v", targets)
	}
	// Reload the actual numeric history, not the final city roster's extent.
	raw, err := json.Marshal(state.NativeSourceTurn.EmpireBounds)
	if err != nil {
		t.Fatal(err)
	}
	state.NativeSourceTurn.EmpireBounds = new(NativeSourceEmpireBoundsState)
	if err := json.Unmarshal(raw, state.NativeSourceTurn.EmpireBounds); err != nil {
		t.Fatal(err)
	}
	if got := selectTargets(); len(got) != 1 || got[0].X != 15 {
		t.Fatalf("lost intermediate bounds on reload: %+v", got)
	}
	// Governor demand is additional units, not a count of queued goals. Both
	// pending and active goals can refer to the same currently eligible site.
	slot := &state.NativeSourceTurn.Scheduler.Slots[1]
	g := NativeSourceGoal{TypeID: "LAND", X: 15, Y: 2, SettlementValue: targets[0].SettlementValue}
	rt := rules.CloneRuntimeRules(*runtime)
	rt.Units = []rules.RuntimeUnitDefinition{{ID: "SETTLER", NativeSettlement: &rules.RuntimeNativeUnitSettlement{Land: true}}, {ID: "VETERAN", NativeSettlement: &rules.RuntimeNativeUnitSettlement{Land: true}}}
	demand := retail.GovernorDemand{CurrentCounts: map[string]int64{}}
	demand.Roles[retail.RoleSettler] = retail.UnitRoleDemand{BestID: "SETTLER", Desired: 3, Maximum: 5}
	checkDemand := func(want int64) {
		t.Helper()
		d := demand
		if err := limitNativeSettlementDemand(ctx, state, actor, &rt, &d); err != nil || d.Roles[retail.RoleSettler].Desired != want || d.Roles[retail.RoleSettler].Maximum != want {
			t.Fatalf("governor settler demand %+v want %d: %v", d.Roles[retail.RoleSettler], want, err)
		}
	}
	slot.Goals = []NativeSourceGoal{g}
	slot.NewGoals = []NativeSourceGoal{g}
	checkDemand(1)
	state.Cities[0].Queue = []ProductionItem{{Kind: ProductionBuilding}, {Kind: ProductionUnit, ID: "VETERAN"}}
	checkDemand(0)
	state.Cities[0].Queue = nil
	demand.CurrentCounts["VETERAN"] = 1
	checkDemand(0)
	slot.Goals = []NativeSourceGoal{}
	slot.NewGoals = []NativeSourceGoal{}
	checkDemand(0)
	delete(demand.CurrentCounts, "VETERAN")
	checkDemand(1) // partial world: allow an initial explorer-settler

	for i := range state.Tiles {
		if state.Tiles[i].ID == "t15-2" {
			state.Tiles[i].InfluenceCityID = "new-influence"
		}
	}
	if got := selectTargets(); len(got) != 0 {
		t.Fatalf("observed intervening influence spent the goal budget: %+v", got)
	}
}

func TestNativeObservedSettlementFootprintUsesCurrentCityPenalty(t *testing.T) {
	frame := retail.SettlementObservation{Grid: retail.AnalysisGridConfig{Width: 9, Height: 7, Resolution: 1}}
	for x := range frame.Grid.Width {
		for y := range frame.Grid.Height {
			score := int64(10)
			frame.Cells = append(frame.Cells, retail.SettlementObservedCell{ID: fmt.Sprintf("%d,%d", x, y), X: x, Y: y, Land: true, LandKnown: true, Score: &score})
		}
	}
	bounds, err := retail.NewEmpireBounds(frame.Grid, 4, 3, 1)
	if err != nil {
		t.Fatal(err)
	}
	radius := 1
	frame.Cities = []retail.SettlementObservedCity{{ID: "observed-city", X: 8, Y: 3, InfluenceRadius: &radius}}
	value, err := nativeObservedSettlementFootprint(context.Background(), frame, bounds, 4, 3, 4, false)
	if err != nil || value != 65 {
		t.Fatalf("contemporary city penalty = %v, %v; want 65", value, err)
	}
	frame.Cities[0].Stale = true
	if _, err := nativeObservedSettlementFootprint(context.Background(), frame, bounds, 4, 3, 4, false); !errors.Is(err, errNativeSettlementSiteUnscored) {
		t.Fatal("a remembered penalty should retire the site, not stall the actor", err)
	}
	frame.Cities = nil
	for i := range frame.Cells {
		frame.Cells[i].Land = false
	}
	if value, err := nativeObservedSettlementFootprint(context.Background(), frame, bounds, 4, 3, 4, true); err != nil || value != 130 {
		t.Fatalf("sea site rejected: %v, %v", value, err)
	}
	if _, err := nativeObservedSettlementFootprint(context.Background(), frame, bounds, 4, 3, 4, false); err == nil {
		t.Fatal("sea site accepted a land goal")
	}
}

func TestNativeSettlementBudgetRetainsOnlyCurrentDistinctSites(t *testing.T) {
	value := 10.0
	slot := NativeSourceSchedulerSlot{Goals: []NativeSourceGoal{{TypeID: "LAND", X: 1, SettlementValue: &value}, {TypeID: "LAND", X: 2, SettlementValue: &value}}, NewGoals: []NativeSourceGoal{{TypeID: "LAND", X: 2, SettlementValue: &value}}}
	candidates := []retail.SettlementCandidate{{X: 1, Land: true, CanSettle: false, Value: &value}, {X: 2, Land: true, CanSettle: true, Value: &value}, {X: 3, Land: true, CanSettle: true, Value: &value}}
	occupied := nativeSettlementRetainedSites(slot, candidates, 1)
	if len(occupied["LAND"]) != 1 || !occupied["LAND"][[2]int{2, 0}] {
		t.Fatalf("stale or duplicate goal displaced fresh site: %+v", occupied)
	}
}
