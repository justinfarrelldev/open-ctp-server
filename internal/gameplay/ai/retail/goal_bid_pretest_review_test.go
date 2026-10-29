package retail

import (
	"context"
	"errors"
	"math"
	"testing"
)

func TestGoalBidPretestRejectsCargoOnKnownNoTransportWithMissingCapacityMetadata(t *testing.T) {
	facts := goalPretestFactsFixture()
	facts.MaximumCargoSlots = nil
	facts.EmptyCargoSlots = nil
	facts.HasCargo = bidBool(true)
	if _, err := AssessGoalBidPretest(context.Background(), GoalBidPretestPolicy{}, facts); err == nil {
		t.Fatal("known zero transports accepted cargo when legacy capacity metadata was absent")
	}
}
func TestGoalBidPretestUnknownCargoBranchDoesNotBecomeOrdinaryRejection(t *testing.T) {
	facts := goalPretestFactsFixture()
	facts.Transports = nil
	facts.MaximumCargoSlots = nil
	facts.EmptyCargoSlots = nil
	facts.HasCargo = nil
	facts.CanEnterTarget = bidBool(false)
	facts.CargoOrderTest = bidTest(GoalOrderOK)
	got, err := AssessGoalBidPretest(context.Background(), GoalBidPretestPolicy{}, facts)
	if err != nil || got.Known {
		t.Fatal("uncertain loaded-cargo early success was replaced by ordinary entry rejection")
	}
	facts.CargoOrderTest = bidTest(GoalOrderIllegal)
	got, err = AssessGoalBidPretest(context.Background(), GoalBidPretestPolicy{}, facts)
	if err != nil || !got.Known || got.Value {
		t.Fatal("agreeing independent cargo/ordinary rejection required irrelevant cargo census")
	}
	facts.CanEnterTarget = bidBool(true)
	facts.CargoOrderTest = bidTest(GoalOrderOK)
	got, err = AssessGoalBidPretest(context.Background(), GoalBidPretestPolicy{}, facts)
	if err != nil || !got.Known || !got.Value {
		t.Fatal("all possible source cargo/ordinary branches accepted but result stayed unknown")
	}
}
func TestGoalBidPretestFuelSourceCeilingWideReturnSumAndAdmission(t *testing.T) {
	ctx := context.Background()
	facts := goalPretestFactsFixture()
	facts.FuelLimited = bidBool(true)
	facts.RemainingFuel = bidInt(2_000_000)
	squared := float64(11000 * 11000)
	facts.TargetSquaredDistance = &squared
	facts.RefuelDistance = bidInt(0)
	got, err := AssessGoalBidPretest(ctx, GoalBidPretestPolicy{}, facts)
	if err != nil || !got.Known || got.Value {
		t.Fatal("source CalcRemainingFuel million-point minimum initializer was omitted")
	}
	facts.RemainingFuel = bidInt(math.MaxInt32)
	squared = float64(10000 * 10000)
	facts.RefuelDistance = bidInt(math.MaxInt32)
	got, err = AssessGoalBidPretest(ctx, GoalBidPretestPolicy{}, facts)
	if err != nil || !got.Known || got.Value {
		t.Fatal("large return journey overflowed into a feasible bid")
	}
	cases := []func(*GoalBidPretestFacts){func(f *GoalBidPretestFacts) { f.RemainingFuel = bidInt(-1) }, func(f *GoalBidPretestFacts) { f.RefuelDistance = bidInt(-2) }, func(f *GoalBidPretestFacts) { value := math.Inf(1); f.TargetSquaredDistance = &value }, func(f *GoalBidPretestFacts) { f.Transports = bidInt(1) }, func(f *GoalBidPretestFacts) { f.EmptyCargoSlots = bidInt(1) }, func(f *GoalBidPretestFacts) { f.UnitOrderTest = bidTest(GoalOrderTest(255)) }, func(f *GoalBidPretestFacts) { f.NeededTransport = -1 }}
	for _, change := range cases {
		bad := goalPretestFactsFixture()
		change(&bad)
		if _, err := AssessGoalBidPretest(ctx, GoalBidPretestPolicy{}, bad); err == nil {
			t.Fatal("invalid/contradictory fuel/cargo/order metadata admitted")
		}
	}
	if _, err := AssessGoalBidPretest(nil, GoalBidPretestPolicy{}, facts); err == nil {
		t.Fatal("nil context admitted")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := AssessGoalBidPretest(cancelled, GoalBidPretestPolicy{}, facts); !errors.Is(err, context.Canceled) {
		t.Fatal("bid pretest cancellation ignored")
	}
}
