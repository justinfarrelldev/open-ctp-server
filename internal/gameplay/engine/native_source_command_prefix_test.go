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

func TestLockedNativeDecisionDeclinesChangedCommand(t *testing.T) {
	original := State{Revision: 97}
	advanced := State{Revision: 98}
	cmd := Command{ActorPlayerID: "account-2", ID: "original", Payload: []byte(`{"key":1}`)}
	for _, kind := range []string{"actor", "body", "id", "context", "match"} {
		t.Run(kind, func(t *testing.T) {
			p := NativeCommandPrefix{owned: true, after: &advanced, expected: cloneNativeProgressCommand(cmd)}
			actual := original
			submitted := cloneNativeProgressCommand(cmd)
			ctx := context.Background()
			var poll context.Context = ctx
			switch kind {
			case "actor":
				submitted.ActorPlayerID = "account-7"
			case "body":
				submitted.Payload[7] = '2'
			case "id":
				submitted.ID = "replacement"
			case "context":
				poll = context.WithValue(ctx, struct{}{}, true)
			}
			hit := p.resume(poll, &actual, &submitted, nil)
			if hit != (kind == "match") {
				t.Fatal("wrong owned resume", hit)
			}
			if hit {
				if actual.Revision != 98 || p.resume(poll, &actual, &submitted, nil) {
					t.Fatal("ownership not transferred exactly once")
				}
			} else if actual.Revision != 97 {
				t.Fatal("miss changed actual state")
			}
		})
	}
}
