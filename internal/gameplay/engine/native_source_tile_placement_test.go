package engine

import (
	"context"
	"fmt"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const governorWorksActor = "source-owner"

func governorPublicWorksFixture(t *testing.T, materials, maxEval int, round int32, secondCity bool) (State, *rules.RuntimeRules) {
	t.Helper()
	s, r := nativeSourceTradeCitiesFixtureForController(t, func(r *rules.RuntimeRules) {
		r.NativeTerrainWorkVersion = rules.NativeTerrainWorkVersion
		r.DiplomaticCommandsVersion = rules.OriginalDiplomaticCommandsVersion
		r.NativeDiplomaticParticipantVersion = rules.NativeDiplomaticParticipantVersion
		r.NativePlayerContactsVersion = rules.NativePlayerContactsVersion
		files := map[string][]byte{}
		for _, name := range rules.OriginalAIFilenames() {
			files[name] = []byte(`R {}`)
		}
		files["personalities.txt"] = []byte(`MALE { Discovery:Scientist } FEMALE { Discovery:Diplomatic }`)
		strategy := fmt.Sprintf(`{ PublicWorksReserve 2 MaxEvalTileImprovements %d RoadUtilityBonus 10 }`, maxEval)
		files["strategies.txt"] = []byte("STRATEGY_BARBARIAN " + strategy + " STRATEGY_DIPLOMATIC_DEFAULT " + strategy)
		files["diplomacy.txt"] = []byte(`DIPLOMACY_DEFAULT {} DIPLOMACY_MAKE_FRIEND {} DIPLOMACY_PROVOKE_WAR {}`)
		catalog, err := rules.CompileOriginalAI(rules.OriginalAIInput{Files: files})
		if err != nil {
			t.Fatal(err)
		}
		raw, hash, err := rules.CanonicalOriginalAI(catalog)
		if err != nil {
			t.Fatal(err)
		}
		r.NativeController.Catalog, r.NativeController.CatalogHash, r.NativePersonalities.CatalogHash = raw, hash, hash
		r.Advances = append(r.Advances, rules.RuntimeAdvanceDefinition{ID: "ADVANCE_WORKS", SourceIndex: len(r.Advances) + 1, Cost: 1}, rules.RuntimeAdvanceDefinition{ID: "ADVANCE_TOWERS", SourceIndex: len(r.Advances) + 2, Cost: 1})
		r.NativeWorldUnion, err = rules.CompileNativeWorldUnion([]byte(`ENDGAME_PROCESSING_TOWER {
TerrainImprovement TILEIMP_TOWER
MinNeeded 3
MinRadius 1
MaxRadius 1
}
ENDGAME_GAIA_COMPUTER {} ENDGAME_POWER_SATELLITE {}`))
		if err != nil {
			t.Fatal(err)
		}
		r.TerrainImprovements = append(r.TerrainImprovements, rules.RuntimeTerrainImprovementDefinition{ID: "TILEIMP_TOWER"})
		r.NativeConnectivity.Improvements = append(r.NativeConnectivity.Improvements, rules.NativeConnectivityImprovement{ID: "TILEIMP_TOWER"})
		r.NativePublicWorks.Records = append(r.NativePublicWorks.Records, rules.NativePublicWorksRecord{ID: "TILEIMP_TOWER", CanSee: []string{}, CantBuildOn: []string{}, Effects: []rules.NativePublicWorksEffect{}, Flags: []string{}, Default: &rules.NativePublicWorksEffect{Terrains: []string{}, Flags: []string{"Endgame"}, ObsoleteAdvances: []string{}, EnableAdvance: "ADVANCE_TOWERS", Cost: 3000, Turns: 2, VisionRange: 2, RadarRange: 2}})
		for i := range r.TerrainImprovements {
			d := &r.TerrainImprovements[i]
			if d.ID == "DUP" || d.ID == "ROAD" {
				d.PublicWorksCost, d.BuildTurns = 99, 9 // deliberately disagree with the selected current-terrain record
			}
		}
		for i := range r.NativePublicWorks.Records {
			d := &r.NativePublicWorks.Records[i]
			switch d.ID {
			case "DUP":
				d.Default.Food, d.Default.Cost, d.Default.Turns = 1, 30, 9
				d.Default.EnableAdvance = "ADVANCE_WORKS"
				d.Effects = []rules.NativePublicWorksEffect{{Terrains: []string{"TERRAIN_PLAINS"}, Food: 3, Cost: 4, Turns: 1, EnableAdvance: "ADVANCE_WORKS", ObsoleteAdvances: []string{}, Flags: []string{}}}
			case "ROAD":
				d.Default.EnableAdvance, d.Default.Cost, d.Default.Turns = "ADVANCE_WORKS", 3, 1
			case "TUNNEL":
				d.Default.EnableAdvance = "ADVANCE_TOWERS"
			}
		}
	}, ControllerAI)
	for _, id := range []string{"first-destination", "second-destination"} {
		removeCityByID(&s, id)
	}
	if s.NativePhysicalOrderError != nil {
		t.Fatal(s.NativePhysicalOrderError)
	}
	if secondCity {
		s.Cities = append(s.Cities, City{ID: "other-own", OwnerID: governorWorksActor, FounderID: governorWorksActor, TileID: "t2", Population: 1})
		if err := initializeNativeCityEconomyContext(context.Background(), &s, "other-own", r); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 3; i++ {
		s.Tiles[i].OwnerID, s.Tiles[i].InfluenceCityID = governorWorksActor, "source"
	}
	if secondCity {
		s.Tiles[2].InfluenceCityID = "other-own"
	}
	n := nationForID(&s, nationForPlayer(s, governorWorksActor))
	n.PublicWorks = materials
	n.Advances = append(n.Advances, "ADVANCE_WORKS")
	if err := beginNativeSourceEvent(&s); err != nil {
		t.Fatal("begin event", err)
	}
	*nationForID(&s, nationForPlayer(s, governorWorksActor)).NativeParticipant.SourceRound = round
	s.NativeSourceTurn.Events.Current.PlayerRound = round
	// Position at the real BeginTurn WorldUnion→Roads boundary; earlier Begin
	// callbacks are outside this component test.
	if err := enterNativeSourceCallback(&s, NativeSourceCallbackDiplomatWorldUnion); err != nil {
		t.Fatal("enter world union", err)
	}
	ref, err := CurrentNativeSourceCallbackReference(s, governorWorksActor, NativeSourceCallbackDiplomatWorldUnion)
	if err != nil {
		t.Fatal("world union ref", err)
	}
	nativeDiplomaticParticipantFor(&s, governorWorksActor).WorldUnion.LastCheck = &ref
	if err := enterNativeSourceCallback(&s, NativeSourceCallbackBeginRoads); err != nil {
		t.Fatal("enter roads", err)
	}
	return s, r
}

func TestPlaceTileImprovementsQueuesAffordableSelectedTerrainWork(t *testing.T) {
	s, r := governorPublicWorksFixture(t, 12, 1, 5, false)
	session := nativeSourceResolutionSession{state: &s, runtime: r, actor: governorWorksActor, ctx: context.Background(), purpose: nativeParticipantExecute}
	if ok, err := session.checkRoadPriorities(); err != nil || !ok {
		t.Fatalf("BeginRoads: %v/%v", ok, err)
	}
	if ok, err := session.checkGaiaPlacement(); err != nil || !ok {
		t.Fatalf("funded BeginGaia did not complete: %v/%v", ok, err)
	}
	checkGovernorWorksEvent(t, s, r, "t1", "DUP")
	if n := nationForID(&s, nationForPlayer(s, governorWorksActor)); n.PublicWorks != 12 || len(s.Overlays) != 0 {
		t.Fatal("BeginGaia paid or built before CreateImprovement ran")
	}
	finishGovernorWorksBegin(t, &session)
	raw, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	s, err = DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if admitted, err := session.runInline(); err != nil || admitted != nil {
		t.Fatalf("CreateImprovement tail: %v/%v", admitted, err)
	}
	n := nationForID(&s, nationForPlayer(s, governorWorksActor))
	if n.PublicWorks != 8 || len(s.Overlays) != 1 || len(s.NativeSourceTurn.Events.Queue) != 0 {
		t.Fatalf("tail must charge the selected terrain's 4 PW once; balance %d, overlays %v", n.PublicWorks, s.Overlays)
	}
	work := s.Overlays[0]
	if work.TileID != "t1" || work.ImprovementID != "DUP" || work.Remaining != 1 || work.YieldFood != 3 || work.NativeWork.MaterialCost != 4 || !work.NativeWork.Started || !work.NativeWork.Pending {
		t.Fatalf("wrong paid per-terrain work: %+v/%+v", work, work.NativeWork)
	}
	cell, err := SourceCellObjects(s, "t1")
	if err != nil || len(cell.Objects) != 1 || cell.Objects[0] != (NativeCellObject{Kind: NativeCellObjectTerrainImprovement, ID: work.ID}) {
		t.Fatalf("constructor didn't retain its real pending cell object: %+v/%v", cell.Objects, err)
	}
	if err := session.insert(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventBeginImprovements, Actor: governorWorksActor}); err != nil {
		t.Fatal(err)
	}
	cell, err = SourceCellObjects(s, "t1")
	if err != nil || len(cell.Objects) != 1 || cell.Objects[0] != (NativeCellObject{Kind: NativeCellObjectDBImprovement, ID: "DUP"}) ||
		nationForID(&s, nationForPlayer(s, governorWorksActor)).PublicWorks != 8 {
		t.Fatalf("paid yield project didn't complete through AddTurn/Complete without recharging: %+v/%v", cell.Objects, err)
	}
}

func checkGovernorWorksEvent(t *testing.T, s State, r *rules.RuntimeRules, tileID, recordID string) {
	t.Helper()
	queue := s.NativeSourceTurn.Events.Queue
	if len(queue) != 1 || queue[0].Kind != NativeSourceEventCreateImprovement || queue[0].SubjectID != tileID {
		t.Fatalf("expected one capped CreateImprovement tail for %s, got %+v", tileID, queue)
	}
	index := queue[0].ImprovementSourceIndex
	if index < 1 || index > len(r.NativePublicWorks.Records) || r.NativePublicWorks.Records[index-1].ID != recordID {
		t.Fatalf("event didn't carry source row %s: %+v", recordID, queue[0])
	}
}

func finishGovernorWorksBegin(t *testing.T, session *nativeSourceResolutionSession) {
	t.Helper()
	// Earlier and later Begin callbacks are outside this component test. Pop
	// the parent so the production dispatcher can enter its genuine tail.
	session.processing = true
	if err := session.finishCurrentSourceEvent(); err != nil {
		t.Fatal(err)
	}
	session.processing = false
}

func TestPlaceTileImprovementsHonorsStrictReserveAndCadence(t *testing.T) {
	for _, tc := range []struct {
		materials, maxEval int
		round              int32
	}{{6, 2, 5}, {12, 0, 5}, {12, 2, 4}} {
		t.Run(fmt.Sprint(tc), func(t *testing.T) {
			s, r := governorPublicWorksFixture(t, tc.materials, tc.maxEval, tc.round, false)
			session := nativeSourceResolutionSession{state: &s, runtime: r, actor: governorWorksActor, ctx: context.Background(), purpose: nativeParticipantExecute}
			if ok, err := session.checkRoadPriorities(); err != nil || !ok {
				t.Fatalf("BeginRoads: %v/%v", ok, err)
			}
			if ok, err := session.checkGaiaPlacement(); err != nil || !ok {
				t.Fatalf("BeginGaia: %v/%v", ok, err)
			}
			if len(s.NativeSourceTurn.Events.Queue) != 0 || len(s.Overlays) != 0 {
				t.Fatal("out-of-budget, cap-zero, or off-round work was scheduled")
			}
		})
	}
}

func TestPlaceTileImprovementsStopsAtTheCumulativeReserveBoundary(t *testing.T) {
	s, r := governorPublicWorksFixture(t, 12, 2, 5, false)
	ctx := context.Background()
	if events, err := nativeSourceTilePlacement(ctx, s, governorWorksActor, r); err != nil || len(events) != 2 {
		t.Fatalf("expected two useful choices with sufficient funds: %v/%v", events, err)
	}
	nationForID(&s, nationForPlayer(s, governorWorksActor)).PublicWorks = 10
	if events, err := nativeSourceTilePlacement(ctx, s, governorWorksActor, r); err != nil || len(events) != 1 || events[0].SubjectID != "t1" {
		t.Fatalf("cost 4+4 must stop at exactly 10-2 available: %v/%v", events, err)
	}
}

func TestCreateImprovementRequiresKnownGaiaHistory(t *testing.T) {
	s, r := governorPublicWorksFixture(t, 12, 1, 5, false)
	nationForID(&s, nationForPlayer(s, governorWorksActor)).NativeEconomy.Gaia = nil
	if err := nativeSourceCreateImprovementInputs(s, governorWorksActor, r); err == nil {
		t.Fatal("missing Gaia history was accepted as a known inactive branch")
	}
}

func TestCreateImprovementRechecksReserveBeforeDebit(t *testing.T) {
	s, r := governorPublicWorksFixture(t, 12, 1, 5, false)
	events, err := nativeSourceTilePlacement(context.Background(), s, governorWorksActor, r)
	if err != nil || len(events) != 1 {
		t.Fatalf("expected one funded proposal: %v/%v", events, err)
	}
	n := nationForID(&s, nationForPlayer(s, governorWorksActor))
	n.PublicWorks = 6 // Earlier accepted spending leaves exactly price plus reserve.
	session := nativeSourceResolutionSession{state: &s, runtime: r, actor: governorWorksActor, ctx: context.Background()}
	if err := session.createNativeGovernorImprovement(events[0]); err != nil {
		t.Fatal(err)
	}
	if n.PublicWorks != 6 || len(s.Overlays) != 0 {
		t.Fatal("queued placement spent below its strategic reserve")
	}
}

func TestPlaceTileImprovementsCanPrioritizeARealIntercityRoad(t *testing.T) {
	s, r := governorPublicWorksFixture(t, 12, 1, 5, true)
	session := nativeSourceResolutionSession{state: &s, runtime: r, actor: governorWorksActor, ctx: context.Background(), purpose: nativeParticipantExecute}
	if ok, err := session.checkRoadPriorities(); err != nil || !ok {
		t.Fatalf("multi-city BeginRoads: %v/%v", ok, err)
	}
	if ok, err := session.checkGaiaPlacement(); err != nil || !ok {
		t.Fatalf("BeginGaia: %v/%v", ok, err)
	}
	checkGovernorWorksEvent(t, s, r, "t1", "ROAD")
	finishGovernorWorksBegin(t, &session)
	if admitted, err := session.runInline(); err != nil || admitted != nil {
		t.Fatalf("road CreateImprovement tail: %v/%v", admitted, err)
	}
	if err := session.insert(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventBeginImprovements, Actor: governorWorksActor}); err != nil {
		t.Fatal(err)
	}
	if cost, known := terrainCost(s, r, "t1"); !known || cost != 25 || nationForID(&s, nationForPlayer(s, governorWorksActor)).PublicWorks != 9 {
		t.Fatalf("paid road didn't complete at the selected movement cost: %d/%v", cost, known)
	}
	if goals, err := nativeSourceTilePlacement(session.ctx, s, governorWorksActor, r); err != nil || len(goals) != 1 || r.NativePublicWorks.Records[goals[0].ImprovementSourceIndex-1].ID != "DUP" {
		t.Fatalf("already-connected cities should not propose a duplicate road: %v/%v", goals, err)
	}
}

func TestCreateImprovementDoesNotSpendOnStaleForeignTile(t *testing.T) {
	s, r := governorPublicWorksFixture(t, 12, 1, 5, false)
	session := nativeSourceResolutionSession{state: &s, runtime: r, actor: governorWorksActor, ctx: context.Background(), purpose: nativeParticipantExecute}
	if ok, err := session.checkRoadPriorities(); err != nil || !ok {
		t.Fatalf("BeginRoads: %v/%v", ok, err)
	}
	if ok, err := session.checkGaiaPlacement(); err != nil || !ok {
		t.Fatalf("BeginGaia: %v/%v", ok, err)
	}
	checkGovernorWorksEvent(t, s, r, "t1", "DUP")
	finishGovernorWorksBegin(t, &session)
	s.Tiles[1].OwnerID, s.Tiles[1].InfluenceCityID = "destination-owner", "third-destination"
	if admitted, err := session.runInline(); err != nil || admitted != nil {
		t.Fatalf("stale CreateImprovement: %v/%v", admitted, err)
	}
	if n := nationForID(&s, nationForPlayer(s, governorWorksActor)); n.PublicWorks != 12 || len(s.Overlays) != 0 || len(s.NativeSourceTurn.Events.Queue) != 0 {
		t.Fatal("stale target wasn't consumed without building or paying")
	}
}

func TestCreateImprovementCanCancelTheActualPendingCellObject(t *testing.T) {
	s, r := governorPublicWorksFixture(t, 12, 1, 5, false)
	session := nativeSourceResolutionSession{state: &s, runtime: r, actor: governorWorksActor, ctx: context.Background(), purpose: nativeParticipantExecute}
	if ok, err := session.checkRoadPriorities(); err != nil || !ok {
		t.Fatalf("BeginRoads: %v/%v", ok, err)
	}
	if ok, err := session.checkGaiaPlacement(); err != nil || !ok {
		t.Fatalf("BeginGaia: %v/%v", ok, err)
	}
	finishGovernorWorksBegin(t, &session)
	if admitted, err := session.runInline(); err != nil || admitted != nil {
		t.Fatalf("CreateImprovement tail: %v/%v", admitted, err)
	}
	if err := removePhysicalOverlays(&s, func(o TileOverlay) bool { return o.TileID == "t1" }); err != nil {
		t.Fatal(err)
	}
	cell, err := SourceCellObjects(s, "t1")
	if err != nil || len(cell.Objects) != 0 || len(s.Overlays) != 0 {
		t.Fatalf("removed project left an orphaned cell pool handle: %+v/%v", cell.Objects, err)
	}
	n := nationForID(&s, nationForPlayer(s, governorWorksActor))
	if n.PublicWorks != 8 || n.NativeEconomy.TerrainWork.NextSerial != 2 {
		t.Fatal("removal refunded paid work or rewound its genuine allocator")
	}
}

func TestPlaceTileImprovementsIgnoresRememberedAndForeignCells(t *testing.T) {
	s, r := governorPublicWorksFixture(t, 12, 2, 5, false)
	city, _ := cityByID(s, "source")
	city.NativeEconomy.Size = &NativeCitySizeState{Version: NativeCitySizeVersion, VisionAdded: true, VisionRadius: 1}
	visible := MovementSight(s, governorWorksActor, true)
	if !visible["t1"] || visible["t2"] {
		t.Fatal("fixture needs a current near and unseen far tile", visible)
	}
	remembered := false
	for _, observed := range s.Fog {
		remembered = remembered || (observed.TileID == "t2" && observed.PlayerID == governorWorksActor)
	}
	if !remembered {
		t.Fatal("the farther tile must be in fog memory")
	}
	s.Tiles[1].OwnerID, s.Tiles[1].InfluenceCityID = "destination-owner", "third-destination"
	if goals, err := nativeSourceTilePlacement(context.Background(), s, governorWorksActor, r); err != nil || len(goals) != 0 {
		t.Fatalf("used a currently foreign or only remembered tile: %v/%v", goals, err)
	}
}
