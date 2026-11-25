package ai

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func observedForceFixture() visibility.Projection {
	return visibility.Projection{ViewerPlayerID: "own", World: &visibility.WorldProjection{MinX: -2, MinY: -1, Width: 4, Height: 3, WrapX: true}, Tiles: []visibility.TileProjection{{ID: "origin", X: -2, Y: -1}, {ID: "foreign", X: 1, Y: 1}}, Rules: &visibility.RulesProjection{Units: []rules.RuntimeUnitDefinition{{ID: "carrier", Attack: 99, Health: 10, Firepower: 2, ProductionCost: 90}, {ID: "cargo", Attack: 5, Ranged: 2, Health: 4, Firepower: 2, ProductionCost: 40}, {ID: "foreign", Attack: 3, Ranged: 1, Health: 10, Firepower: 2, ProductionCost: 80}}}, Units: []visibility.UnitProjection{
		{ID: "ship", TypeID: "carrier", OwnerID: "own", TileID: "origin", Attack: 99, Health: 1, Firepower: 2},
		{ID: "cargo", TypeID: "cargo", OwnerID: "own", TileID: "origin", TransportID: "ship", Attack: 5, Ranged: 2, Health: 4, Firepower: 2},
		{ID: "visible-enemy", TypeID: "foreign", OwnerID: "enemy", TileID: "foreign"},
	}}
}
func TestObserveAnalysisForcesUsesNativeRecordStatsNotCombatContextCounters(t *testing.T) {
	input := observedForceFixture()
	input.Units[1].Attack = 999
	input.Units[1].Ranged = 777
	input.Units[1].Firepower = 99
	snapshot, err := ObserveAnalysisForces(context.Background(), input, 1)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Forces[0].Attack != 40 || snapshot.Forces[0].Ranged != 16 {
		t.Fatalf("MapAnalysis::BeginTurn -> ArmyData::GetArmyStrength reads Unit::GetAttack/record ranged/firepower, not combat context: %+v", snapshot.Forces[0])
	}
}

func TestObserveAnalysisForcesUsesOwnCargoHealthAndPublicForeignEstimates(t *testing.T) {
	// Source: ArmyData::GetArmyStrength. AI-018 uses cargo's own HP instead of
	// carrier HP; nonempty loaded-carrier semantics otherwise remain source-like.
	// AI-001: foreign strength is public-type estimation, never hidden live HP.
	input := observedForceFixture()
	snapshot, err := ObserveAnalysisForces(context.Background(), input, 1)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Grid.Width != 4 || snapshot.Grid.Height != 3 || !snapshot.Grid.WrapX {
		t.Fatalf("public geometry=%+v", snapshot.Grid)
	}
	if len(snapshot.Forces) != 2 {
		t.Fatalf("contributions=%+v", snapshot.Forces)
	}
	cargo, enemy := snapshot.Forces[0], snapshot.Forces[1]
	if cargo.ID != "cargo" || cargo.Attack != 40 || cargo.Ranged != 16 || cargo.Value != 40 || cargo.Estimated || cargo.X != 0 || cargo.Y != 0 {
		t.Fatalf("cargo own-health contribution=%+v", cargo)
	}
	if enemy.Attack != 60 || enemy.Ranged != 20 || enemy.Value != 80 || !enemy.Estimated || enemy.X != 3 || enemy.Y != 2 {
		t.Fatalf("public enemy estimate=%+v", enemy)
	}
	// A narrower viewer DTO would omit these private enemy counters. Even if a
	// future caller erroneously fills them, the producer must not consume them.
	input.Units[2].Health = 1
	input.Units[2].Attack = 999
	input.Units[2].Firepower = 999
	second, err := ObserveAnalysisForces(context.Background(), input, 1)
	if err != nil || !reflect.DeepEqual(snapshot, second) {
		t.Fatal("foreign private counters changed public estimate")
	}
	input.Units[0].Health = 10
	third, err := ObserveAnalysisForces(context.Background(), input, 1)
	if err != nil || !reflect.DeepEqual(snapshot, third) {
		t.Fatal("carrier HP changed cargo strength")
	}
}
func TestObserveAnalysisForcesRejectsUnknownPublicHealthAndOverflow(t *testing.T) {
	for _, change := range []func(*visibility.Projection){
		func(p *visibility.Projection) { p.Rules.Units[2].Health = 0 },
		func(p *visibility.Projection) { p.Units[1].Attack = int(^uint(0) >> 1); p.Units[1].Health = 2 },
		func(p *visibility.Projection) { p.Units[1].Health = -1 },
		func(p *visibility.Projection) { p.Units[1].Firepower = -1 },
	} {
		p := observedForceFixture()
		change(&p)
		if _, err := ObserveAnalysisForces(context.Background(), p, 1); err == nil {
			t.Fatal("unknown/invalid/overflowing force statistics accepted")
		}
	}
}

func TestObserveAnalysisForcesCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ObserveAnalysisForces(ctx, observedForceFixture(), 1); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled producer=%v", err)
	}
}

func TestObserveAnalysisForcesMissingDataAndSpace(t *testing.T) {
	for _, change := range []func(*visibility.Projection){
		func(p *visibility.Projection) { p.ViewerPlayerID = "" }, func(p *visibility.Projection) { p.World = nil }, func(p *visibility.Projection) { p.Rules = nil },
		func(p *visibility.Projection) { p.Units[2].TypeID = "missing" }, func(p *visibility.Projection) { p.Units[1].TransportID = "missing" },
		func(p *visibility.Projection) { p.Units[1].Attack = -1 }, func(p *visibility.Projection) { p.Tiles[0].X = 999 },
		func(p *visibility.Projection) { p.Units = append(p.Units, p.Units[0]) },
	} {
		p := observedForceFixture()
		change(&p)
		if _, err := ObserveAnalysisForces(context.Background(), p, 1); err == nil {
			t.Fatal("invalid/missing force data fabricated")
		}
	}
	p := observedForceFixture()
	p.Units[0].InSpace = true
	p.Units[1].InSpace = true
	snapshot, err := ObserveAnalysisForces(context.Background(), p, 1)
	if err != nil || len(snapshot.Forces) != 1 || snapshot.Forces[0].ID != "visible-enemy" {
		t.Fatalf("space units in ground field=%+v %v", snapshot, err)
	}
}

func TestObserveAnalysisForcesTracksDisclosedUnitWithoutTerrainSight(t *testing.T) {
	p := observedForceFixture()
	p.Turn = 4
	p.Rules.NativeMapSharingVersion = rules.NativeMapSharingVersion
	p.Tiles = p.Tiles[:1]
	p.Units[2].MapIntelligence = &engine.NativeMapUnitIntelligence{Version: rules.NativeMapSharingVersion, GrantedTurn: 3, X: p.World.MinX + 2, Y: p.World.MinY + 1}
	f, err := ObserveAnalysisForces(context.Background(), p, 1)
	if err != nil || !f.Forces[1].Estimated || f.Forces[1].X != 2 || f.Forces[1].Y != 1 {
		t.Fatal(f, err)
	}
}

func TestObserveAnalysisForcesLocatesDetectedUnitWithoutTerrain(t *testing.T) {
	p := observedForceFixture()
	p.Tiles = p.Tiles[:1]
	p.Units[2].DetectedPosition = &[2]int{0, 0}
	f, err := ObserveAnalysisForces(context.Background(), p, 1)
	if err != nil || !f.Forces[1].Estimated || f.Forces[1].X != 2 || f.Forces[1].Y != 1 {
		t.Fatal(f, err)
	}
}
