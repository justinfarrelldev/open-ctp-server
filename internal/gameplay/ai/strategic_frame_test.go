package ai

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
	"reflect"
	"strings"
	"testing"
)

func strategicFrameFixture(t *testing.T) (ControllerInput, *rules.OriginalAIProgram) {
	t.Helper()
	program := strategicPolicyProgram(t, false)
	in := ControllerInput{GameID: 44, Version: engine.AIControllerVersion, RulesHash: strings.Repeat("a", 64), CatalogHash: program.ContentHash()}
	in.Projection = visibility.Projection{ViewerPlayerID: "own", Revision: 9, Turn: 76, Contract: &visibility.ContractProjection{Version: 2}, World: &visibility.WorldProjection{Width: 3, Height: 1}, Players: []visibility.PlayerIdentity{{ID: "own"}, {ID: "enemy"}}, Rules: &visibility.RulesProjection{ContentHash: in.RulesHash, WarHistoryVersion: rules.OriginalWarHistoryVersion, Units: []rules.RuntimeUnitDefinition{{ID: "U", Attack: 1, Health: 1, Firepower: 1}}, NativeConnectivity: &rules.RuntimeNativeConnectivity{Version: rules.OriginalNativeConnectivityVersion}}, Diplomacy: &visibility.DiplomacyProjection{OwnWars: &visibility.OwnWarProjection{Version: rules.OriginalWarHistoryVersion, Complete: true}}, Tiles: []visibility.TileProjection{{ID: "home", X: 0, Observed: 76, NativeConnectivity: &rules.NativeConnectivityCell{Version: rules.OriginalNativeConnectivityVersion, Movement: rules.NativeMoveLand}}, {ID: "seen", X: 1, Observed: 76, NativeConnectivity: &rules.NativeConnectivityCell{Version: rules.OriginalNativeConnectivityVersion, Movement: rules.NativeMoveLand}}, {ID: "coast", X: 2, Observed: 76, NativeConnectivity: &rules.NativeConnectivityCell{Version: rules.OriginalNativeConnectivityVersion, Movement: rules.NativeMoveSea}}}}
	return in, program
}

// sstateevent and MapAnalysis::BeginTurn, fixed turn76/revision9, no RNG/memory:
// known own zero nukes, no wars, no cities, no contacts gives DEFENSE_NONE;
// catalog Minimal -> EXPLORE_NEAR and compact spacing5, never caller booleans.
func TestStrategicFrameActualDTOToOriginalSelection(t *testing.T) {
	in, program := strategicFrameFixture(t)
	frame, err := ObserveStrategicFrame(context.Background(), in, nil)
	if err != nil || !frame.WarCountKnown || frame.Facts.AtWarCount != 0 || frame.Facts.OwnNuclearCount == nil || *frame.Facts.OwnNuclearCount != 0 || frame.Facts.MaximumThreat == nil || *frame.Facts.MaximumThreat != 0 {
		t.Fatalf("frame %+v/%v", frame, err)
	}
	policy, known, err := ComposeObservedStrategicPolicy(context.Background(), in, program, "PERSONALITY_LEADER", nil)
	if err != nil || !known || policy.Selection.Incomplete {
		t.Fatalf("policy %+v/%v/%v", policy, known, err)
	}
	if value, ok := policy.Strategy.Scalar("MinSettleDistance"); !ok || value != "5" {
		t.Fatal("produced facts did not reach real source composition")
	}
	if !reflect.DeepEqual(policy.Selection.States, []retail.StrategicState{{Strategy: "STRATEGY_DEFENSE_NONE", Priority: 800}, {Strategy: "STRATEGY_EXPLORE_NEAR", Priority: 1000}, {Strategy: "STRATEGY_SETTLE_COMPACT", Priority: 1100}}) {
		t.Fatal(policy.Selection)
	}
	in.Projection.Diplomacy.OwnWars = nil
	_, known, err = ComposeObservedStrategicPolicy(context.Background(), in, program, "PERSONALITY_LEADER", nil)
	if err != nil || known {
		t.Fatal("missing own wars became peace", err)
	}
}
func TestStrategicFrameOwnSummaryKeepsNativeCityMetricsUnknown(t *testing.T) {
	in, _ := strategicFrameFixture(t)
	in.Projection.Cities = []visibility.CityProjection{{ID: "own-city", OwnerID: "own", TileID: "home", Observed: 76, Population: 7, Yields: &engine.Yield{Production: 999, Gold: 888}}, {ID: "foreign", OwnerID: "enemy", TileID: "seen", Observed: 76, Population: 900000, Yields: &engine.Yield{Production: 123}}}
	f, err := ObserveStrategicFrame(context.Background(), in, nil)
	if err != nil || !f.Empire.PopulationKnown || f.Empire.Population != 7 || f.Empire.CityCount != 1 || len(f.Analysis.Cities) != 2 || f.Analysis.Cities[0].Value != nil || f.Analysis.Cities[0].Metrics != nil {
		t.Fatalf("native city getters guessed from foreign/gross-incompatible DTO %+v/%v", f, err)
	}
	if f.Facts.AverageSettledContinentSize == nil || *f.Facts.AverageSettledContinentSize != 2 {
		t.Fatal("source settled-continent average", f.Facts)
	}
	in.Projection.Cities[0].Stale = true
	f, err = ObserveStrategicFrame(context.Background(), in, nil)
	if err != nil || f.Empire.PopulationKnown {
		t.Fatal("stale own city certified complete", err)
	}
}

func TestNativeMapStrategicContactAndPartialContinent(t *testing.T) {
	in, _ := strategicFrameFixture(t)
	p := &in.Projection
	p.World.Width = 4
	p.Tiles = p.Tiles[:2]
	p.Cities = []visibility.CityProjection{{ID: "city", OwnerID: "own", TileID: "home", Observed: p.Turn, Population: 1}}
	p.Diplomacy.Relations = []visibility.DiplomacyRelationProjection{{TargetPlayerID: "enemy"}}
	p.Rules.Units[0].OriginalClass = &rules.RuntimeUnitClass{Version: rules.OriginalUnitClassVersion, Nuclear: true}
	p.Units = []visibility.UnitProjection{{ID: "detected", OwnerID: "enemy", TypeID: "U", TileID: "seen"}}
	ref := engine.NativeSourceCallbackReference{Actor: "own", Callback: engine.NativeSourceCallbackMapAnalysis}
	in.SourceCallback = &ref
	m, err := produceNativeSourceMap(context.Background(), in, ref)
	if err != nil {
		t.Fatal(err)
	}
	if m.AverageSettledContinentSize != nil || m.ObservedSettledContinentSize == nil || *m.ObservedSettledContinentSize != 2 {
		t.Fatalf("incomplete two-cell landmass: %+v", m)
	}
	for _, peer := range m.PeerTotals {
		if peer.PlayerID == "enemy" && peer.ObservedNuclearWeapons != nil && *peer.ObservedNuclearWeapons == 1 && peer.Estimated {
			return
		}
	}
	t.Fatal("lost peaceful contact's detected arsenal", m.PeerTotals)
}
