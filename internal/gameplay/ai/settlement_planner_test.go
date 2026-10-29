package ai

import (
	"context"
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func settlementControllerFixture() ControllerInput {
	p := settlementProjectionFixture()
	p.Rules.ContentHash = strings.Repeat("a", 64)
	p.Revision = 1
	p.Turn = 1
	p.Cities = []visibility.CityProjection{{ID: "home", OwnerID: "own", TileID: "4,4", Population: 5}}
	p.Rules.CityTerritory.Sizes = []rules.RuntimeCityInfluenceSize{{ID: "small", Population: 5, IntRadius: 0, SquaredRadius: 0}, {ID: "grown", Population: 20, IntRadius: 1, SquaredRadius: 1}}
	return ControllerInput{GameID: 44, Version: engine.AIControllerVersion, RulesHash: p.Rules.ContentHash, CatalogHash: strings.Repeat("b", 64), Projection: p}
}
func TestObservedSettlementPlannerSourceHistoryAndQueryChronology(t *testing.T) {
	// Source CtpAi city-create/grow callbacks -> HandleCityGrowth -> own bbox;
	// GetSettleTargets expands a COPY by10. Never persist/repeat that expansion.
	input := settlementControllerFixture()
	policy := retail.SettlementPolicy{MinimumScore: 60, MinimumDistance: 4}
	plan, err := PlanObservedSettlement(context.Background(), input, nil, policy)
	if err != nil {
		t.Fatal(err)
	}
	if !plan.Memory.Bounds.Initialized || plan.Memory.Bounds.XStart != 4 || plan.Memory.Bounds.XLength != 0 || len(plan.Memory.Cities) != 1 {
		t.Fatalf("source initial city bounds=%+v", plan.Memory)
	}
	var ids []string
	for _, target := range plan.Selection.Targets {
		ids = append(ids, target.ID)
	}
	if !reflect.DeepEqual(ids, []string{"4,2", "4,6"}) || plan.Selection.Targets[0].Value != 70 || plan.Selection.Targets[1].Value != 68 {
		t.Fatalf("complete source settlement selection=%+v", plan.Selection)
	}
	repeated, err := PlanObservedSettlement(context.Background(), input, &plan.Memory, policy)
	if err != nil || !reflect.DeepEqual(repeated, plan) {
		t.Fatal("same revision repeated query expanded/changed history")
	}
	original, _ := json.Marshal(plan.Memory)
	input.Projection.Revision++
	input.Projection.Cities[0].Population = 6
	grown, err := PlanObservedSettlement(context.Background(), input, &plan.Memory, policy)
	if err != nil {
		t.Fatal(err)
	}
	// IntRadius1 is rounded up to even2 for source city bounding rectangles.
	if grown.Memory.Bounds.XStart != 2 || grown.Memory.Bounds.XLength != 4 || grown.Memory.Bounds.YStart != 2 || grown.Memory.Bounds.YLength != 4 {
		t.Fatalf("source grown-city bbox=%+v", grown.Memory.Bounds)
	}
	after, _ := json.Marshal(plan.Memory)
	if string(original) != string(after) {
		t.Fatal("planning mutated previous durable history")
	}
	input.Projection.Revision++
	input.Projection.Cities = nil
	removed, err := PlanObservedSettlement(context.Background(), input, &grown.Memory, policy)
	if err != nil {
		t.Fatal(err)
	}
	if len(removed.Memory.Cities) != 0 || removed.Memory.Bounds != grown.Memory.Bounds {
		t.Fatal("known city removal contracted source historical empire extent")
	}
}
func TestObservedSettlementPlannerInitialArmyOnlyAndOwnCityEvents(t *testing.T) {
	// Source BeginTurn seeds first army only while bbox is invalid. Ordinary
	// movement does not secretly rescan/recenter it; owned city events do expand.
	input := settlementControllerFixture()
	input.Projection.Cities = nil
	input.Projection.Units = []visibility.UnitProjection{{ID: "first", OwnerID: "own", TileID: "4,4"}, {ID: "foreign", OwnerID: "enemy", TileID: "8,8"}}
	plan, err := PlanObservedSettlement(context.Background(), input, nil, retail.SettlementPolicy{})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Memory.Bounds.XStart != 2 || plan.Memory.Bounds.XLength != 4 {
		t.Fatalf("first army extent=%+v", plan.Memory.Bounds)
	}
	input.Projection.Revision++
	input.Projection.Units[0].TileID = "8,8"
	moved, err := PlanObservedSettlement(context.Background(), input, &plan.Memory, retail.SettlementPolicy{})
	if err != nil || moved.Memory.Bounds != plan.Memory.Bounds {
		t.Fatal("movement changed source initialized bbox")
	}
	input.Projection.Revision++
	input.Projection.Cities = []visibility.CityProjection{{ID: "captured", OwnerID: "own", TileID: "7,7", Population: 5}}
	captured, err := PlanObservedSettlement(context.Background(), input, &moved.Memory, retail.SettlementPolicy{})
	if err != nil {
		t.Fatal(err)
	}
	if captured.Memory.Bounds.XStart != 2 || captured.Memory.Bounds.XLength != 5 || len(captured.Memory.Cities) != 1 {
		t.Fatalf("owned capture/growth extent=%+v", captured.Memory)
	}
}
func TestObservedSettlementPlannerIdentityRestartAndAdmission(t *testing.T) {
	input := settlementControllerFixture()
	plan, err := PlanObservedSettlement(context.Background(), input, nil, retail.SettlementPolicy{MinimumDistance: 4})
	if err != nil {
		t.Fatal(err)
	}
	raw, hash, err := EncodeSettlementMemory(plan.Memory)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeSettlementMemory(context.Background(), raw, hash, plan.Memory.Identity)
	if err != nil {
		t.Fatal(err)
	}
	restarted, err := PlanObservedSettlement(context.Background(), input, &restored, retail.SettlementPolicy{MinimumDistance: 4})
	if err != nil || !reflect.DeepEqual(plan, restarted) {
		t.Fatal("settlement source planning differs after restart")
	}
	for _, change := range []func(*SettlementMemory){func(m *SettlementMemory) { m.Version = "future" }, func(m *SettlementMemory) { m.Identity.GameID++ }, func(m *SettlementMemory) { m.Identity.PlayerID = "foreign" }, func(m *SettlementMemory) { m.Identity.RulesHash = strings.Repeat("c", 64) }, func(m *SettlementMemory) { m.LastRevision = 99 }, func(m *SettlementMemory) { m.Cities[0].Population = math.MaxInt32 + 1 }, func(m *SettlementMemory) { m.Cities = append(m.Cities, m.Cities[0]) }} {
		bad, err := DecodeSettlementMemory(context.Background(), raw, hash, plan.Memory.Identity)
		if err != nil {
			t.Fatal(err)
		}
		change(&bad)
		if _, err := PlanObservedSettlement(context.Background(), input, &bad, retail.SettlementPolicy{}); err == nil {
			t.Fatal("foreign/stale/malformed settlement history accepted")
		}
	}
	changed := append([]byte(nil), raw...)
	changed[len(changed)-1] = 'x'
	if _, err := DecodeSettlementMemory(context.Background(), changed, hash, plan.Memory.Identity); err == nil {
		t.Fatal("tampered memory accepted")
	}
	legacy := input
	legacy.Version = ""
	if _, err := PlanObservedSettlement(context.Background(), legacy, nil, retail.SettlementPolicy{}); err == nil {
		t.Fatal("legacy game silently opted into native planning")
	}
}
