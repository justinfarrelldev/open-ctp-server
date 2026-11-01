package engine

import (
	"testing"
)

// Player::AddWonder -> UnitData::AddWonderHPBonus adds to double m_hp,
// including cargo and space members of the owner's actual unit array.
func TestNativeUnitHealthWonderCompletionAddsToExactCurrent(t *testing.T) {
	state, rt := nativeExactHealthState(t)
	appendNativeHealthUnit(t, &state, "own", "player-a", state.Tiles[0].ID)
	appendNativeHealthUnit(t, &state, "foreign", "player-b", state.Tiles[1].ID)
	if err := SetNativeUnitHealth(&state.Units[0], .5); err != nil {
		t.Fatal(err)
	}
	wonder := Wonder{ID: "hp-wonder", OwnerID: "player-a", CityID: "home", Effects: []Effect{{ID: "hp", Kind: EffectIncreaseHP, Value: 5}}}
	state.Wonders = append(state.Wonders, wonder)
	if err := applyWonderCompletionEffects(&state, wonder, rt); err != nil {
		t.Fatal(err)
	}
	if state.Units[0].NativeHealth.Current != 5.5 || state.Units[0].Health != 6 || state.Units[0].MaxHealth != 15 {
		t.Fatal("wonder completion wrote only the integer display mirror", state.Units[0])
	}
	if state.Units[1].NativeHealth.Current != 10 {
		t.Fatal("foreign owner received HP", state.Units[1])
	}
	if _, err := CanonicalStateJSON(state); err != nil {
		t.Fatal(err)
	}
}

func TestNativeUnitHealthTerrainHealPreservesFraction(t *testing.T) {
	state, _ := nativeExactHealthState(t)
	appendNativeHealthUnit(t, &state, "own", "player-a", state.Tiles[0].ID)
	if err := SetNativeUnitHealth(&state.Units[0], .5); err != nil {
		t.Fatal(err)
	}
	state.Overlays = []TileOverlay{{ID: "heal", TileID: state.Units[0].TileID, OwnerID: "player-a", Kind: "improvement", HealRatePercent: 15}}
	if err := healUnitFromTerrainImprovements(&state, &state.Units[0]); err != nil {
		t.Fatal(err)
	}
	if state.Units[0].NativeHealth.Current != 2 || state.Units[0].Health != 2 {
		t.Fatal("terrain heal used rounded display HP or rounded the increment", state.Units[0])
	}
}

// This shared ordinary compatibility refresh is not certification of native
// ResetMovement's separate raw MaxHPr formula. Its HP ratio must nevertheless
// read exact Current, not the living-half-hitpoint ceiling display.
func TestNativeUnitHealthCompatibilityMovementReadsExactCurrent(t *testing.T) {
	unit := Unit{Domain: DomainLand, MaxMovement: 100, MaxHealth: 10, Health: 1, NativeHealth: &NativeUnitHealth{Version: NativeUnitHealthVersion, Current: .5}}
	if got := refreshedUnitMovement(State{}, unit, 100); got != 5 {
		t.Fatal("movement consumed display mirror", got)
	}
}
