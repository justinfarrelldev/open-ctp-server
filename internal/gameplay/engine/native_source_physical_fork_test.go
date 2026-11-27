package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/jsoncopy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestArmyEventForkFixedRemainder(t *testing.T) {
	s := phaseTailSession(t)
	owned, err := copyOwnedStateFields(*s.state)
	if err != nil {
		t.Fatal(err)
	}
	next, err := copyOwnedStateFields(owned)
	if err != nil {
		t.Fatal(err)
	}
	if !samePhysicalRemainder(armyEventWrites, owned, next) {
		t.Fatal("stable remainder rejected")
	}
	owned.AchievedFeatIDs = []string{}
	if samePhysicalRemainder(armyEventWrites, owned, next) {
		t.Fatal("nil/empty accepted")
	}
	if samePhysicalValue(reflect.ValueOf(math.Copysign(0, -1)), reflect.ValueOf(0.0)) {
		t.Fatal("signed zero conflated")
	}
}

func TestPhysicalVisionWriteSet(t *testing.T) {
	s := nativeSourceVisionQueue(t)
	cold, err := s.cloneTrial()
	if err != nil {
		t.Fatal(err)
	}
	in := *cold.state
	in.NativeSourceTurn = cloneNativeSourceTurn(in.NativeSourceTurn)
	codec, err := copyOwnedStateFields(in)
	if err != nil {
		t.Fatal(err)
	}
	seed := seedPhysicalFork(visionEventWrites, in, codec)
	writer := cloneNativeSourceTurn(codec.NativeSourceTurn)
	f := seed.afterWriter(writer)
	in.NativeSourceTurn = writer
	next, ok := f.copyFields(in)
	if !ok {
		t.Fatal("missed certified vision fork")
	}
	rebound := in
	other := *in.NativeSourceTurn
	rebound.NativeSourceTurn = &other
	if _, ok := f.copyFields(rebound); ok {
		t.Fatal("fork crossed a different header with identical scheduler")
	}
	want, err := copyOwnedStateFields(in)
	if err != nil {
		t.Fatal(err)
	}
	if !samePhysicalValue(reflect.ValueOf(next), reflect.ValueOf(want)) {
		t.Fatal("codec representation mismatch")
	}
	if &next.Tiles[0] != &in.Tiles[0] || &next.Nations[0] != &in.Nations[0] || next.NativeSourceTurn.Scheduler != codec.NativeSourceTurn.Scheduler || next.Units[0].NativeVision == in.Units[0].NativeVision || &next.Cities[0] == &in.Cities[0] {
		t.Fatal("wrong vision write ownership")
	}
}

// Use the actual entered EntrenchOrder (the execution continuation of PG97's
// move command). Marshal captures omit the observation recorder; install an
// active recorder to exercise that non-wire root in the differential too.
func TestCapturedPhysicalArmySuccessors(t *testing.T) {
	path := os.Getenv("CTP_NATIVE_ENTRENCH_ORDER_STATE")
	if path == "" {
		t.Skip("set CTP_NATIVE_ENTRENCH_ORDER_STATE to the entered order capture")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, fail := range []bool{false, true} {
		t.Run(fmt.Sprintf("exhausted=%t", fail), func(t *testing.T) {
			run := func(hot bool) (State, error) {
				var world State
				if err := json.Unmarshal(raw, &world); err != nil {
					t.Fatal(err)
				}
				h := cloneNativeSourceTurn(world.NativeSourceTurn)
				world.NativeSourceTurn = h
				world.AIObservationTrace = &aiObservationTrace{physicalRecorder: &aiPhysicalBodyRecorder{scope: &aiPhysicalBodyScope{commandID: "move"}, referenced: map[string]bool{}, removed: map[string]bool{}}}
				if fail {
					h.Generation = math.MaxUint64 - 2
					h.Events.Current.CallbackFrameGeneration = h.Generation
				}
				r, err := runtimeRulesForState(world)
				if err != nil {
					t.Fatal(err)
				}
				s := nativeSourceResolutionSession{state: &world, runtime: r, actor: h.Actor, processing: true, ctx: context.Background()}
				var f *physicalEventFork
				if hot {
					f = new(physicalEventFork)
				}
				if err := s.runNativeSourceEntrench(f); err != nil {
					t.Fatal("order", err)
				}
				for _, kind := range []NativeSourceEventKind{NativeSourceEventEntrenchUnit, NativeSourceEventBeginTurnExecute} {
					if hot {
						if !f.follows(world.NativeSourceTurn) {
							t.Fatal("lost successor", kind)
						}
						err = s.beginPrivateWriterSuccessor()
						f.turn = world.NativeSourceTurn
					} else {
						err = beginNativeSourceEvent(&world, &s)
					}
					if err != nil {
						t.Fatal("entry", err)
					}
					entered := world
					recorder := entered.AIObservationTrace.physicalRecorder
					if kind == NativeSourceEventEntrenchUnit {
						err = s.runNativeSourceEntrench(f)
					} else {
						err = s.runEmptyArmyExecution(f)
					}
					if err != nil {
						if !fail || kind != NativeSourceEventEntrenchUnit || world.NativeSourceTurn != entered.NativeSourceTurn || world.NativeSourceTurn.Events.Current.Kind != kind {
							t.Fatal("lost committed entry", err)
						}
						a, _, index, e := nativeSourceEntrenchBinding(world, *world.NativeSourceTurn.Events.Current)
						if e != nil || a.NativeBegin.Entrench.Units[index].Consumed {
							t.Fatal("consumed failed entrench", e)
						}
						return world, err
					}
					if hot && (&entered.Tiles[0] != &world.Tiles[0] || &entered.Nations[0] != &world.Nations[0] || entered.NativeSourceTurn.Scheduler != world.NativeSourceTurn.Scheduler || recorder == world.AIObservationTrace.physicalRecorder || recorder.scope != world.AIObservationTrace.physicalRecorder.scope) {
						t.Fatal("wrong retained roots", kind)
					}
				}
				return world, nil
			}
			got, gerr := run(true)
			want, werr := run(false)
			if fail != (gerr != nil) || fmt.Sprint(gerr) != fmt.Sprint(werr) || !reflect.DeepEqual(got, want) {
				t.Fatal("different full state, recorder or error", gerr, werr)
			}
		})
	}
}

func certifiedVisionSession(t *testing.T) (*nativeSourceResolutionSession, physicalEventFork) {
	t.Helper()
	s, err := nativeSourceVisionQueue(t).cloneTrial()
	if err != nil {
		t.Fatal(err)
	}
	s.state.NativeSourceTurn = cloneNativeSourceTurn(s.state.NativeSourceTurn)
	codec, err := copyOwnedStateFields(*s.state)
	if err != nil {
		t.Fatal(err)
	}
	seed := seedPhysicalFork(visionEventWrites, *s.state, codec)
	s.state.NativeSourceTurn = cloneNativeSourceTurn(codec.NativeSourceTurn)
	f := seed.afterWriter(s.state.NativeSourceTurn)
	if f.callbackTrial(s) == nil {
		t.Fatal("ineligible clean receipt")
	}
	return s, f
}

func TestPhysicalVisionLateFailureAndPoll(t *testing.T) {
	for _, tc := range []string{"plan", "execute", "late", "borrowed"} {
		t.Run(tc, func(t *testing.T) {
			s, f := certifiedVisionSession(t)
			if tc == "plan" {
				s.purpose = nativeParticipantReadPlan
			}
			if tc == "borrowed" {
				s.ctx = &nativeCancelAfterChecks{Context: context.Background(), limit: 4}
				if f.callbackTrial(s) != nil {
					t.Fatal("borrowed poll crossed private fork")
				}
			}
			if tc == "late" {
				s.state.NativeSourceTurn.Events.Queue[0].SubjectID = "missing"
			}
			cold := *s
			world := *s.state
			cold.state = &world
			if tc == "borrowed" {
				cold.ctx = &nativeCancelAfterChecks{Context: context.Background(), limit: 4}
			}
			before := *s.state
			gerr := s.runVisionAfterImprovements(&f)
			werr := cold.runUnitVisionEvents()
			if fmt.Sprint(gerr) != fmt.Sprint(werr) || !reflect.DeepEqual(s.state, cold.state) {
				t.Fatal("vision diverged", gerr, werr)
			}
			if tc == "late" || tc == "borrowed" {
				if gerr == nil || s.state.NativeSourceTurn != before.NativeSourceTurn || s.state.Units[0].NativeVision.Radar != 2 {
					t.Fatal("published partial vision", gerr)
				}
			} else if gerr != nil || &s.state.Tiles[0] != &before.Tiles[0] || &cold.state.Tiles[0] == &before.Tiles[0] {
				t.Fatal("expected successful private fork only in hot run", gerr)
			}
		})
	}
}

func TestPhysicalVisionCodecErrorOrder(t *testing.T) {
	// A decoder rejects the unit first in a field copy, but the guarded
	// whole-world marshal encounters the city's encoder failure before decoding.
	for _, tc := range []struct {
		name       string
		unit, city bool
	}{
		{"unit", true, false}, {"city", false, true}, {"both", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var coldErr error
			for _, hot := range []bool{false, true} {
				s, f := certifiedVisionSession(t)
				entered := s.state.NativeSourceTurn
				before, err := copyOwnedStateFields(*s.state)
				if err != nil {
					t.Fatal(err)
				}
				// Compare to the writer representation, not a codec-normalized header.
				before.NativeSourceTurn = cloneNativeSourceTurn(entered)
				dirty := func(w *State) {
					if tc.unit {
						w.Units[0].NativeHealth = &NativeUnitHealth{Version: "invalid"}
					}
					if tc.city {
						w.Cities[0].NativeEconomy = &NativeCityEconomyState{Happiness: math.Inf(1)}
					}
				}
				dirty(&before)
				dirty(s.state)
				if hot {
					err = s.runVisionAfterImprovements(&f)
				} else {
					err = s.runUnitVisionEvents()
					coldErr = err
				}
				if hot && (reflect.TypeOf(err) != reflect.TypeOf(coldErr) || fmt.Sprint(err) != fmt.Sprint(coldErr)) {
					t.Fatalf("hot error %v differs from cold %v", err, coldErr)
				}
				if tc.city {
					var unsupported *json.UnsupportedValueError
					if !errors.As(err, &unsupported) || unsupported.Str != "+Inf" {
						t.Fatalf("hot=%t: expected city marshal error first, got %v", hot, err)
					}
				} else if !errors.Is(err, ErrNativeUnitHealthUnavailable) {
					t.Fatalf("hot=%t: wanted unit decoder error, got %v", hot, err)
				}
				if entered != s.state.NativeSourceTurn || !reflect.DeepEqual(*s.state, before) {
					t.Fatalf("hot=%t: changed committed entry or writable rows", hot)
				}
			}
		})
	}
}

func TestPhysicalImprovementsVisionDispatch(t *testing.T) {
	for _, eligible := range []bool{true, false} {
		t.Run(fmt.Sprintf("eligible=%t", eligible), func(t *testing.T) {
			s := queuedSourceVisionSession(t, func(r *rules.RuntimeRules) { r.NativeTerrainWorkVersion = rules.NativeTerrainWorkVersion })
			p := s.state.NativeSourceTurn.Events
			// Retain one foreign unit and drain to quiescence after its vision event.
			vision := p.Queue[0]
			vision.Serial = 2
			p.Queue = []NativeSourceEvent{{Serial: 1, Turn: 1, PlayerRound: 1, Actor: s.actor, Kind: NativeSourceEventBeginImprovements}, vision}
			p.NextSerial = 3
			var err error
			*s.state, err = copyOwnedStateFields(*s.state)
			if err != nil {
				t.Fatal(err)
			}
			if !eligible {
				s.state.AchievedFeatIDs = []string{} // omitted slice is not a codec fixed point
			}
			// Observe the actual cold producer's storage. Delegate every root to the
			// unmodified copier; do not intercept entry, receipt selection or dispatch.
			original := ownedStateCopier
			var produced *Tile
			ownedStateCopier = jsoncopy.New(nil, func(v reflect.Value) (reflect.Value, bool, error) {
				out, err := original.CopyReflect(v)
				if err == nil && v.Type() == reflect.TypeFor[State]() {
					w := out.Interface().(State)
					if e := w.NativeSourceTurn.Events.Current; e != nil && e.Kind == NativeSourceEventBeginImprovements {
						produced = &w.Tiles[0]
					}
				}
				return out, true, err
			})
			defer func() { ownedStateCopier = original }()
			s.processing = false
			if _, err = s.runInline(); err != nil {
				t.Fatalf("dispatch: %v (frontier %+v)", err, s.state.NativeSourceTurn.Events)
			}
			if produced == nil || (&s.state.Tiles[0] == produced) != eligible || s.state.NativeSourceTurn.Events.Consumed != 2 || s.state.Units[0].NativeVision.Radar != 0 {
				t.Fatalf("producer observed=%t retained=%t consumed=%d radar=%d", produced != nil, &s.state.Tiles[0] == produced, s.state.NativeSourceTurn.Events.Consumed, s.state.Units[0].NativeVision.Radar)
			}
		})
	}
}
