package engine

import (
	"context"
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

// An explicit event-entry model. Actual world/city/trader births and the
// ordinary route body run here; prior player/diplomatic tails are not replayed.
func nativeSourceTradeCitiesFixture(t *testing.T, configure func(*rules.RuntimeRules)) (State, *rules.RuntimeRules) {
	t.Helper()
	return nativeSourceTradeCitiesFixtureForController(t, configure, ControllerHuman)
}

func nativeSourceTradeCitiesFixtureForController(t *testing.T, configure func(*rules.RuntimeRules), sourceController string) (State, *rules.RuntimeRules) {
	t.Helper()
	_, cells := nativeCellObjectsFixture(t)
	_, r := nativeRoutesState(t, func(r *rules.RuntimeRules) {
		r.NativeCellObjectsVersion = cells.NativeCellObjectsVersion
		r.NativePublicWorks = cells.NativePublicWorks
		r.NativeConnectivity.Improvements = cells.NativeConnectivity.Improvements
		r.TerrainImprovements = cells.TerrainImprovements
		r.NativeTradeRoutes.Lifecycle = &rules.RuntimeNativeTradeLifecycle{Version: rules.NativeTradeLifecycleVersion, GovernmentSourceHash: strings.Repeat("b", 64), WonderSourceHash: strings.Repeat("c", 64), FreeTradeWonderIDs: []string{}}
		for i := range r.Governments {
			g := &r.Governments[i]
			g.Fiscal = &rules.RuntimeGovernmentFiscal{Version: rules.OriginalGovernmentFiscalVersion, MaxScienceRate: .5}
			r.NativeTradeRoutes.Lifecycle.Governments = append(r.NativeTradeRoutes.Lifecycle.Governments, rules.NativeTradeGovernmentCaps{ID: g.ID, MaxOutgoing: 10, MaxIncoming: 10})
		}
		var err error
		r.NativeGoods, err = rules.CompileNativeGoods([]byte("TERRAIN_A { Gold 3 }\nTERRAIN_B { Gold 7 }"), []byte("MIN_GOOD_VALUE 1\nMAX_GOOD_VALUE 2"))
		if err != nil {
			t.Fatal(err)
		}
	})
	s := nativeParticipantLifecycleFixture(t)
	base := mustNativeBirthRuntime(t, s)
	r.NativeController, r.NativePersonalities = base.NativeController, base.NativePersonalities
	r.NativeController.GovernmentOrder = nil
	for _, g := range r.NativeEconomy.Governments {
		r.NativeController.GovernmentOrder = append(r.NativeController.GovernmentOrder, g.ID)
	}
	r.RandomPolicy, r.ResearchOffers = base.RandomPolicy, base.ResearchOffers
	r.Constants.AdvanceChoicesMin = &r.ResearchOffers.MinimumChoices
	r.NativeSourceEventsVersion = rules.NativeSourceEventsVersion
	r.NativeTurnLifecycleVersion = rules.NativeTurnLifecycleVersion
	r.ProductionTimingVersion = ""
	r.ManagementTimingVersion = rules.OriginalManagementTimingVersion
	r.NativeEconomy.Constants.VeryHappyThreshold = 999
	r.NativeEconomy.Infection = &rules.NativeEconomicInfection{Version: rules.NativeEconomicInfectionVersion, BioTurns: 5, NanoTurns: 5}
	var err error
	r.CombatModifierAbsence, err = rules.CompileCombatModifierAbsence("script.slc", func(string) ([]byte, error) { return []byte("// no handlers\n"), nil })
	if err != nil {
		t.Fatal(err)
	}
	r.ProductionQueuePolicy, err = rules.CompileProductionQueuePolicy([]byte("CHANGE_CURRENTLY_BUILDING_ITEM_PENALTY 25"))
	if err != nil {
		t.Fatal(err)
	}
	if configure != nil {
		configure(r)
	}
	repinNativePipeline(t, &s, r)
	s.AIControl.RulesHash, s.AIControl.CatalogHash = s.Rules.ContentHash, r.NativeController.CatalogHash
	r = mustNativeBirthRuntime(t, s)
	s.Topology = &topology.Grid{Shape: topology.Flat, Width: 4, Height: 1}
	s.Tiles = []Tile{{ID: "t0", Terrain: "TERRAIN_PLAINS", GoodID: "TERRAIN_A"}, {ID: "t1", X: 1, Terrain: "TERRAIN_PLAINS", GoodID: "TERRAIN_A"}, {ID: "t2", X: 2, Terrain: "TERRAIN_PLAINS"}, {ID: "t3", X: 3, Terrain: "TERRAIN_PLAINS"}}
	ctx := context.Background()
	for i, actor := range []string{"source-owner", "destination-owner"} {
		controller := ControllerHuman
		if i == 0 {
			controller = sourceController
		}
		s, err = ConstructNativeParticipant(ctx, s, NativeParticipantSetup{PlayerID: actor, NationID: "nation-" + actor, CivilizationID: "CIV", NativeIndex: i + 1, Controller: controller, Gender: rules.NativeGenderMale})
		if err != nil {
			t.Fatal("participant birth", err)
		}
	}
	program, err := r.NativeController.Program()
	if err != nil {
		t.Fatal(err)
	}
	for _, init := range []func(*State) error{func(s *State) error { return InitializeNativeDiplomaticGenesis(s, program) }, InitializeNativePhysicalOrder, InitializeNativeArmyRoster, InitializeNativeSourceTurn, InitializeNativeSourceEvents} {
		if err := init(&s); err != nil {
			t.Fatalf("init %T: %v", init, err)
		}
	}
	if r.DiplomaticCommandsVersion != "" {
		s, err = InitializeDiplomaticProtocol(s, program)
		if err != nil {
			t.Fatal(err)
		}
		if err := InitializeNativeDiplomaticParticipants(ctx, &s, program); err != nil {
			t.Fatal(err)
		}
	}
	if err := InitializeNativeEconomyWorld(&s); err != nil {
		t.Fatal("world birth", err)
	}
	for i, id := range []string{"source", "first-destination", "second-destination", "third-destination"} {
		owner := "destination-owner"
		if i == 0 {
			owner = "source-owner"
		}
		tile := &s.Tiles[i]
		tile.OwnerID, tile.InfluenceCityID = owner, id
		s.Cities = append(s.Cities, City{ID: id, OwnerID: owner, FounderID: owner, TileID: tile.ID, Population: 1})
		if err := initializeNativeCityEconomyContext(ctx, &s, id, r); err != nil {
			t.Fatal("city birth", err)
		}
	}
	for _, id := range []string{"z-first-trader", "m-second-trader", "a-third-trader"} {
		appendNativeTrader(t, &s, id, "source-owner")
	}
	exploreNativeRouteGrid(&s, "source-owner")
	return s, r
}

func nativeSourceCityTradeFixture(t *testing.T) (State, *rules.RuntimeRules) {
	t.Helper()
	s, r := nativeSourceTradeCitiesFixture(t, nil)
	ctx := context.Background()
	city, _ := cityByID(s, "source")
	city.NativeEconomy.Goods.Resources[0].Collecting = 3 // Earlier explicit supply, before this year's collection.
	for _, dest := range []string{"first-destination", "second-destination", "third-destination"} {
		payload, err := json.Marshal(CreateNativeTradeRoutePayload{SourceCityID: "source", DestinationCityID: dest, GoodID: "TERRAIN_A"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := applyCityCommandContext(ctx, &s, Command{ActorPlayerID: "source-owner", Type: CommandCreateTradeRoute, Payload: payload}, r); err != nil {
			t.Fatal("create route", err)
		}
	}
	return s, r
}

func enterNativeSourceCityTradeBegin(t *testing.T, s *State, r *rules.RuntimeRules) *nativeSourceResolutionSession {
	t.Helper()
	ctx := context.Background()
	actor := "source-owner"
	if err := beginNativeSourceEvent(s); err != nil {
		t.Fatal(err)
	}
	session := nativeSourceResolutionSession{state: s, runtime: r, actor: actor, ctx: ctx, processing: true, purpose: nativeParticipantExecute}
	if err := session.insertBatch(nativeSourceTail, []NativeSourceEvent{
		{Kind: NativeSourceEventCityPreProduction, Actor: actor, SubjectID: "source"},
		{Kind: NativeSourceEventBeginProduction, Actor: actor},
		{Kind: NativeSourceEventCityBegin, Actor: actor, SubjectID: "source"},
		{Kind: NativeSourceEventCityPreProduction, Actor: actor, SubjectID: "expired-city"}, // older queued work, with an expired handle
	}); err != nil {
		t.Fatal(err)
	}
	if err := session.finishCurrentSourceEvent(); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []NativeSourceCallbackKind{NativeSourceCallbackCityPreProduction, NativeSourceCallbackBeginProduction} {
		if err := beginNativeSourceEvent(s); err != nil {
			t.Fatalf("enter %s: %v", s.NativeSourceTurn.Events.Queue[0].Kind, err)
		}
		if err := session.runEconomyCallback(kind, callbackNeedsAdmission, nil); err != nil {
			t.Fatalf("city event serial %d: %v", s.NativeSourceTurn.Events.Current.Serial, err)
		}
	}
	if err := beginNativeSourceEvent(s); err != nil {
		t.Fatal("enter CityBegin", err)
	}
	return &session
}

func TestNativeSourceCityBeginRemovesUnsupportedExportsInReverseTailOrder(t *testing.T) {
	s, r := nativeSourceCityTradeFixture(t)
	actor := "source-owner"
	session := enterNativeSourceCityTradeBegin(t, &s, r)
	if err := session.runCityBeginEvent(callbackNeedsAdmission); err != nil {
		t.Fatal(err)
	}
	city, _ := cityByID(s, "source")
	if city.NativeEconomy.Goods.Resources[0].Collecting != 1 || city.NativeEconomy.Goods.Resources[0].Selling != 3 || len(s.TradeRoutes) != 3 {
		t.Fatal("not a three-export city with one actual new collection; or removed before tail")
	}
	queue := s.NativeSourceTurn.Events.Queue
	if len(queue) != 4 || queue[0].Kind != NativeSourceEventBuildFront || queue[1].SubjectID != "expired-city" {
		t.Fatal("annual shortage did not keep older FIFO work and add two cancellations", queue)
	}
	if income := s.TradeRoutes[0].Gold + s.TradeRoutes[1].Gold + s.TradeRoutes[2].Gold; income <= s.TradeRoutes[0].Gold || city.NativeEconomy.RouteGold != income {
		t.Fatal("CityBegin lost income before deferred route removals", city.NativeEconomy.RouteGold, income)
	}
	want := []string{s.TradeRoutes[2].ID, s.TradeRoutes[1].ID}
	for i, event := range queue[2:] {
		if event.Kind != NativeSourceEventKillTradeRoute || event.TradeRemovalCause != NativeRouteRemovedSender || event.TradeRouteID != want[i] {
			t.Fatal("wrong source route removal order", event, want)
		}
	}
	traders, err := SourceActorTraderRoster(s, actor)
	if err != nil || !reflect.DeepEqual(traders, []string{"z-first-trader", "m-second-trader", "a-third-trader"}) {
		t.Fatal("annual selection spent freight/traders early", traders, err)
	}
	keptRoute := s.TradeRoutes[0].ID
	keptCost := s.TradeRoutes[0].TransportCost
	rng := *s.RetailRNG
	queueBytes, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeCanonicalStateJSON(queueBytes)
	if err != nil {
		t.Fatal(err)
	}
	session.state, session.processing = &restored, false
	if admitted, err := session.runInline(); admitted != nil || err != nil {
		t.Fatal("drain retained CityBegin tail", admitted, err)
	}
	if len(restored.NativeSourceTurn.Events.Queue) != 0 || restored.NativeSourceTurn.Events.Current != nil || len(restored.TradeRoutes) != 1 || restored.TradeRoutes[0].ID != keptRoute {
		t.Fatal("retained callback drain did not remove just the unsupported routes")
	}
	out, err := OwnNativeTradeEventOutcomes(restored, actor)
	if err != nil || len(out) != 2 || out[0].RouteID != want[0] || out[1].RouteID != want[1] || out[0].Status != "removed" || out[1].Status != "removed" {
		t.Fatal("wrong actual removal outcomes", out, err)
	}
	traders, err = SourceActorTraderRoster(restored, actor)
	if err != nil || !reflect.DeepEqual(traders, []string{"a-third-trader"}) {
		t.Fatal("expected two deaths from the front of the payer's trader array", traders, err)
	}
	total, used, err := OwnNativeFreight(restored, actor)
	if err != nil || total != 1 || int(used) != keptCost || *restored.RetailRNG != rng {
		t.Fatal("wrong physical freight or RNG after removals", total, used, err)
	}
	city, _ = cityByID(restored, "source")
	if city.NativeEconomy.Goods.Resources[0].Selling != 1 {
		t.Fatal("source resource counter not cleaned up")
	}
	for _, id := range []string{"second-destination", "third-destination"} {
		dest, _ := cityByID(restored, id)
		if dest.NativeEconomy.Goods.Resources[0].Buying != 0 {
			t.Fatal("destination retained cancelled imports", id)
		}
	}
	for _, tile := range restored.Tiles {
		for _, object := range tile.NativeCellObjects.Objects {
			if object.Kind == NativeCellObjectTradeRoute && object.ID != keptRoute {
				t.Fatal("removed route retained by cell", tile.ID, object)
			}
		}
	}
	if err := ValidateState(restored); err != nil {
		t.Fatal(err)
	}

}

func TestNativeSourceCityBeginAnnualTradeQueueExhaustionRollsBackCityTrial(t *testing.T) {
	s, r := nativeSourceCityTradeFixture(t)
	session := enterNativeSourceCityTradeBegin(t, &s, r)
	// There is room for the earlier AfterCurrent BuildFront, but not the
	// subsequent two tail cancellations. Neither the first enqueue nor CityBegin
	// itself may publish when the actual cancellation batch cannot fit.
	frontier := s.NativeSourceTurn.Events
	frontier.NextSerial = math.MaxUint64 - 1
	frontier.Consumed = frontier.NextSerial - uint64(len(frontier.Queue)) - 2
	before := cloneStateForNormalization(s)
	if err := session.runCityBeginEvent(callbackNeedsAdmission); err == nil || !strings.Contains(err.Error(), "queue capacity exhausted") {
		t.Fatal("expected late queue exhaustion", err)
	}
	if !reflect.DeepEqual(s, before) {
		t.Fatal("late annual trade failure published part of CityBegin")
	}
}
