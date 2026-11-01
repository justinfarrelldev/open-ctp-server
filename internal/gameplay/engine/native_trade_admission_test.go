package engine

import (
	"bytes"
	"fmt"
	"testing"
)

// The new trade profile must never fall through to the legacy scalar-capacity,
// straight-line/good-guess route body while actual source pool/cell callbacks
// are still unavailable. Component path existence is not mechanical admission.
func TestNativeTradeSelectedProfileDoesNotExecuteLegacyRouteBody(t *testing.T) {
	state, _ := nativeRoutesState(t)
	for n := 0; n < 8; n++ {
		appendNativeTrader(t, &state, fmt.Sprintf("trader-%d", n), "player-a")
	}
	state.Cities = []City{{ID: "source", OwnerID: "player-a", TileID: state.Tiles[0].ID, Population: 1}, {ID: "destination", OwnerID: "player-a", TileID: state.Tiles[1].ID, Population: 1}}
	rt, err := runtimeRulesForState(state)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"source", "destination"} {
		if err := initializeNativeCityEconomy(&state, id, rt); err != nil {
			t.Fatal(err)
		}
	}
	before, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal("fresh source-city fixture", err)
	}
	if err := createTradeRoute(&state, "player-a", CreateTradeRoutePayload{SourceCityID: "source", DestinationCityID: "destination"}, rt); err == nil {
		t.Fatal("selected source trade silently executed legacy route physics")
	}
	after, err := CanonicalStateJSON(state)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("unavailable route body published", err)
	}
}
