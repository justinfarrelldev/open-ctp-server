package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func TestNativeCreatedArmySettlerRegistersWithoutBorrowingEscort(t *testing.T) {
	settler := Unit{ID: "settler", OwnerID: "at-war-owner", ArmyID: "born", TileID: "home", TypeID: "SETTLER"}
	guard := Unit{ID: "guard", OwnerID: settler.OwnerID, ArmyID: "defense", TileID: "home"}
	army := Army{ID: "born", OwnerID: settler.OwnerID, UnitIDs: []string{"settler"}}
	state := State{Units: []Unit{guard, settler}, Armies: []Army{army, {ID: "defense", OwnerID: settler.OwnerID, UnitIDs: []string{"guard"}}}}
	r := &rules.RuntimeRules{Units: []rules.RuntimeUnitDefinition{{ID: "SETTLER", NativeSettlement: &rules.RuntimeNativeUnitSettlement{Land: true}}}}
	squad, err := nativeCreatedArmySquad(state, army, r)
	if err != nil || len(squad.Agents) != 1 || squad.ID != "born" || squad.Agents[0].ID != "born" || !squad.Agents[0].Executable || state.Units[0].ArmyID != "defense" {
		t.Fatalf("settler birth grouped an unrelated unit or needed a diplomatic decision: %+v, %v", squad, err)
	}
	army.UnitIDs = []string{"guard"}
	if _, err := nativeCreatedArmySquad(state, army, r); err == nil {
		t.Fatal("borrowed another army's member")
	}
}
