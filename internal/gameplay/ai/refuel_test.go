package ai

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func refuelProjectionFixture() visibility.Projection {
	profile := &rules.RuntimeUnitClass{Version: rules.OriginalUnitClassVersion, VisionStandard: true}
	p := visibility.Projection{ViewerPlayerID: "own", Revision: 1, Turn: 12, World: &visibility.WorldProjection{Width: 30, Height: 1}, Rules: &visibility.RulesProjection{Units: []rules.RuntimeUnitDefinition{
		{ID: "plane", Domain: "air", Movement: 800, Health: 10, Firepower: 1, MaxFuel: 2000, OriginalClass: profile, Mobility: &rules.RuntimeUnitMobility{Version: rules.OriginalUnitMobilityVersion, Movement: rules.NativeMoveAir, Sizes: rules.NativeSizeSmall}, Effects: []rules.RuntimeStarterEffect{{Kind: engine.EffectNoFuelThenCrash}}},
		{ID: "carrier", Domain: "sea", Movement: 400, Health: 10, Firepower: 1, TransportCapacity: 2, OriginalClass: profile, Mobility: &rules.RuntimeUnitMobility{Version: rules.OriginalUnitMobilityVersion, Movement: rules.NativeMoveSea, Sizes: rules.NativeSizeLarge, Carry: rules.NativeCarrySmallAir | rules.NativeCarryMedAir}},
	}}}
	for _, x := range []int{0, 1, 9, 10, 11, 15, 20} {
		id := map[int]string{0: "home", 1: "near-origin", 9: "near-target", 10: "query", 11: "adjacent", 15: "middle", 20: "city"}[x]
		p.Tiles = append(p.Tiles, visibility.TileProjection{ID: id, X: x})
	}
	p.Units = []visibility.UnitProjection{{ID: "plane", TypeID: "plane", OwnerID: "own", TileID: "home", Health: 10, Fuel: &visibility.UnitFuelProjection{Remaining: 2000, Maximum: 2000}}, {ID: "at-origin", TypeID: "carrier", OwnerID: "own", TileID: "near-origin", Health: 10}, {ID: "at-target", TypeID: "carrier", OwnerID: "own", TileID: "near-target", Health: 10}}
	return p
}

// CtpAi::GetNearestRefuel: a reachable nearest own city wins before carrier or
// airfield scans. Once the city is not strictly inside remaining fuel tiles,
// consider compatible carriers, then airfields only if still not found.
func TestObservedRefuelUsesSourceFacilityPhasesAndCorrectQueryOrigin(t *testing.T) {
	ctx := context.Background()
	p := refuelProjectionFixture()
	p.Cities = []visibility.CityProjection{{ID: "own-city", OwnerID: "own", TileID: "city"}}
	p.Installations = []visibility.InstallationProjection{{ID: "airfield", TileID: "adjacent", PositionKnown: true, X: 11, Airport: true}}
	planner, err := NewObservedRefuelPlanner(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	got, err := planner.Find(ctx, "unit:plane", 10, 0)
	if err != nil || !got.Known || got.Destination == nil || got.Destination.Kind != RefuelCity || got.Destination.ID != "own-city" || got.Destination.Distance != 10 {
		t.Fatalf("reachable own city did not precede closer carrier/field: %+v %v", got, err)
	}
	p.Cities = nil
	planner, err = NewObservedRefuelPlanner(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	got, err = planner.Find(ctx, "unit:plane", 10, 0)
	if err != nil || !got.Known || got.Destination == nil || got.Destination.Kind != RefuelCarrier || got.Destination.ID != "unit:at-target" || got.Destination.SquaredDistance != 1 {
		t.Fatalf("AI-002 query-origin carrier selection/distance=%+v %v", got, err)
	}
	// Exactly5 fuel tiles: city distance5 is not source 'found'; carrier distance1
	// wins before the equally near/closer airfield suffix, retaining source ties.
	p.Cities = []visibility.CityProjection{{ID: "own-city", OwnerID: "own", TileID: "middle"}}
	p.Units[0].Fuel.Remaining = 500
	planner, err = NewObservedRefuelPlanner(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	got, err = planner.Find(ctx, "unit:plane", 10, 0)
	if err != nil || !got.Known || got.Destination == nil || got.Destination.Kind != RefuelCarrier {
		t.Fatal("strict source city fuel boundary/next phase changed")
	}
}
func TestObservedRefuelSelectionFeedsNativeGoalBidKnownAbsenceAndReturnDistance(t *testing.T) {
	p := refuelProjectionFixture()
	for _, compatible := range []bool{false, true} {
		if compatible {
			p.Rules.Units[1].Mobility.Carry = rules.NativeCarrySmallAir
		} else {
			p.Rules.Units[1].Mobility.Carry = rules.NativeCarrySmallLand
		}
		planner, err := NewObservedRefuelPlanner(context.Background(), p)
		if err != nil {
			t.Fatal(err)
		}
		selection, err := planner.Find(context.Background(), "unit:plane", 10, 0)
		if err != nil || !selection.Known {
			t.Fatal("actual own source facility selection unavailable")
		}
		frame, err := ObserveOwnedResources(context.Background(), p)
		if err != nil {
			t.Fatal(err)
		}
		facts := frame.Capabilities[0].BidFacts(0, 0)
		facts.FuelLimited = &frame.Fuel.Armies[0].Limited.Value
		facts.RemainingFuel = frame.Fuel.Armies[0].Remaining
		facts.RefuelDistance = selection.BidDistance()
		squared := float64(100)
		facts.TargetSquaredDistance = &squared
		order := retail.GoalOrderOK
		canEnter := true
		facts.UnitOrderTest = &order
		facts.CanEnterTarget = &canEnter
		decision, err := retail.AssessGoalBidPretest(context.Background(), retail.GoalBidPretestPolicy{}, facts)
		if err != nil || !decision.Known || decision.Value != compatible || facts.RefuelDistance == nil || !compatible && *facts.RefuelDistance != -1 || compatible && *facts.RefuelDistance != 1 {
			t.Fatal("own source resources/refuel -> native bid confused unavailable/no facility/actual return distance")
		}
	}
	if (RefuelSelection{}).BidDistance() != nil {
		t.Fatal("unknown refuel selection became known absence/zero distance")
	}
}

func TestObservedRefuelRejectsWrongCarrierClassesAndUsesCurrentOwnAirfields(t *testing.T) {
	p := refuelProjectionFixture()
	p.Rules.Units[1].Mobility.Carry = rules.NativeCarrySmallLand
	p.Installations = []visibility.InstallationProjection{{ID: "pending", PositionKnown: true, X: 10, Airport: true, Remaining: 1}, {ID: "airport", PositionKnown: true, X: 11, TileID: "adjacent", Airport: true}, {ID: "nonairport", PositionKnown: true, X: 10}}
	planner, err := NewObservedRefuelPlanner(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	got, err := planner.Find(context.Background(), "unit:plane", 10, 0)
	if err != nil || !got.Known || got.Destination == nil || got.Destination.Kind != RefuelAirfield || got.Destination.ID != "airport" || got.Destination.Distance != 1 {
		t.Fatalf("wrong carrier/pending/nonairport handling=%+v %v", got, err)
	}
	p.Installations = nil
	planner, err = NewObservedRefuelPlanner(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	got, err = planner.Find(context.Background(), "unit:plane", 10, 0)
	if err != nil || !got.Known || got.Destination != nil {
		t.Fatal("known no compatible own facility was asserted or guessed")
	}
	p.Installations = []visibility.InstallationProjection{{ID: "legacy", Airport: true}}
	planner, err = NewObservedRefuelPlanner(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	got, err = planner.Find(context.Background(), "unit:plane", 10, 0)
	if err != nil || got.Known || got.Destination != nil {
		t.Fatal("missing legacy own facility geometry became known absence/origin")
	}
}
