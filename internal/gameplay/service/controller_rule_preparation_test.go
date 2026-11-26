package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestControllerRulePreparationMatchesCompleteOriginalInputAndErrors(t *testing.T) {
	base := controllerInputState(t)
	imported, err := rules.ServerOwnedSyntheticRuleset()
	if err != nil {
		t.Fatal(err)
	}
	base.Rules = engine.RulesPin{Version: imported.CompatibilityVersion, ContentHash: imported.ContentHash, Definitions: imported.CanonicalJSON}
	base.AIControl.RulesHash = base.Rules.ContentHash
	for _, name := range []string{"valid", "no-definitions", "null-definitions", "bad-definitions", "placeholder", "human", "terminal", "nil-context", "canceled"} {
		t.Run(name, func(t *testing.T) {
			raw, err := engine.CanonicalStateJSON(base)
			if err != nil {
				t.Fatal(err)
			}
			state, err := engine.DecodeCanonicalStateJSON(raw)
			if err != nil {
				t.Fatal(err)
			}
			ctx := context.Background()
			switch name {
			case "no-definitions":
				state.Rules.Definitions = nil
			case "null-definitions":
				state.Rules.Definitions = []byte("null")
			case "bad-definitions":
				state.Rules.Definitions = []byte("!")
			case "placeholder":
				state.Rules.Definitions = []byte(`{"version":"ctp2-supported-v2"}`)
			case "human":
				state.Players[0].Controller = engine.ControllerHuman
			case "terminal":
				state.Terminal.Ended = true
			case "nil-context":
				ctx = nil
			case "canceled":
				c, cancel := context.WithCancel(ctx)
				cancel()
				ctx = c
			}
			want, we := originalControllerInputFromSnapshot(ctx, state, 44, "account-7")
			got, ge := controllerInputFromSnapshot(ctx, state, 44, "account-7")
			if (we == nil) != (ge == nil) || we != nil && we.Error() != ge.Error() || we == nil && !reflect.DeepEqual(want, got) {
				t.Fatal("full input/error changed", we, ge)
			}
			if ge == nil {
				encoded, _ := json.Marshal(got)
				if bytes.Contains(encoded, []byte("FOREIGN_WORK_CANARY")) {
					t.Fatal("foreign private work crossed metadata scope")
				}
				if got.Work != nil {
					got.Work.Data[0] = '!'
					if !json.Valid(state.AIControl.Players[0].Data) {
						t.Fatal("returned work borrowed current snapshot")
					}
				}
			}
		})
	}
}
func TestControllerRulePreparationActualNativeProgramMatchesOriginalSource(t *testing.T) {
	state, p := nativeLockedSourceFixture(t)
	want, we := originalControllerInputFromSnapshot(context.Background(), state, 771, "account-7")
	got, ge := controllerInputFromSnapshot(context.Background(), state, 771, "account-7")
	if we != nil || ge != nil || !reflect.DeepEqual(want, got) || got.NativeProgram == nil || got.NativeProgram.ContentHash() != p.ContentHash() {
		t.Fatal("actual static native source metadata changed", we, ge)
	}
	old := testing.AllocsPerRun(3, func() {
		if _, err := originalControllerInputFromSnapshot(context.Background(), state, 771, "account-7"); err != nil {
			panic(err)
		}
	})
	prepared := testing.AllocsPerRun(3, func() {
		if _, err := controllerInputFromSnapshot(context.Background(), state, 771, "account-7"); err != nil {
			panic(err)
		}
	})
	t.Logf("actual native complete input old=%.0f prepared=%.0f allocations", old, prepared)
	if prepared >= old {
		t.Fatal("native rule preparation adds work instead of reusing its graph")
	}
}

func TestCapturedControllerFrontierMatchesBorrowedRead(t *testing.T) {
	path := os.Getenv("CTP_NATIVE_PAIRED_MATCH_STATE")
	if path == "" {
		t.Skip("requires matching fixture")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s, err := engine.DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	read := func(ctx context.Context) (bool, error) {
		input, err := controllerInputFromSnapshot(ctx, s, s.AIControl.GameID, "account-8")
		return input.NativeMatchingTask != nil, err
	}
	ctx := &controllerProjectionCallbackContext{Context: context.Background()}
	want, err := controllerInputFromSnapshot(ctx, s, s.AIControl.GameID, "account-8")
	if err != nil {
		t.Fatal(err)
	}
	got, err := controllerInputFromSnapshot(context.Background(), s, s.AIControl.GameID, "account-8")
	if err != nil || !reflect.DeepEqual(want, got) || got.NativeMatchingTask == nil {
		t.Fatalf("changed controller frontier: %v", err)
	}
	ctx.at, ctx.calls = ctx.calls, 0
	ctx.mutate = func() { s.NativeSourceTurn.Scheduler.Slots[31].Work.ExecCounts = nil }
	if ok, e := read(ctx); e == nil || ok {
		t.Fatal("projection borrowed admission after mutation")
	}
}

func BenchmarkControllerRulePreparation(b *testing.B) {
	imported, err := rules.ServerOwnedSyntheticRuleset()
	if err != nil {
		b.Fatal(err)
	}
	state := testState()
	state.Players[0].Controller = engine.ControllerAI
	state.Rules = engine.RulesPin{Version: imported.CompatibilityVersion, ContentHash: imported.ContentHash, Definitions: imported.CanonicalJSON}
	for _, prepared := range []bool{false, true} {
		name := "original"
		if prepared {
			name = "same-snapshot"
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for n := 0; n < b.N; n++ {
				var err error
				if prepared {
					_, err = controllerInputFromSnapshot(context.Background(), state, 44, "7")
				} else {
					_, err = originalControllerInputFromSnapshot(context.Background(), state, 44, "7")
				}
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

type controllerProjectionCallbackContext struct {
	context.Context
	calls, at int
	mutate    func()
}

func (c *controllerProjectionCallbackContext) Err() error {
	c.calls++
	if c.calls == c.at && c.mutate != nil {
		c.mutate()
	}
	return nil
}
func TestControllerRulePreparationFullAdapterRetainsFinalBorrowedPinRecheck(t *testing.T) {
	state := controllerInputState(t)
	imported, err := rules.ServerOwnedSyntheticRuleset()
	if err != nil {
		t.Fatal(err)
	}
	state.Rules = engine.RulesPin{Version: imported.CompatibilityVersion, ContentHash: imported.ContentHash, Definitions: imported.CanonicalJSON}
	state.AIControl.RulesHash = state.Rules.ContentHash
	counter := &controllerProjectionCallbackContext{Context: context.Background()}
	if _, err := originalControllerInputFromSnapshot(counter, state, 44, "account-7"); err != nil {
		t.Fatal(err)
	}
	run := func(prepared bool) (error, int) {
		candidate := state
		candidate.Rules.Definitions = append([]byte(nil), state.Rules.Definitions...)
		ctx := &controllerProjectionCallbackContext{Context: context.Background(), at: counter.calls, mutate: func() { candidate.Rules.Definitions[0] = '!' }}
		var e error
		if prepared {
			_, e = controllerInputFromSnapshot(ctx, candidate, 44, "account-7")
		} else {
			_, e = originalControllerInputFromSnapshot(ctx, candidate, 44, "account-7")
		}
		return e, ctx.calls
	}
	want, wc := run(false)
	got, gc := run(true)
	if want == nil || got == nil || want.Error() != got.Error() || wc != gc {
		t.Fatal("prepared metadata reused approval across final callback pin mutation", want, got, wc, gc)
	}
}

func TestControllerInputDoesNotRebuildOwnedStaticRulesAfterProjection(t *testing.T) {
	state := controllerInputState(t)
	imported, err := rules.ServerOwnedSyntheticRuleset()
	if err != nil {
		t.Fatal(err)
	}
	state.Rules = engine.RulesPin{Version: imported.CompatibilityVersion, ContentHash: imported.ContentHash, Definitions: imported.CanonicalJSON}
	state.AIControl.RulesHash = state.Rules.ContentHash
	ctx := context.Background()
	projection := testing.AllocsPerRun(32, func() {
		if _, err := visibility.ProjectContext(ctx, state, "account-7"); err != nil {
			panic(err)
		}
	})
	input := testing.AllocsPerRun(32, func() {
		if _, err := controllerInputFromSnapshot(ctx, state, 44, "account-7"); err != nil {
			panic(err)
		}
	})
	t.Logf("full projection %.0f allocations; controller input %.0f", projection, input)
	if input > projection+16 {
		t.Fatal("same immutable snapshot's static rules reconstructed after projection")
	}
}

// Benchmark the complete warm projection/adapter, not just the cache lookup.
func BenchmarkCapturedControllerRulesInput(b *testing.B) {
	path := os.Getenv("CTP_NATIVE_BATCH_CAPTURE")
	if path == "" {
		b.Skip("requires captured due native AI frontier")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		b.Fatal(err)
	}
	s, err := engine.DecodeCanonicalStateJSON(raw)
	if err != nil {
		b.Fatal(err)
	}
	due := dueAIPlayersForState(s.AIControl.GameID, s)
	if len(due) != 1 {
		b.Fatalf("expected one due actor, got %v", due)
	}
	read := func() {
		_, err := controllerInputFromSnapshot(context.Background(), s, s.AIControl.GameID, due[0].PlayerID)
		if err != nil {
			b.Fatal(err)
		}
	}
	warm, err := controllerInputFromSnapshot(context.Background(), s, s.AIControl.GameID, due[0].PlayerID)
	if err != nil {
		b.Fatal(err)
	}
	wire, err := json.Marshal(warm)
	if err != nil {
		b.Fatal(err)
	}
	b.Logf("revision %d actor %s encoded input SHA256 %x", s.Revision, due[0].PlayerID, sha256.Sum256(wire))
	b.ReportAllocs()
	b.ResetTimer()
	for j := 0; j < b.N; j++ {
		read()
	}
}
