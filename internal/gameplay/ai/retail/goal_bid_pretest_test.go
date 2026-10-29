package retail

import (
	"context"
	"testing"
)

func bidBool(value bool) *bool                   { return &value }
func bidInt(value int64) *int64                  { return &value }
func bidTest(value GoalOrderTest) *GoalOrderTest { return &value }
func goalPretestFactsFixture() GoalBidPretestFacts {
	return GoalBidPretestFacts{FuelLimited: bidBool(false), Transports: bidInt(0), MaximumCargoSlots: bidInt(0), EmptyCargoSlots: bidInt(0), HasCargo: bidBool(false), MovementLandOrMountain: bidBool(true), MovementAir: bidBool(false), CanNukeCity: bidBool(false), UnitOrderTest: bidTest(GoalOrderOK), CanEnterTarget: bidBool(true)}
}

// CTPGoal::Pretest_Bid. An accepted capability BID is not a legal command:
// normal TestOrder rejects only ILLEGAL, whereas loaded CargoTestOrderHere
// rejects ILLEGAL and INVALID_TARGET. Lack of gold/movement still permits bids.
func TestGoalBidPretestNativeOrderResultAndLoadedCargoEarlyReturn(t *testing.T) {
	ctx := context.Background()
	for result := GoalOrderOK; result <= GoalOrderNoMovement; result++ {
		facts := goalPretestFactsFixture()
		facts.UnitOrderTest = bidTest(result)
		got, err := AssessGoalBidPretest(ctx, GoalBidPretestPolicy{}, facts)
		want := result != GoalOrderIllegal
		if err != nil || !got.Known || got.Value != want {
			t.Fatalf("native ordinary result%d=%+v %v", result, got, err)
		}
	}
	for result := GoalOrderOK; result <= GoalOrderNoMovement; result++ {
		facts := goalPretestFactsFixture()
		facts.Transports = bidInt(1)
		facts.MaximumCargoSlots = bidInt(3)
		facts.EmptyCargoSlots = bidInt(2)
		facts.HasCargo = bidBool(true)
		facts.CargoOrderTest = bidTest(result)
		facts.MovementLandOrMountain = bidBool(false)
		facts.CanNukeCity = bidBool(true)
		facts.TargetOwnerSelf = bidBool(false)
		facts.CityOnCell = bidBool(true)
		facts.UnitOrderTest = bidTest(GoalOrderIllegal)
		facts.CanEnterTarget = bidBool(false)
		got, err := AssessGoalBidPretest(ctx, GoalBidPretestPolicy{RequireLand: true}, facts)
		want := result != GoalOrderIllegal && result != GoalOrderInvalidTarget
		if err != nil || !got.Known || got.Value != want {
			t.Fatalf("loaded cargo early return result%d=%+v %v", result, got, err)
		}
	}
}
func TestGoalBidPretestEmptyTransportLandAndNuclearReservation(t *testing.T) {
	ctx := context.Background()
	facts := goalPretestFactsFixture()
	facts.Transports = bidInt(1)
	facts.MaximumCargoSlots = bidInt(3)
	facts.EmptyCargoSlots = bidInt(3)
	facts.NeededTransport = 4
	facts.MovementLandOrMountain = bidBool(false)
	facts.CanEnterTarget = bidBool(false)
	got, err := AssessGoalBidPretest(ctx, GoalBidPretestPolicy{RequireLand: true}, facts)
	if err != nil || !got.Known || !got.Value {
		t.Fatal("empty needed transport did not precede ordinary land/entry tests")
	}
	facts.CommittedTransport = 4
	got, err = AssessGoalBidPretest(ctx, GoalBidPretestPolicy{RequireLand: true}, facts)
	if err != nil || !got.Known || got.Value {
		t.Fatal("already fulfilled transport deficit bypassed ordinary tests")
	}
	facts = goalPretestFactsFixture()
	facts.MovementAir = bidBool(true)
	got, err = AssessGoalBidPretest(ctx, GoalBidPretestPolicy{RequireLand: true}, facts)
	if err != nil || !got.Known || got.Value {
		t.Fatal("land-plus-air movement incorrectly became source land movement")
	}
	facts = goalPretestFactsFixture()
	facts.CanNukeCity = bidBool(true)
	facts.TargetOwnerSelf = bidBool(false)
	facts.CityOnCell = bidBool(false)
	got, err = AssessGoalBidPretest(ctx, GoalBidPretestPolicy{}, facts)
	if err != nil || !got.Known || got.Value {
		t.Fatal("ordinary goal stole a nuclear army from direct Diplomat launch")
	}
	facts.TargetOwnerSelf = bidBool(true)
	facts.CityOnCell = bidBool(true)
	got, err = AssessGoalBidPretest(ctx, GoalBidPretestPolicy{}, facts)
	if err != nil || !got.Known || got.Value {
		t.Fatal("nuclear reservation admitted an own city target")
	}
	facts.CityOnCell = bidBool(false)
	got, err = AssessGoalBidPretest(ctx, GoalBidPretestPolicy{}, facts)
	if err != nil || !got.Known || !got.Value {
		t.Fatal("nuclear army could not bid to empty own staging cell")
	}
}
func TestGoalBidPretestFuelTruncationRefuelAndIndependentKnownRejection(t *testing.T) {
	ctx := context.Background()
	facts := goalPretestFactsFixture()
	facts.FuelLimited = bidBool(true)
	facts.RemainingFuel = bidInt(599)
	squared := float64(9)
	facts.TargetSquaredDistance = &squared
	facts.RefuelDistance = bidInt(3)
	got, err := AssessGoalBidPretest(ctx, GoalBidPretestPolicy{}, facts)
	if err != nil || !got.Known || got.Value {
		t.Fatal("five fuel tiles admitted six-tile return journey")
	}
	facts.RemainingFuel = bidInt(600)
	got, err = AssessGoalBidPretest(ctx, GoalBidPretestPolicy{}, facts)
	if err != nil || !got.Known || !got.Value {
		t.Fatal("exact remaining fuel threshold rejected")
	}
	facts.RemainingFuel = bidInt(599)
	squared = 8
	got, err = AssessGoalBidPretest(ctx, GoalBidPretestPolicy{}, facts)
	if err != nil || !got.Known || !got.Value {
		t.Fatal("source sqrt/int and fuel/100 truncation changed")
	}
	facts.RefuelDistance = bidInt(-1)
	got, err = AssessGoalBidPretest(ctx, GoalBidPretestPolicy{}, facts)
	if err != nil || !got.Known || got.Value {
		t.Fatal("AI-034 no refuel destination sentinel became a negative return-distance discount")
	}
	facts = goalPretestFactsFixture()
	facts.FuelLimited = nil
	got, err = AssessGoalBidPretest(ctx, GoalBidPretestPolicy{}, facts)
	if err != nil || got.Known {
		t.Fatal("unknown own fuel silently became unlimited")
	}
	facts.CanEnterTarget = bidBool(false)
	got, err = AssessGoalBidPretest(ctx, GoalBidPretestPolicy{}, facts)
	if err != nil || !got.Known || got.Value {
		t.Fatal("independent known entry rejection lost behind unknown fuel")
	}
	facts = goalPretestFactsFixture()
	facts.FuelLimited = nil
	facts.CanBombardTarget = bidBool(false)
	got, err = AssessGoalBidPretest(ctx, GoalBidPretestPolicy{RequireBombardTarget: true}, facts)
	if err != nil || !got.Known || got.Value {
		t.Fatal("independent known bombard target rejection lost behind unknown fuel")
	}
}
