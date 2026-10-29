package ai

import (
	"context"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func ownArmyFixture() visibility.Projection {
	profile := &rules.RuntimeUnitClass{Version: rules.OriginalUnitClassVersion, VisionStandard: true, CanCaptureCity: true, CanBombard: true}
	return visibility.Projection{ViewerPlayerID: "own", Revision: 7, Turn: 12, Rules: &visibility.RulesProjection{Units: []rules.RuntimeUnitDefinition{{ID: "A", Attack: 2, Defense: 4, Ranged: 1, Health: 10, Firepower: 1, ZOC: true, ProductionCost: 10, OriginalClass: profile}, {ID: "B", Attack: 3, Defense: 1, Health: 10, Firepower: 2, ProductionCost: 20, OriginalClass: profile}}}, Units: []visibility.UnitProjection{{ID: "a", TypeID: "A", OwnerID: "own", ArmyID: "stack", TileID: "tile", Attack: 2, Defense: 4, Ranged: 1, Health: 3, Firepower: 1, ZOC: true}, {ID: "b", TypeID: "B", OwnerID: "own", ArmyID: "stack", TileID: "tile", Attack: 3, Defense: 1, Health: 2, Firepower: 2}}}
}

// CTPAgent::Compute_Squad_Strength -> ArmyData::GetArmyStrength uses each
// contributing own unit's attack/defense/ranged*HP*firepower, and source value.
func TestObservedOwnedArmyProducesExactSourceStrengthAndClass(t *testing.T) {
	input := ownArmyFixture()
	before := append([]visibility.UnitProjection(nil), input.Units...)
	snapshot, err := ObserveOwnedArmies(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	want := retail.Strength{Agents: 2, Attack: 18, Defense: 16, Ranged: 3, Defenders: 2, RangedUnits: 1, Value: 30}
	if len(snapshot.Agents) != 1 || snapshot.PlayerID != "own" || snapshot.Revision != 7 || snapshot.Turn != 12 {
		t.Fatalf("owned roster identity=%+v", snapshot)
	}
	army := snapshot.Agents[0]
	if army.Kind != "army" || army.EntityID != "stack" || army.Agent.ID != "army:stack" || army.Agent.Strength != want || army.Agent.Class != (retail.ClassExplore|retail.ClassAttack|retail.ClassDefend|retail.ClassCapture|retail.ClassZOC|retail.ClassBombard) || !army.Agent.Executable || !army.Agent.NeedsOrders || army.Civilian || !reflect.DeepEqual(army.UnitIDs, []string{"a", "b"}) {
		t.Fatalf("source owned army=%+v want strength %+v", army, want)
	}
	if !reflect.DeepEqual(input.Units, before) {
		t.Fatal("owned observer mutated ordinary viewer snapshot")
	}
}

// AI-018 uses cargo's OWN hitpoints and safely empty no-cargo lists. Loaded
// carriers contribute cargo strength/value, not additional carrier combat; class
// and agent count remain based on top-level carrier army, with actual free slots.
func TestObservedOwnedCarrierUsesCargoHPAndSourceTopLevelClass(t *testing.T) {
	input := ownArmyFixture()
	input.Rules.Units[0].Defense = 1
	input.Rules.Units[1].Defense = 4
	carrier := rules.RuntimeUnitDefinition{ID: "C", Attack: 9, Defense: 9, Health: 10, Firepower: 1, TransportCapacity: 3, ProductionCost: 999, OriginalClass: &rules.RuntimeUnitClass{Version: rules.OriginalUnitClassVersion, VisionStandard: true, SeaMovement: true, CanCaptureCity: true}}
	input.Rules.Units = append(input.Rules.Units, carrier)
	input.Units = []visibility.UnitProjection{{ID: "carrier", TypeID: "C", OwnerID: "own", TileID: "sea", Domain: "sea", Attack: 9, Defense: 9, Health: 1, Firepower: 1, CargoCapacity: 3}, {ID: "a", TypeID: "A", OwnerID: "own", TransportID: "carrier", Attack: 2, Defense: 1, Ranged: 1, Health: 2, Firepower: 1}, {ID: "b", TypeID: "B", OwnerID: "own", TransportID: "carrier", Attack: 3, Defense: 4, Health: 7, Firepower: 2}}
	snapshot, err := ObserveOwnedArmies(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Agents) != 1 {
		t.Fatal("cargo incorrectly became independent schedulable armies")
	}
	army := snapshot.Agents[0]
	want := retail.Strength{Agents: 1, Transport: 1, Attack: 46, Defense: 58, Ranged: 2, Defenders: 2, RangedUnits: 1, Value: 30}
	if army.Agent.Strength != want || army.Agent.Class&retail.ClassDefend != 0 || army.Agent.Class&retail.ClassTransport == 0 || !reflect.DeepEqual(army.CargoIDs, []string{"a", "b"}) {
		t.Fatalf("carrier source semantics=%+v want %+v", army, want)
	}
}
