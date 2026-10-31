package engine

import (
	"encoding/json"
	"testing"
)

func TestSourceCellEnvironmentCannotDisappearThroughRepeatedTilesEnvelope(t *testing.T) {
	state, _ := nativePhysicalWorldState(t)
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	for n := range state.Tiles {
		state.Tiles[n].NativeEnvironment = nil
	}
	legacy, err := json.Marshal(state.Tiles)
	if err != nil {
		t.Fatal(err)
	}
	forged := append(append([]byte{}, raw[:len(raw)-1]...), []byte(`,"tiles":`)...)
	forged = append(forged, legacy...)
	forged = append(forged, '}')
	if _, err := DecodeCanonicalStateJSON(forged); err == nil {
		t.Fatal("repeated tile envelope erased retained actual source environment")
	}
}
