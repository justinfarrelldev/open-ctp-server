package ai

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

type refuelCancelContext struct {
	context.Context
	cancel context.CancelFunc
	calls  int
}

func (c *refuelCancelContext) Err() error {
	before := c.Context.Err()
	c.calls++
	if c.calls == 2 {
		c.cancel()
	}
	return before
}
func TestObservedRefuelHonorsCancellationAfterFinalEarlyCityProbe(t *testing.T) {
	p := refuelProjectionFixture()
	p.Cities = []visibility.CityProjection{{ID: "own-city", OwnerID: "own", TileID: "city"}}
	planner, err := NewObservedRefuelPlanner(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	base, cancel := context.WithCancel(context.Background())
	defer cancel()
	ctx := &refuelCancelContext{Context: base, cancel: cancel}
	if _, err := planner.Find(ctx, "unit:plane", 10, 0); !errors.Is(err, context.Canceled) {
		t.Fatal("source early city result escaped cancellation after its last candidate probe")
	}
}
func TestObservedRefuelSnapshotOwnershipWrapAndUnknownCarrierSuffix(t *testing.T) {
	p := refuelProjectionFixture()
	p.World.WrapX = true
	planner, err := NewObservedRefuelPlanner(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	before, err := planner.Find(context.Background(), "unit:plane", 29, 0)
	if err != nil || !before.Known || before.Destination == nil || before.Destination.ID != "unit:at-origin" || before.Destination.Distance != 2 {
		t.Fatal("refuel geometry ignored pinned wrapping/query origin")
	}
	p.Rules.Units[1].Mobility.Carry = 0
	p.Units[0].Fuel.Remaining = 0
	p.Tiles[1].X = 25
	after, err := planner.Find(context.Background(), "unit:plane", 29, 0)
	if err != nil || after.Destination == nil || after.Destination.ID != before.Destination.ID || after.Destination.Distance != 2 {
		t.Fatal("caller mutated prepared own refuel snapshot")
	}
	before.Destination.X = 999
	again, err := planner.Find(context.Background(), "unit:plane", 29, 0)
	if err != nil || again.Destination == nil || again.Destination.X != 1 {
		t.Fatal("returned refuel target aliased planner state")
	}
	p = refuelProjectionFixture()
	p.Rules.Units[1].Mobility = nil
	planner, err = NewObservedRefuelPlanner(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	unknown, err := planner.Find(context.Background(), "unit:plane", 10, 0)
	if err != nil || unknown.Known || unknown.Destination != nil {
		t.Fatal("missing native carrier suitability became known absent/safe")
	}
	p.Cities = []visibility.CityProjection{{ID: "own-city", OwnerID: "own", TileID: "city"}}
	planner, err = NewObservedRefuelPlanner(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	known, err := planner.Find(context.Background(), "unit:plane", 10, 0)
	if err != nil || !known.Known || known.Destination == nil || known.Destination.Kind != RefuelCity {
		t.Fatal("reachable own city demanded irrelevant unknown carrier suffix")
	}
}
func TestObservedRefuelPreparedCarrierIndexSkipsNoncarrierArmies(t *testing.T) {
	p := refuelProjectionFixture()
	p.Units = p.Units[:1]
	ground := p.Rules.Units[1]
	ground.ID = "ground"
	ground.TransportCapacity = 0
	ground.Mobility = &rules.RuntimeUnitMobility{Version: rules.OriginalUnitMobilityVersion, Movement: rules.NativeMoveLand, Sizes: rules.NativeSizeSmall}
	p.Rules.Units = append(p.Rules.Units, ground)
	for index := 0; index < 1000; index++ {
		p.Units = append(p.Units, visibility.UnitProjection{ID: fmt.Sprintf("ground-%04d", index), TypeID: "ground", OwnerID: "own", TileID: "home", Health: 1})
	}
	planner, err := NewObservedRefuelPlanner(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	got, err := planner.Find(context.Background(), "unit:plane", 10, 0)
	if err != nil || !got.Known || got.Destination != nil || got.Work != 0 {
		t.Fatalf("prepared no-carrier query rescanned1000 ineligible own armies: %+v %v", got, err)
	}
}

func TestObservedRefuelRetainsNativeTruncatedCityComparisonAndNeverSelfRefuels(t *testing.T) {
	p := refuelProjectionFixture()
	p.World.Height = 3
	p.Units[0].Fuel.Remaining = 200
	for index := range p.Tiles {
		if p.Tiles[index].ID == "city" {
			p.Tiles[index].X = 12
			p.Tiles[index].Y = 1
		}
		if p.Tiles[index].ID == "near-target" {
			p.Tiles[index].X = 12
		}
	}
	p.Cities = []visibility.CityProjection{{ID: "own-city", OwnerID: "own", TileID: "city"}}
	planner, err := NewObservedRefuelPlanner(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	got, err := planner.Find(context.Background(), "unit:plane", 10, 0)
	if err != nil || !got.Known || got.Destination == nil || got.Destination.Kind != RefuelCity || got.Destination.SquaredDistance != 5 || got.Destination.Distance != 2 {
		t.Fatal("physically closer carrier incorrectly bypassed native float-vs-truncated-city strict comparison")
	}
	p = refuelProjectionFixture()
	p.Units = p.Units[:1]
	p.Rules.Units[0].TransportCapacity = 1
	p.Rules.Units[0].Mobility.Carry = rules.NativeCarrySmallAir
	planner, err = NewObservedRefuelPlanner(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	got, err = planner.Find(context.Background(), "unit:plane", 0, 0)
	if err != nil || !got.Known || got.Destination != nil {
		t.Fatal("requesting aircraft was accepted as its own refuel transport")
	}
}
func TestObservedRefuelAdmissionUnknownFuelAndOwnedRequester(t *testing.T) {
	p := refuelProjectionFixture()
	p.Units[0].Fuel = nil
	planner, err := NewObservedRefuelPlanner(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	got, err := planner.Find(context.Background(), "unit:plane", 10, 0)
	if err != nil || got.Known || got.Destination != nil || got.BidDistance() != nil {
		t.Fatal("missing current own fuel guessed full/empty range")
	}
	if _, err := planner.Find(context.Background(), "unit:foreign", 10, 0); err == nil {
		t.Fatal("foreign/nonowned resource obtained refuel query")
	}
	if _, err := planner.Find(context.Background(), "unit:plane", 30, 0); err == nil {
		t.Fatal("out-of-grid query accepted")
	}
	if _, err := planner.Find(nil, "unit:plane", 10, 0); err == nil {
		t.Fatal("nil query context accepted")
	}
	if _, err := NewObservedRefuelPlanner(nil, p); err == nil {
		t.Fatal("nil planner context accepted")
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := planner.Find(cancelled, "unit:plane", 10, 0); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled query ignored")
	}
}

func TestObservedRefuelConcurrentQueriesOwnReturnedCandidates(t *testing.T) {
	planner, err := NewObservedRefuelPlanner(context.Background(), refuelProjectionFixture())
	if err != nil {
		t.Fatal(err)
	}
	failures := make(chan error, 16)
	var workers sync.WaitGroup
	for index := 0; index < 16; index++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			got, err := planner.Find(context.Background(), "unit:plane", 10, 0)
			if err != nil || !got.Known || got.Destination == nil || got.Destination.ID != "unit:at-target" {
				failures <- fmt.Errorf("concurrent private refuel result changed: %+v %v", got, err)
				return
			}
			got.Destination.ID = "caller mutation"
		}()
	}
	workers.Wait()
	close(failures)
	for err := range failures {
		t.Error(err)
	}
}

func TestObservedRefuelCarrierQualificationPreservesNativeGreedyFirstFit(t *testing.T) {
	p := refuelProjectionFixture()
	medium := p.Rules.Units[0]
	medium.ID = "medium"
	medium.Mobility = &rules.RuntimeUnitMobility{Version: rules.OriginalUnitMobilityVersion, Movement: rules.NativeMoveAir, Sizes: rules.NativeSizeMedium}
	smallDeck := p.Rules.Units[1]
	smallDeck.ID = "small-deck"
	smallDeck.Mobility = &rules.RuntimeUnitMobility{Version: rules.OriginalUnitMobilityVersion, Movement: rules.NativeMoveSea, Sizes: rules.NativeSizeLarge, Carry: rules.NativeCarrySmallAir}
	smallDeck.TransportCapacity = 1
	p.Rules.Units[1].TransportCapacity = 1
	p.Rules.Units = append(p.Rules.Units, medium, smallDeck)
	p.Units = []visibility.UnitProjection{{ID: "small", TypeID: "plane", OwnerID: "own", ArmyID: "flight", TileID: "home", Health: 10, Fuel: &visibility.UnitFuelProjection{Remaining: 2000, Maximum: 2000}}, {ID: "medium", TypeID: "medium", OwnerID: "own", ArmyID: "flight", TileID: "home", Health: 10, Fuel: &visibility.UnitFuelProjection{Remaining: 2000, Maximum: 2000}}, {ID: "flex", TypeID: "carrier", OwnerID: "own", ArmyID: "deck", TileID: "near-target", Health: 10}, {ID: "small-deck", TypeID: "small-deck", OwnerID: "own", ArmyID: "deck", TileID: "near-target", Health: 10}}
	planner, err := NewObservedRefuelPlanner(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	got, err := planner.Find(context.Background(), "army:flight", 10, 0)
	if err != nil || !got.Known || got.Destination != nil {
		t.Fatal("optimal re-packing replaced source greedy Small-first capacity exhaustion")
	}
	p.Units[0], p.Units[1] = p.Units[1], p.Units[0]
	planner, err = NewObservedRefuelPlanner(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	got, err = planner.Find(context.Background(), "army:flight", 10, 0)
	if err != nil || !got.Known || got.Destination == nil || got.Destination.ID != "army:deck" {
		t.Fatal("source Medium-first then Small fit lost historical request member order")
	}
}
