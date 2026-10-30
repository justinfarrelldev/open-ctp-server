package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestObservedGovernorInventoryOwnFrameForeignNoninterferenceAndIsolation(t *testing.T) {
	state, _ := ownedGovernorBuildFixture(t)
	in := ownedRallyPassInput(t, state)
	before, err := ObserveOwnedGovernorInventory(context.Background(), in)
	if err != nil || !before.Known {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(before)
	in.Projection.Units = append(in.Projection.Units, visibility.UnitProjection{ID: "FOREIGN_ARMY_CANARY", OwnerID: "foreign", TypeID: "UNSUPPORTED_FOREIGN_PRIVATE_TYPE", TileID: "home", Health: 999})
	in.Projection.Cities = append(in.Projection.Cities, visibility.CityProjection{ID: "FOREIGN_CITY_CANARY", OwnerID: "foreign", TileID: "home", Queue: []engine.ProductionItem{{ID: "FOREIGN_QUEUE_CANARY", Kind: "unknown"}}})
	after, err := ObserveOwnedGovernorInventory(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	other, _ := json.Marshal(after)
	if !bytes.Equal(raw, other) || bytes.Contains(other, []byte("CANARY")) {
		t.Fatal("foreign units/queue/placement changed OWN inventory or disclosed private type")
	}
	after.Owned[0].TypeID = "changed"
	if before.Owned[0].TypeID == "changed" {
		t.Fatal("independent frames share caller-mutable roster")
	}
	for _, city := range in.Projection.Cities {
		if city.OwnerID == "own" {
			for _, item := range city.Queue {
				if item.ID == "changed" {
					t.Fatal("observation mutated projected queue")
				}
			}
		}
	}
}
func TestObservedGovernorInventoryMissingFactsStayUnknownAndMalformedOwnFactsReject(t *testing.T) {
	for _, kind := range []string{"contract", "future-contract", "missing-actor", "stale-city", "old-city", "off-map", "duplicate-unit", "unknown-type", "bad-cargo", "duplicate-city", "same-cell", "unknown-head"} {
		t.Run(kind, func(t *testing.T) {
			state, _ := ownedGovernorBuildFixture(t)
			in := ownedRallyPassInput(t, state)
			unknown := false
			switch kind {
			case "contract":
				in.Projection.Contract = nil
				unknown = true
			case "future-contract":
				in.Projection.Contract.Version++
				unknown = true
			case "missing-actor":
				in.Projection.Players = nil
				unknown = true
			case "stale-city":
				in.Projection.Cities[0].Stale = true
				unknown = true
			case "old-city":
				in.Projection.Cities[0].Observed--
				unknown = true
			case "off-map":
				in.Projection.Units[0].InSpace = true
				unknown = true
			case "duplicate-unit":
				for _, u := range in.Projection.Units {
					if u.OwnerID == "own" {
						in.Projection.Units = append(in.Projection.Units, u)
						break
					}
				}
			case "unknown-type":
				for n := range in.Projection.Units {
					if in.Projection.Units[n].OwnerID == "own" {
						in.Projection.Units[n].TypeID = "missing-type"
						break
					}
				}
			case "bad-cargo":
				for n := range in.Projection.Units {
					if in.Projection.Units[n].OwnerID == "own" {
						in.Projection.Units[n].TransportID = "missing-parent"
						break
					}
				}
			case "duplicate-city":
				in.Projection.Cities = append(in.Projection.Cities, in.Projection.Cities[0])
			case "same-cell":
				city := in.Projection.Cities[0]
				city.ID = "second-on-same-cell"
				in.Projection.Cities = append(in.Projection.Cities, city)
			case "unknown-head":
				in.Projection.Cities[0].Queue = []engine.ProductionItem{{ID: "unknown-unit", Kind: engine.ProductionUnit}}
			}
			frame, err := ObserveOwnedGovernorInventory(context.Background(), in)
			if unknown {
				if err != nil || frame.Known || frame.Owned != nil || frame.Cities != nil {
					t.Fatal("missing native census facts became a complete empty/partial roster", err)
				}
			} else if err == nil {
				t.Fatal("malformed current own inventory admitted")
			}
		})
	}
}
func TestObservedGovernorInventoryDoesNotIndexUnrelatedMapGeometry(t *testing.T) {
	state, _ := ownedGovernorBuildFixture(t)
	small := ownedRallyPassInput(t, state)
	huge := small
	huge.Projection.Tiles = make([]visibility.TileProjection, 1000000)
	ctx := context.Background()
	smallAllocs := testing.AllocsPerRun(10, func() {
		if _, err := ObserveOwnedGovernorInventory(ctx, small); err != nil {
			t.Fatal(err)
		}
	})
	hugeAllocs := testing.AllocsPerRun(10, func() {
		if _, err := ObserveOwnedGovernorInventory(ctx, huge); err != nil {
			t.Fatal(err)
		}
	})
	if hugeAllocs != smallAllocs {
		t.Fatalf("own inventory allocated by unrelated map geometry: %v -> %v", smallAllocs, hugeAllocs)
	}
}

func TestObservedGovernorInventoryAssessmentRejectsMutationStalenessAndForeignPolicy(t *testing.T) {
	state, policy := ownedGovernorBuildFixture(t)
	in := ownedRallyPassInput(t, state)
	ctx := context.Background()
	frame, err := ObserveOwnedGovernorInventory(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	changed := frame
	changed.Owned = append([]retail.GovernorOwnedUnit(nil), frame.Owned...)
	changed.Owned[0].TypeID = "fabricated"
	if _, _, err := AssessObservedGovernorDemand(ctx, in, policy, changed, retail.GovernorDemandInput{}); err == nil {
		t.Fatal("mutated roster certified as current")
	}
	stale := in
	stale.Projection.Revision++
	if _, _, err := AssessObservedGovernorDemand(ctx, stale, policy, frame, retail.GovernorDemandInput{}); err == nil {
		t.Fatal("stale observation reused")
	}
	wrong := *policy
	wrong.hash = "foreign-catalog"
	if _, _, err := AssessObservedGovernorDemand(ctx, in, &wrong, frame, retail.GovernorDemandInput{}); err == nil {
		t.Fatal("different static policy rebound native demand")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := ObserveOwnedGovernorInventory(cancelled, in); err == nil {
		t.Fatal("cancelled census ignored")
	}
	if _, err := ObserveOwnedGovernorInventory(nil, in); err == nil {
		t.Fatal("nil context admitted")
	}
}
