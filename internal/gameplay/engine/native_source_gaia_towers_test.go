package engine

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestBuildProcessingTowersUsesRetailTerrainTerms(t *testing.T) {
	path := filepath.Join("..", "..", "..", "ctp2", "ctp2_released_game", "ctp2_data", "default", "gamedata", "tileimp.txt")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	records, err := rules.ParseRetailRawRecords("tileimp.txt", raw, rules.RetailCatalog{Kind: "terrain_improvement", Prefixes: []string{"TILEIMP_"}})
	if err != nil {
		t.Fatal(err)
	}
	towerRecords := slices.DeleteFunc(records, func(record rules.RetailRawRecord) bool { return record.ID != "TILEIMP_PROCESSING_TOWER" })
	works, err := rules.ImportNativePublicWorks(towerRecords)
	if err != nil {
		t.Fatal(err)
	}
	effect, supported := nativeGaiaTowerEffect(&rules.RuntimeRules{NativePublicWorks: works}, "TILEIMP_PROCESSING_TOWER", "TERRAIN_PLAINS")
	if !supported || effect.Cost != 3000 || effect.Turns != 5 || effect.EnableAdvance != "ADVANCE_GAIA_CONTROLLER" || effect.VisionRange != 2 || effect.RadarRange != 2 {
		t.Fatalf("released plains tower does not have the supported paid installation effect: %+v/%v", effect, supported)
	}
}

func TestBuildProcessingTowersCreatesPaidWorkAndCompletesInstallation(t *testing.T) {
	s, r := governorPublicWorksFixture(t, 3000, 0, 4, false)
	actor := governorWorksActor
	s.Tiles[1].InfluenceCityID = "" // A tower needs ownership, not governor influence.
	nation := func() *Nation { return nationForID(&s, nationForPlayer(s, actor)) }
	nation().Advances = append(nation().Advances, "ADVANCE_TOWERS")
	rng := append([]RNGDomainState(nil), s.RNG...)
	retailRNG := s.RetailRNG
	if retailRNG != nil {
		snapshot := *retailRNG
		retailRNG = &snapshot
	}
	session := nativeSourceResolutionSession{state: &s, runtime: r, actor: actor, ctx: context.Background(), purpose: nativeParticipantExecute}
	if ok, err := session.checkRoadPriorities(); err != nil || !ok {
		t.Fatalf("BeginRoads: %v/%v", ok, err)
	}
	if ok, err := session.checkGaiaPlacement(); err != nil || !ok {
		t.Fatalf("tower BeginGaia: %v/%v", ok, err)
	}
	checkGovernorWorksEvent(t, s, r, "t1", "TILEIMP_TOWER")
	if nation().PublicWorks != 3000 || len(s.Overlays) != 0 || nation().NativeEconomy.Gaia.Towers != 0 {
		t.Fatal("BeginGaia built, paid for, or counted a proposal")
	}
	finishGovernorWorksBegin(t, &session)
	reload := func() {
		t.Helper()
		raw, err := CanonicalStateJSON(s)
		if err != nil {
			t.Fatal(err)
		}
		s, err = DecodeCanonicalStateJSON(raw)
		if err != nil {
			t.Fatal(err)
		}
	}
	reload()
	if _, err := session.runInline(); err != nil {
		t.Fatal(err)
	}
	if nation().PublicWorks != 0 || len(s.Overlays) != 1 || s.Overlays[0].Remaining != 2 || !s.Overlays[0].NativeWork.Started || s.Overlays[0].NativeWork.MaterialCost != 3000 {
		t.Fatalf("CreateImprovement did not create and charge actual work: %+v", s.Overlays)
	}
	workID := s.Overlays[0].ID
	if cell, err := SourceCellObjects(s, "t1"); err != nil || len(cell.Objects) != 1 || cell.Objects[0] != (NativeCellObject{Kind: NativeCellObjectTerrainImprovement, ID: workID}) {
		t.Fatalf("wrong pending cell object: %+v/%v", cell, err)
	}
	if err := session.insert(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventBeginImprovements, Actor: actor}); err != nil {
		t.Fatal(err)
	}
	if s.Overlays[0].Remaining != 1 || nation().NativeEconomy.Gaia.Towers != 0 || MovementSight(s, actor, false)["t3"] {
		t.Fatal("a single tick installed a two-turn tower")
	}
	// Stop at the actual AddTurn -> Complete boundary, including reload.
	session.processing = true
	if err := session.insert(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventBeginImprovements, Actor: actor}); err != nil {
		t.Fatal(err)
	}
	if err := beginNativeSourceEvent(&s); err != nil {
		t.Fatal(err)
	}
	if err := session.runNativeSourceImprovements(); err != nil {
		t.Fatal(err)
	}
	if err := beginNativeSourceEvent(&s); err != nil {
		t.Fatal(err)
	}
	if err := session.runNativeSourceImprovementProgress(); err != nil {
		t.Fatal(err)
	}
	reload()
	if w := s.Overlays[0]; w.Remaining != 0 || !w.NativeWork.Pending || w.NativeWork.CompleteSerial == 0 || nation().NativeEconomy.Gaia.Coverage != 0 || MovementSight(s, actor, false)["t3"] {
		t.Fatal("zero remaining time granted effects before ImprovementComplete")
	}
	gaia := *nation().NativeEconomy.Gaia
	if err := recomputeNativeGaiaCoverage(s, actor, &gaia, r); err != nil || gaia.Towers != 0 || gaia.Coverage != 0 {
		t.Fatalf("coverage recompute counted work not yet installed: %+v/%v", gaia, err)
	}
	if !nativeSourceCityWorldImprovementsSupported(s, r) {
		t.Fatal("pending towers must not block ordinary city turns")
	}
	session.processing = false
	if _, err := session.runInline(); err != nil {
		t.Fatal(err)
	}
	reload()
	cell, err := SourceCellObjects(s, "t1")
	tile, _ := tileByID(s, "t1")
	if err != nil || len(cell.Objects) != 1 || cell.Objects[0] != (NativeCellObject{Kind: NativeCellObjectDBImprovement, ID: "TILEIMP_TOWER"}) || !tile.NativeEnvironment.Categories.Installation {
		t.Fatalf("wrong installed cell: %+v/%v", cell, err)
	}
	if len(s.Overlays) != 1 || s.Overlays[0].ID != workID || s.Overlays[0].NativeWork.Pending || !MovementSight(s, actor, false)["t3"] {
		t.Fatalf("missing real completed installation and its sight: %+v", s.Overlays)
	}
	if g := nation().NativeEconomy.Gaia; g.Towers != 1 || g.Coverage != .75 || g.CompletedTurn != -1 || nation().PublicWorks != 0 {
		t.Fatalf("wrong completed coverage, countdown, or material balance: %+v", g)
	}
	if !reflect.DeepEqual(rng, s.RNG) || !reflect.DeepEqual(retailRNG, s.RetailRNG) {
		t.Fatal("installing a tower consumed RNG")
	}
	if err := removePhysicalOverlays(&s, func(o TileOverlay) bool { return o.ID == workID }); err != nil {
		t.Fatal(err)
	}
	reload()
	tile, _ = tileByID(s, "t1")
	if tile.NativeEnvironment.Categories.Installation || len(tile.NativeCellObjects.Objects) != 0 || nation().NativeEconomy.Gaia.Towers != 0 || MovementSight(s, actor, false)["t3"] {
		t.Fatal("tower teardown left installed effects")
	}

}

func TestBuildProcessingTowersSkipsFogAndRejectsStalePlacement(t *testing.T) {
	for _, tc := range []struct {
		name       string
		materials  int
		owned      bool
		wantEvent  bool
		staleFunds bool
	}{
		{"remembered-owned-and-visible-foreign", 3000, false, false, false},
		{"insufficient-materials", 2999, true, false, false},
		{"ownership-lost-before-tail", 3000, true, true, false},
		{"materials-spent-before-tail", 3000, true, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, r := governorPublicWorksFixture(t, tc.materials, 2, 5, false)
			actor := governorWorksActor
			nation := func() *Nation { return nationForID(&s, nationForPlayer(s, actor)) }
			nation().Advances = append(nation().Advances, "ADVANCE_TOWERS")
			removeCityByID(&s, "third-destination")
			s.Tiles[2].OwnerID, s.Tiles[2].InfluenceCityID = "", ""
			s.Tiles[3].OwnerID, s.Tiles[3].InfluenceCityID = actor, ""
			if !tc.owned {
				s.Tiles[1].OwnerID, s.Tiles[1].InfluenceCityID = "destination-owner", ""
			}
			remembered := slices.ContainsFunc(s.Fog, func(tile FogObservation) bool { return tile.PlayerID == actor && tile.TileID == "t3" })
			if !remembered || MovementSight(s, actor, false)["t3"] {
				t.Fatal("fixture's owned tile must be remembered but not currently visible")
			}
			session := nativeSourceResolutionSession{state: &s, runtime: r, actor: actor, ctx: context.Background(), purpose: nativeParticipantExecute}
			if ok, err := session.checkRoadPriorities(); err != nil || !ok {
				t.Fatalf("BeginRoads: %v/%v", ok, err)
			}
			if ok, err := session.checkGaiaPlacement(); err != nil || !ok {
				t.Fatalf("tower BeginGaia: %v/%v", ok, err)
			}
			if tc.wantEvent {
				checkGovernorWorksEvent(t, s, r, "t1", "TILEIMP_TOWER")
			} else if len(s.NativeSourceTurn.Events.Queue) != 0 {
				t.Fatalf("queued work for an ineligible target/budget: %+v", s.NativeSourceTurn.Events.Queue)
			}
			finishGovernorWorksBegin(t, &session)
			if tc.staleFunds {
				nation().PublicWorks--
			} else {
				s.Tiles[1].OwnerID, s.Tiles[1].InfluenceCityID = "destination-owner", ""
			}
			balance := nation().PublicWorks
			if _, err := session.runInline(); err != nil {
				t.Fatal(err)
			}
			if nation().PublicWorks != balance || len(s.Overlays) != 0 {
				t.Fatal("spent public works without a current eligible placement")
			}
		})
	}
}

func TestBuildProcessingTowersResumesRoadsAfterMeetingTowerGoal(t *testing.T) {
	s, r := governorPublicWorksFixture(t, 12, 1, 5, true)
	actor := governorWorksActor
	n := nationForID(&s, nationForPlayer(s, actor))
	n.Advances = append(n.Advances, "ADVANCE_TOWERS")
	n.NativeEconomy.Gaia.Towers = 3
	n.NativeEconomy.Gaia.Coverage = 1
	session := nativeSourceResolutionSession{state: &s, runtime: r, actor: actor, ctx: context.Background(), purpose: nativeParticipantExecute}
	if ok, err := session.checkRoadPriorities(); err != nil || !ok {
		t.Fatal(err)
	}
	if ok, err := session.checkGaiaPlacement(); err != nil || !ok {
		t.Fatal(err)
	}
	checkGovernorWorksEvent(t, s, r, "t1", "ROAD")
}
