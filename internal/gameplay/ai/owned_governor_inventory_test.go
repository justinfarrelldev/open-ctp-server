package ai

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

// Governor::ComputeDesiredUnits scans physical army units and only UNIT queue
// heads. Its GetArmyPtr()->Num() must not be ported for an empty city cell.
func TestObservedGovernorInventoryEmptyCityIsKnownSafeAndCountsOnlyUnitHead(t *testing.T) {
	state, policy := ownedGovernorBuildFixture(t)
	state.Units = nil
	state.Armies = nil
	state.Cities[0].Queue = []engine.ProductionItem{{ID: "U0", Kind: engine.ProductionUnit, Cost: 5}, {ID: "U1", Kind: engine.ProductionUnit, Cost: 10}}
	in := ownedRallyPassInput(t, state)
	frame, err := ObserveOwnedGovernorInventory(context.Background(), in)
	if err != nil || !frame.Known || len(frame.Owned) != 0 || len(frame.Cities) != 1 || frame.Cities[0].QueueUnitID != "U0" || len(frame.Cities[0].GarrisonUnitTypeIDs) != 0 {
		t.Fatalf("empty city pointer bug or non-head inventory %+v/%v", frame, err)
	}
	resources := retail.GovernorDemandInput{TotalProduction: 100, CityLimit: 10, Owned: []retail.GovernorOwnedUnit{{ID: "fabricated", TypeID: "U1"}}, Cities: []retail.GovernorCity{{ID: "fabricated-city"}}}
	for _, unit := range in.Projection.Rules.Units {
		resources.Units = append(resources.Units, retail.GovernorUnit{ID: unit.ID, PlayerCanBuild: true, ShieldCost: int64(unit.ProductionCost), ShieldHunger: int64(unit.ShieldHunger), FreightPerUnit: 100})
	}
	demand, known, err := AssessObservedGovernorDemand(context.Background(), in, policy, frame, resources)
	if err != nil || !known || demand.CurrentCounts["U0"] != 1 || demand.CurrentCounts["U1"] != 0 || demand.GarrisonComplete["city"] {
		t.Fatalf("fresh owner head/empty garrison or pinned policy replaced by caller roster: %+v/%v", demand, err)
	}
	// Native zero-hunger U1 carries role budgets 2,7,14,17,23 at base
	// ShieldCost10: maximum shield cost630. Caller static costs/hunger are not
	// authoritative and must not replace these actual pinned DB getters.
	for n := range resources.Units {
		if resources.Units[n].ID == "U1" {
			resources.Units[n].ShieldCost = 900000
			resources.Units[n].ShieldHunger = 900000
		}
	}
	pinned, known, err := AssessObservedGovernorDemand(context.Background(), in, policy, frame, resources)
	if err != nil || !known || pinned.MaximumShieldCost != 630 {
		t.Fatalf("caller replaced native unit costs/support: %+v/%v", pinned, err)
	}
	if len(resources.Owned) != 1 || resources.Owned[0].ID != "fabricated" {
		t.Fatal("assessment mutated input")
	}
	// Nil owner queue is known empty under the complete owner DTO, not a nonunit
	// head or a missing ordinary build-option advertisement.
	in.Projection.Cities[0].Queue = nil
	empty, err := ObserveOwnedGovernorInventory(context.Background(), in)
	if err != nil || !empty.Known || empty.Cities[0].QueueUnitID != "" {
		t.Fatal("empty owned queue became missing/guessed head", err)
	}
}

func TestObservedGovernorInventoryActualFoundingLeavesSafeEmptyCityCells(t *testing.T) {
	state, _ := nativeOrderedCitiesFixture(t)
	frame, err := ObserveOwnedGovernorInventory(context.Background(), ownedRallyPassInput(t, state))
	if err != nil || !frame.Known || len(frame.Owned) != 0 || len(frame.Cities) != 2 {
		t.Fatalf("actual founding did not produce known empty own inventory: %+v/%v", frame, err)
	}
	for _, city := range frame.Cities {
		if len(city.GarrisonUnitTypeIDs) != 0 || city.QueueUnitID != "" {
			t.Fatal("new ungarrisoned city acquired invented units")
		}
	}
}

func TestObservedGovernorInventoryActualLoadingQueueCancellationAndRestart(t *testing.T) {
	ctx := context.Background()
	state, _ := ownedGovernorBuildFixture(t)
	sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("governor-inventory"), RNG: noSettlementCheckpointRNG{}}
	apply := func(command engine.Command) {
		t.Helper()
		next, _, _, err := engine.Apply(state, command, state.Rules, sources)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := engine.CanonicalStateJSON(next)
		state, err = engine.DecodeCanonicalStateJSON(raw)
		if err != nil {
			t.Fatal(err)
		}
	}
	before, err := ObserveOwnedGovernorInventory(ctx, ownedRallyPassInput(t, state))
	if err != nil || !before.Known || len(before.Owned) != 4 {
		t.Fatal("initial actual physical roster", err)
	}
	in := ownedRallyPassInput(t, state)
	reserved, err := ReserveOwnedTransport(ctx, in, "inventory-load", "army:flight", "army:deck")
	if err != nil || reserved.Reservation == nil {
		t.Fatal(err)
	}
	plan := reserved.Reservation
	for n := 0; n < 4; n++ {
		in = ownedRallyPassInput(t, state)
		step, err := NextOwnedTransportCommand(ctx, in, *plan)
		if err != nil || step.Command == nil {
			t.Fatal(err)
		}
		work, err := PrepareOwnedTransportCheckpoint(ctx, in, plan)
		if err != nil {
			t.Fatal(err)
		}
		apply(engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: []string{"leave-m", "load-m", "leave-s", "load-s"}[n], ActorPlayerID: "own", Type: step.Command.Type, Payload: step.Command.Payload, AI: work})
		plan, err = OwnedTransportFromWork(ctx, ownedRallyPassInput(t, state))
		if err != nil {
			t.Fatal(err)
		}
	}
	loaded, err := ObserveOwnedGovernorInventory(ctx, ownedRallyPassInput(t, state))
	if err != nil || !loaded.Known || len(loaded.Owned) != 2 || len(loaded.Cities[0].GarrisonUnitTypeIDs) != 2 {
		t.Fatalf("native SetIsInTransport did not remove cargo from independent army/city inventory: %+v/%v", loaded, err)
	}
	apply(engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "inventory-queue", ActorPlayerID: "own", Type: engine.CommandQueueProduction, Payload: json.RawMessage(`{"city_id":"city","item":{"id":"U0","kind":"unit","cost":5}}`)})
	queued, err := ObserveOwnedGovernorInventory(ctx, ownedRallyPassInput(t, state))
	if err != nil || queued.Cities[0].QueueUnitID != "U0" {
		t.Fatal("actual queue did not enter native inventory", err)
	}
	var entry string
	for _, city := range state.Cities {
		if city.ID == "city" {
			entry = city.Queue[0].EntryID
		}
	}
	payload, _ := json.Marshal(engine.CancelProductionPayload{CityID: "city", EntryID: entry})
	apply(engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "inventory-cancel", ActorPlayerID: "own", Type: engine.CommandCancelProduction, Payload: payload})
	cancelled, err := ObserveOwnedGovernorInventory(ctx, ownedRallyPassInput(t, state))
	if err != nil || cancelled.Cities[0].QueueUnitID != "" || !reflect.DeepEqual(cancelled.Owned, loaded.Owned) {
		t.Fatal("actual cancellation changed physical roster or retained removed head", err)
	}
}
