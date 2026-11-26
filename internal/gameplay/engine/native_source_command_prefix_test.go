package engine

import (
	"context"
	"math"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeCommandPrefixRequiresActualInputs(t *testing.T) {
	for _, change := range []string{"match", "revision", "owner", "command", "fog", "rules", "poll", "rng", "work", "signed-zero"} {
		t.Run(change, func(t *testing.T) {
			before := State{Revision: 4, Fog: []FogObservation{{PlayerID: "ai", TileID: "old"}}}
			before.Nations = []Nation{{NativeEconomy: &NativeNationEconomyState{}}}
			expected := Command{ID: "next", ActorPlayerID: "ai", AI: &AIWorkTransition{ExpectedSequence: 1}}
			runtime := &rules.RuntimeRules{ContentHash: "pinned"}
			p := &NativeCommandPrefix{before: before, expected: expected, runtime: runtime, after: &State{Rules: RulesPin{Definitions: []byte("null")}, Revision: 4, Fog: []FogObservation{{TileID: "advanced"}}}}
			var err error
			p.wireBefore, err = captureGuardedWorld(before, runtime)
			if err != nil {
				t.Fatal(err)
			}
			actual := before
			actual.Fog = append([]FogObservation(nil), before.Fog...)
			r := *runtime
			cmd := cloneNativeProgressCommand(expected)
			var poll context.Context = context.Background()
			switch change {
			case "revision":
				actual.Revision++
			case "owner":
				cmd.ActorPlayerID = "other"
			case "command":
				cmd.ID = "different"
			case "fog":
				actual.Fog[0].TileID = "new"
			case "work":
				cmd.AI.ExpectedSequence++
			case "rng":
				actual.RNG = []RNGDomainState{{Domain: "changed"}}
			case "rules":
				r.ContentHash = "different"
			case "signed-zero":
				actual.Nations = []Nation{{NativeEconomy: &NativeNationEconomyState{RawOverseasDefeat: math.Copysign(0, -1)}}}
			case "poll":
				poll = context.WithValue(context.Background(), struct{}{}, true)
			}
			orig := actual
			hit := p.resume(poll, &actual, &cmd, &r)
			if hit != (change == "match") {
				t.Fatal("unexpected resume", hit)
			}
			if hit {
				actual.Fog[0].TileID = "write"
				if p.after.Fog[0].TileID != "advanced" {
					t.Fatal("execution aliased the sealed suffix input")
				}
			} else if !reflect.DeepEqual(actual, orig) {
				t.Fatal("published on miss")
			}
		})
	}
}
