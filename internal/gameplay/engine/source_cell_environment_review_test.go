package engine

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSingleTileEnvelopeDoesNotInspectIndividualCells(t *testing.T) {
	raw := []byte(`{"tiles":[` + strings.Repeat(`{"native_environment":{}},`, 511) + `{}]}`)
	n := testing.AllocsPerRun(4, func() {
		if err := validateSourceCellEnvironmentJSON(raw); err != nil {
			t.Fatal(err)
		}
	})
	if n > 64 {
		t.Fatalf("single envelope allocated %.0f times", n)
	}
	for _, c := range []struct {
		raw string
		bad bool
	}{{`{"tiles":[{},{}],"TiLes":[]}`, false}, {`{"tiles":3,"TILES":[{"Native_Environment":null}]}`, true}, {`{"tiles":[{"native_cell_objects":null}],"tiles":null}`, true}, {`{"tiles":[{"native_environment":null},1],"tiles":[]}`, false}} {
		if err := validateSourceCellEnvironmentJSON([]byte(c.raw)); (err != nil) != c.bad {
			t.Fatal(c.raw, err)
		}
	}
}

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
