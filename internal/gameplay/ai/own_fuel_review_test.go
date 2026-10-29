package ai

import (
	"context"
	"errors"
	"math"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestOwnedFuelIndependentZeroMinimaAndPinnedOddHalf(t *testing.T) {
	p := ownFuelFixture()
	p.Units[0].Fuel = nil
	p.Units[1].Fuel.Remaining = 0
	frame, err := ObserveOwnedResources(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	fuel := frame.Fuel.Armies[0]
	if !fuel.Limited.Known || !fuel.Limited.Value || fuel.Remaining == nil || *fuel.Remaining != 0 || fuel.ToHalf == nil || *fuel.ToHalf != 0 {
		t.Fatal("unknown other member hid independent known exhausted/half minima")
	}
	p.Units[1].Fuel.Remaining = 200
	frame, err = ObserveOwnedResources(context.Background(), p)
	if err != nil || frame.Fuel.Armies[0].Remaining != nil || frame.Fuel.Armies[0].ToHalf == nil || *frame.Fuel.Armies[0].ToHalf != 0 {
		t.Fatal("positive partial remaining fuel was certified or known above-half zero was discarded")
	}
	p = ownFuelFixture()
	p.Rules.Units[0].MaxFuel = 1001
	p.Rules.Units[1].Effects = nil
	p.Units[0].Fuel = &visibility.UnitFuelProjection{Remaining: 501, Maximum: 10000}
	frame, err = ObserveOwnedResources(context.Background(), p)
	if err != nil || *frame.Fuel.Armies[0].ToHalf != 1 {
		t.Fatal("native integer pinned maximum/2 became instance-capacity or fractional rounding")
	}
}
func TestOwnedFuelFrameFeedsNativeCapabilityBidWithoutActualFuelGuess(t *testing.T) {
	p := ownFuelFixture()
	for _, remaining := range []int{200, 600} {
		p.Units[1].Fuel.Remaining = remaining
		frame, err := ObserveOwnedResources(context.Background(), p)
		if err != nil {
			t.Fatal(err)
		}
		fuel := frame.Fuel.Armies[0]
		zero, returnDistance := int64(0), int64(3)
		squared := float64(9)
		no, yes := false, true
		order := retail.GoalOrderOK
		facts := retail.GoalBidPretestFacts{FuelLimited: &fuel.Limited.Value, RemainingFuel: fuel.Remaining, TargetSquaredDistance: &squared, RefuelDistance: &returnDistance, Transports: &zero, MaximumCargoSlots: &zero, EmptyCargoSlots: &zero, HasCargo: &no, CanNukeCity: &no, UnitOrderTest: &order, CanEnterTarget: &yes}
		decision, err := retail.AssessGoalBidPretest(context.Background(), retail.GoalBidPretestPolicy{}, facts)
		if !fuel.Limited.Known || err != nil || !decision.Known || decision.Value != (remaining == 600) {
			t.Fatal("actual own source frame -> native capability fuel bid lost exact remaining/equality")
		}
	}
}

func TestOwnedFuelAdmissionAndCancellation(t *testing.T) {
	changes := []func(*visibility.Projection){func(p *visibility.Projection) { p.Units[0].Fuel.Remaining = -1 }, func(p *visibility.Projection) { p.Units[0].Fuel.Remaining = 1001 }, func(p *visibility.Projection) { p.Units[0].Fuel.Maximum = 0 }, func(p *visibility.Projection) { p.Rules.Units[0].MaxFuel = -1 }, func(p *visibility.Projection) { p.Rules.Units[0].MaxFuel = int(int64(math.MaxInt32) + 1) }}
	for _, change := range changes {
		p := ownFuelFixture()
		change(&p)
		if _, err := ObserveOwnedResources(context.Background(), p); err == nil {
			t.Fatal("invalid current/base own fuel admitted")
		}
	}
	p := ownFuelFixture()
	if _, err := ObserveOwnedResources(nil, p); err == nil {
		t.Fatal("nil own fuel context admitted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ObserveOwnedResources(ctx, p); !errors.Is(err, context.Canceled) {
		t.Fatal("own fuel snapshot cancellation ignored")
	}
}
