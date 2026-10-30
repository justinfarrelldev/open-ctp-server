package ai

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
	"reflect"
	"testing"
)

func TestStrategicFrameMissingWarCannotAdvanceEvenThroughRawFacts(t *testing.T) {
	in, program := strategicFrameFixture(t)
	in.Projection.Diplomacy.OwnWars = nil
	frame, err := ObserveStrategicFrame(context.Background(), in, nil)
	if err != nil {
		t.Fatal(err)
	}
	retained, _, err := InitializeOriginalStrategicPolicy(context.Background(), program, "PERSONALITY_LEADER")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := AdvanceOriginalStrategicPolicy(context.Background(), program, retained, frame.Facts); err == nil {
		t.Fatal("unknown war roster advanced retained strategy through exported facts")
	}
}
func TestStrategicFrameThreatMatchesSourceActorMaximaNotGlobalPeak(t *testing.T) {
	in, _ := strategicFrameFixture(t)
	p := &in.Projection
	p.Players = append(p.Players, visibility.PlayerIdentity{ID: "enemy2"})
	p.Diplomacy.Relations = []visibility.DiplomacyRelationProjection{{TargetPlayerID: "enemy"}, {TargetPlayerID: "enemy2"}}
	p.Diplomacy.OwnWars.Wars = []visibility.OwnWarClockProjection{{TargetPlayerID: "enemy"}, {TargetPlayerID: "enemy2"}}
	p.Rules.Units[0].Attack = 7
	p.Rules.Units[0].Health = 2
	p.Units = []visibility.UnitProjection{{ID: "a", TypeID: "U", OwnerID: "enemy", TileID: "home"}, {ID: "b", TypeID: "U", OwnerID: "enemy", TileID: "home"}, {ID: "c", TypeID: "U", OwnerID: "enemy2", TileID: "coast"}}
	frame, err := ObserveStrategicFrame(context.Background(), in, nil)
	if err != nil {
		t.Fatal(err)
	}
	if frame.ObservedThreatEstimate != 42 || frame.Facts.MaximumThreat != nil || !frame.Facts.Incomplete {
		t.Fatal("observed28+14 estimate or actual-threat uncertainty lost", frame)
	}
	model, err := retail.NewObserverAnalysis(context.Background(), frame.Analysis)
	if err != nil {
		t.Fatal(err)
	}
	if model.Maxima().Threat != 42 {
		t.Fatal("literal source nonnegative overlap28+14 disagrees with full fields")
	}
	// Coarse server regard is not the native source threshold; nonwar force must
	// remain explicitly uncertain rather than silently neutral/missing influence.
	p.Diplomacy.OwnWars.Wars = nil
	other, err := ObserveStrategicFrame(context.Background(), in, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !other.AnalysisIncomplete || !other.Facts.Incomplete {
		t.Fatal("missing numeric regard became complete neutral")
	}
	p.Rules.Units[0].Attack = 7
	p.Units[0].Attack = 9000
	p.Units[0].Health = 1
	same, err := ObserveStrategicFrame(context.Background(), in, nil)
	if err != nil || !reflect.DeepEqual(other, same) {
		t.Fatal("private foreign combat modifier replaced GetArmyStrength base getter", err)
	}
}
func TestStrategicFrameBarbarianPolicyDoesNotDemandUnusedDynamicDTOs(t *testing.T) {
	in, program := strategicFrameFixture(t)
	in.Projection.Diplomacy = nil
	in.Projection.World = nil
	in.Projection.Players = nil
	in.Projection.Contract = nil
	policy, complete, err := ComposeObservedStrategicPolicy(context.Background(), in, program, "PERSONALITY_ZERO", nil)
	if err != nil || !complete || policy.Selection.Base != "STRATEGY_BARBARIAN" || len(policy.Selection.States) != 0 {
		t.Fatalf("source ordinal0 incorrectly demanded unused dynamic intelligence: %+v/%v/%v", policy, complete, err)
	}
}

func TestStrategicFrameCancellationAndForeignCatalogDemandAdmission(t *testing.T) {
	in, _ := strategicFrameFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ObserveStrategicFrame(ctx, in, nil); err == nil {
		t.Fatal("canceled source frame returned success")
	}
	if _, _, err := ComposeObservedStrategicPolicy(context.Background(), in, strategicProductionProgram(t), "LEADER", nil); err == nil {
		t.Fatal("foreign source catalog admitted")
	}
	in.Projection.Rules.NativeConnectivity = &rules.RuntimeNativeConnectivity{Version: "future"}
	if _, err := ObserveStrategicFrame(context.Background(), in, nil); err == nil {
		t.Fatal("future source geometry pin admitted")
	}
}
