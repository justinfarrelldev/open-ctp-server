package visibility

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestLegacyIndependentWarriorProjectsCellAssault(t *testing.T) {
	pin, err := rules.ServerOwnedSyntheticRuleset()
	if err != nil {
		t.Fatal(err)
	}
	state := fixtureState()
	state.Rules = engine.RulesPin{Version: pin.CompatibilityVersion, ContentHash: pin.ContentHash, Definitions: pin.CanonicalJSON}
	state.Cities = []engine.City{{ID: "athens", OwnerID: "b", TileID: "1,0"}}
	state.Nations = []engine.Nation{{ID: "a"}, {ID: "b"}}
	state.Units = []engine.Unit{
		{ID: "warrior", OwnerID: "a", TileID: "0,0", Domain: engine.DomainLand, Movement: 100, MaxMovement: 100, Attack: 10, Defense: 10, Firepower: 1, Armor: 1, Health: 10, MaxHealth: 10, VisibilityRange: 2, Effects: []engine.Effect{{ID: "land", Kind: engine.EffectCanAttackLand}}},
		{ID: "settler", OwnerID: "b", TileID: "1,0", Domain: engine.DomainLand, Defense: 10, Firepower: 1, Armor: 1, Health: 10, MaxHealth: 10, Effects: []engine.Effect{{ID: "settle", Kind: engine.EffectSettler}, {ID: "civilian", Kind: engine.EffectCivilian}}},
	}
	state.Armies = nil
	state, err = Update(state)
	if err != nil {
		t.Fatal(err)
	}
	inspector, err := engine.NewInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	want := inspector.CellCombatAction(context.Background(), "a", "", "warrior", "1,0")
	if len(want) == 0 {
		t.Fatal("fixture has no ordinary cell quote")
	}
	projection, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	for _, action := range projection.LegalActions {
		if action.Command != engine.CommandCombat || action.EntityID != "warrior" {
			continue
		}
		var payload map[string]string
		if err := json.Unmarshal(action.Payload, &payload); err != nil || payload["attacker_unit_id"] != "warrior" || payload["target_tile_id"] != "1,0" || payload["admission_version"] != engine.LegacyCellCombatAdmissionVersion {
			t.Fatalf("wrong ordinary attack payload: %s (%v)", action.Payload, err)
		}
		return
	}
	t.Fatal("viewer had no ordinary attack action for the adjacent settler")
}
