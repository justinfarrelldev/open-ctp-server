package engine

import (
	"encoding/json"
	"reflect"
	"testing"
)

// Actual established native constructors, not claimed owner-year/Driver
// histories. Compare complete states/errors against the original cache at
// first, warm, disabled and over-budget reads, never only a checksum/projection.
func TestDecodedStateCacheNativeConstructorCorpusMatchesOriginal(t *testing.T) {
	economy, _ := nativeEconomyState(t)
	worlds := []State{richState(), economy}
	for _, mode := range []string{"sequential", "long_turn", "simultaneous", "hybrid"} {
		worlds = append(worlds, nativeSourceTurnFixture(t, mode))
	}
	for i, world := range worlds {
		raw, err := json.Marshal(world)
		if err != nil {
			t.Fatal(err)
		}
		canonical, err := CanonicalStateJSON(world)
		if err != nil {
			t.Fatal("constructor world", i, err)
		}
		for _, bytes := range [][]byte{raw, canonical} {
			for _, limits := range [][2]int{{2, 8 << 20}, {0, 8 << 20}, {2, 1}} {
				old := newOriginalDecodedStateCache(limits[0], limits[1])
				next := newDecodedStateCache(limits[0], limits[1])
				for read := 0; read < 3; read++ {
					want, e1 := old.decode(bytes)
					got, e2 := next.decode(bytes)
					if !reflect.DeepEqual(e1, e2) || !reflect.DeepEqual(want, got) {
						t.Fatal("native first/warm/fallback differs", i, limits, read, e1, e2)
					}
					if e2 != nil {
						t.Fatal("valid corpus not admitted", i, e2)
					}
					if len(got.Rules.Definitions) > 0 {
						got.Rules.Definitions[0] = 'x'
					}
					if len(got.Players) > 0 {
						got.Players[0].ID = "caller mutation"
					}
				}
			}
		}
	}
}
