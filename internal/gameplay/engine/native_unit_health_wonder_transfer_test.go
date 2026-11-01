package engine

import "testing"

func TestNativeUnitHealthCapturedWonderAddsExactHPAndRefreshesBothOwnerMaximums(t *testing.T) {
	state, rt := nativeExactHealthState(t)
	state.Cities = []City{{ID: "captured", OwnerID: "player-b", TileID: state.Tiles[1].ID, Population: 1}}
	state.Wonders = []Wonder{{ID: "hp", OwnerID: "player-b", CityID: "captured", Effects: []Effect{{Kind: EffectIncreaseHP, Value: 5}}}}
	appendNativeHealthUnit(t, &state, "new-owner", "player-a", state.Tiles[0].ID)
	appendNativeHealthUnit(t, &state, "old-owner", "player-b", state.Tiles[1].ID)
	if err := SetNativeUnitHealth(&state.Units[0], .5); err != nil {
		t.Fatal(err)
	}
	if _, err := captureCityAt(&state, "player-a", state.Tiles[1].ID, rt); err != nil {
		t.Fatal(err)
	}
	if state.Units[0].NativeHealth.Current != 5.5 || state.Units[0].MaxHealth != 15 {
		t.Fatal("new owner exact bonus", state.Units[0])
	}
	if state.Units[1].NativeHealth.Current != 15 || state.Units[1].MaxHealth != 10 {
		t.Fatal("old owner maximum is derived, current is retained", state.Units[1])
	}
}
