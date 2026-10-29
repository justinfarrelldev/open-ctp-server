package ai

import (
	"context"
	"errors"
	"math"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestOwnedArmyObserverUsesNativeTypeStatsRatherThanCombatContextOverrides(t *testing.T) {
	input := ownArmyFixture()
	input.Units[0].Attack = 999
	input.Units[0].Defense = 888
	input.Units[0].Ranged = 777
	input.Units[0].Firepower = 50
	input.Units[0].ZOC = false
	input.Units[0].CargoCapacity = 99
	snapshot, err := ObserveOwnedArmies(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	strength := snapshot.Agents[0].Agent.Strength
	if strength.Attack != 18 || strength.Defense != 16 || strength.Ranged != 3 || strength.Transport != 0 || snapshot.Agents[0].Agent.Class&retail.ClassTransport != 0 || snapshot.Agents[0].Agent.Class&retail.ClassZOC == 0 {
		t.Fatalf("source Unit::GetAttack/GetDefense/record ranged/firepower/noZoc replaced with per-context counters: %+v", snapshot.Agents[0])
	}
}

func TestOwnedArmyObserverIgnoresForeignPrivateStatsCargoAndOrders(t *testing.T) {
	input := ownArmyFixture()
	expected, err := ObserveOwnedArmies(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	input.Units = append(input.Units, visibility.UnitProjection{ID: "a", OwnerID: "foreign", TypeID: "missing-secret", Attack: -1, Defense: math.MaxInt, Health: -1, TransportID: "hidden-cargo", ArmyID: "secret"})
	input.MovementOrders = []engine.MovementOrder{{PlayerID: "foreign", UnitID: "a", ArmyID: "secret", UnitIDs: []string{"hidden"}}}
	actual, err := ObserveOwnedArmies(context.Background(), input)
	if err != nil || !reflect.DeepEqual(expected, actual) {
		t.Fatal("foreign private/unit/cargo/order changes altered own scheduler resources")
	}
}
func TestOwnedArmyObserverRetainsNuclearClassOverrideAndOwnMovementOrderStatus(t *testing.T) {
	input := ownArmyFixture()
	input.Rules.Units[1].OriginalClass = &rules.RuntimeUnitClass{Version: rules.OriginalUnitClassVersion, VisionStandard: true, Nuclear: true, CanCaptureCity: true, CanBombard: true}
	input.MovementOrders = []engine.MovementOrder{{PlayerID: "own", UnitID: "a", ArmyID: "stack", UnitIDs: []string{"a", "b"}, CommandID: "previous-path"}}
	snapshot, err := ObserveOwnedArmies(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Agents[0].Agent.Class != retail.ClassExplore|retail.ClassSpecial || snapshot.Agents[0].Agent.NeedsOrders {
		t.Fatalf("nuclear/order source flags=%+v", snapshot.Agents[0])
	}
	input.Units[1].ArmyID = ""
	input.Units[1].ID = "stack"
	input.MovementOrders = nil
	snapshot, err = ObserveOwnedArmies(context.Background(), input)
	if err != nil || len(snapshot.Agents) != 2 || snapshot.Agents[0].Agent.ID == snapshot.Agents[1].Agent.ID {
		t.Fatal("virtual single-unit and army resource namespaces collided")
	}
}
func TestOwnedArmyObserverRejectsBadOwnGraphsProfilesCountsAndNumericOverflow(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*visibility.Projection)
	}{
		{"duplicate", func(p *visibility.Projection) { p.Units[1].ID = "a" }},
		{"split-stack", func(p *visibility.Projection) { p.Units[1].TileID = "elsewhere" }},
		{"legacy-profile", func(p *visibility.Projection) { p.Rules.Units[0].OriginalClass = nil }},
		{"future-profile", func(p *visibility.Projection) {
			p.Rules.Units[0].OriginalClass = &rules.RuntimeUnitClass{Version: "future"}
		}},
		{"missing-carrier", func(p *visibility.Projection) { p.Units[0].ArmyID = ""; p.Units[0].TransportID = "missing" }},
		{"self-cycle", func(p *visibility.Projection) { p.Units[0].ArmyID = ""; p.Units[0].TransportID = "a" }},
		{"nested-cycle", func(p *visibility.Projection) {
			p.Units[0].ArmyID = ""
			p.Units[1].ArmyID = ""
			p.Units[0].TransportID = "b"
			p.Units[1].TransportID = "a"
		}},
		{"over-capacity", func(p *visibility.Projection) {
			p.Units[0].ArmyID = ""
			p.Units[0].TransportID = "b"
			p.Units[1].CargoCapacity = 0
		}},
		{"foreign-order-member", func(p *visibility.Projection) {
			p.MovementOrders = []engine.MovementOrder{{PlayerID: "own", UnitID: "a", ArmyID: "stack", UnitIDs: []string{"a", "foreign"}, CommandID: "forged"}}
		}},
		{"product-overflow", func(p *visibility.Projection) {
			p.Rules.Units[0].Attack = math.MaxInt32
			p.Units[0].Health = math.MaxInt32
			p.Rules.Units[0].Firepower = math.MaxInt32
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := ownArmyFixture()
			test.change(&input)
			if _, err := ObserveOwnedArmies(context.Background(), input); err == nil {
				t.Fatal("invalid own resource admission succeeded")
			}
		})
	}
}
func TestOwnedArmyObserverKeepsWideExactStrengthAndCancellation(t *testing.T) {
	input := ownArmyFixture()
	input.Units = input.Units[:1]
	input.Rules.Units[0].Attack = 1 << 20
	input.Units[0].Health = 1 << 10
	input.Rules.Units[0].Firepower = 4
	snapshot, err := ObserveOwnedArmies(context.Background(), input)
	if err != nil || snapshot.Agents[0].Agent.Strength.Attack != float64(int64(1)<<32) {
		t.Fatal("safe wide source strength was wrapped/narrowed")
	}
	if _, err := ObserveOwnedArmies(nil, input); err == nil {
		t.Fatal("nil context admitted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ObserveOwnedArmies(ctx, input); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled own army observation ran")
	}
}
