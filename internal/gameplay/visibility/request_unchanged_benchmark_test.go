package visibility

import (
	"fmt"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

// Full existing CPU request stages: pre-fog, actual ordinary command, post-fog,
// complete requesting-player projection and canonical persistence serialization.
// Not DB/auth/network, native AI turns or terminal-game acceptance.
func BenchmarkUnchangedNoopRequest9800(b *testing.B) {
	seed := requestWorkCanonicalWorld(b)
	for _, reuse := range []bool{false, true} {
		b.Run(fmt.Sprint(reuse), func(b *testing.B) {
			b.ReportAllocs()
			// One complete untimed warmup per case; never mix cold rule/copy
			// plan construction into only the first reference sample.
			for n := -1; n < b.N; n++ {
				if n == 0 {
					b.ResetTimer()
				}
				before, err := Update(seed)
				if err != nil {
					b.Fatal(err)
				}
				next, _, _, err := engine.Apply(before, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "noop-benchmark", ActorPlayerID: "a", Type: engine.CommandNoop, Payload: []byte(`{}`)}, seed.Rules, engine.Sources{Clock: topologyClock{}, IDs: &topologyIDs{}, RNG: topologyRNG{}})
				if err != nil {
					b.Fatal(err)
				}
				if reuse {
					next, err = UpdateAfterCommand(before, next, engine.CommandNoop)
				} else {
					next, err = Update(next)
				}
				if err != nil {
					b.Fatal(err)
				}
				if _, err = AIInput(next, "a"); err != nil {
					b.Fatal(err)
				}
				if _, err = engine.CanonicalStateJSON(next); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// Changed-unit fallback must not pay whole-world dependency comparison before
// discovering movement. Both roots are independently admitted, like execution.
func BenchmarkChangedUnitObservationBoundary9800(b *testing.B) {
	seed := requestWorkCanonicalWorld(b)
	seed.Units = []engine.Unit{{ID: "scout", OwnerID: "a", TileID: "0,0"}}
	before, err := Update(seed)
	if err != nil {
		b.Fatal(err)
	}
	raw, err := engine.CanonicalStateJSON(before)
	if err != nil {
		b.Fatal(err)
	}
	after, err := engine.DecodeCanonicalStateJSON(raw)
	if err != nil {
		b.Fatal(err)
	}
	after.Units[0].TileID = "1,0"
	for _, reuse := range []bool{false, true} {
		b.Run(fmt.Sprint(reuse), func(b *testing.B) {
			b.ReportAllocs()
			for n := -1; n < b.N; n++ {
				if n == 0 {
					b.ResetTimer()
				}
				if reuse {
					_, err = UpdateAfterCommand(before, after, engine.CommandMoveUnit)
				} else {
					_, err = Update(after)
				}
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
