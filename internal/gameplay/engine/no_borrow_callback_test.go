package engine

import (
	"context"
	"encoding"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNoBorrowVisionAvoidsWorldGuard(t *testing.T) {
	s := nativeSourceVisionQueue(t)
	// Amplify the guard allocation, independently of FIFO validation work.
	s.state.Tiles = append(s.state.Tiles, make([]Tile, 2048)...)
	original := *s.state
	measure := func(run func() error) (int64, State) {
		var runErr error
		b := testing.Benchmark(func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				*s.state = original
				if err := run(); err != nil {
					runErr = err
					return
				}
			}
		})
		if runErr != nil {
			t.Fatal(runErr)
		}
		return b.AllocedBytesPerOp(), *s.state
	}
	old, want := measure(func() error {
		trial, check, err := s.ownedCallbackTrial()
		if err != nil {
			return err
		}
		if err := trial.runVisionInTrial(); err != nil {
			return err
		}
		if err := check(); err != nil {
			return err
		}
		*s.state = *trial.state
		return nil
	})
	got, world := measure(s.runUnitVisionEvents)
	t.Logf("vision bytes/run: guarded %d, private %d", old, got)
	if !reflect.DeepEqual(world, want) || got >= old*9/10 {
		t.Fatalf("guarded %d vs private %d bytes per run", old, got)
	}
}

// These are actual callback inputs saved at ingress during the PG16 rev97->101
// drive, not states constructed by pruning or replacing the event queue.
func TestCapturedPrivateFIFOCallbackParity(t *testing.T) {
	dir := os.Getenv("CTP_PRIVATE_FIFO_CAPTURES")
	if dir == "" {
		t.Skip("requires captured Huge callback inputs")
	}
	for _, tc := range []struct {
		name string
		run  func(*nativeSourceResolutionSession) error
	}{
		{"vision", (*nativeSourceResolutionSession).runUnitVisionEvents},
		{"phase-tail", func(s *nativeSourceResolutionSession) error { return s.runPhaseTailCallbacks(callbackNeedsAdmission) }},
		{"city-begin", func(s *nativeSourceResolutionSession) error { return s.runCityBeginEvent(callbackNeedsAdmission) }},
		{"build-front", func(s *nativeSourceResolutionSession) error {
			return s.runUnfundedOrEmptyBuildFrontEvent(callbackNeedsAdmission)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(dir, tc.name+".json"))
			if err != nil {
				t.Fatal(err)
			}
			decodeInput := func() (State, *rules.RuntimeRules) {
				var world State
				if err := json.Unmarshal(raw, &world); err != nil {
					t.Fatal(err)
				}
				r, err := runtimeRulesForState(world)
				if err != nil {
					t.Fatal(err)
				}
				return world, r
			}
			run := func(ctx context.Context) State {
				world, r := decodeInput()
				beforeWorld, beforeRuntime := decodeInput()
				state := world
				s := nativeSourceResolutionSession{ctx: ctx, runtime: r, actor: world.NativeSourceTurn.Events.SelectedActor, state: &state, processing: true}
				if err := tc.run(&s); err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(world, beforeWorld) {
					t.Fatal("mutated caller world")
				}
				if !rules.EqualRuntimeRules(r, beforeRuntime) {
					t.Fatal("mutated caller runtime")
				}
				return state
			}
			want := run(struct{ context.Context }{context.Background()})
			got := run(context.Background())
			if !reflect.DeepEqual(got, want) {
				t.Fatal("result differs from guarded callback")
			}
		})
	}
}

func TestPrivateFIFOInputFidelity(t *testing.T) {
	t.Run("normalize unrelated wire fields", func(t *testing.T) {
		s := nativeSourceVisionQueue(t)
		s.state.Generation = &GenerationMetadata{GeneratorVersion: "\xff"}
		before := s.state.Generation
		if err := s.runUnitVisionEvents(); err != nil || s.state.Generation.GeneratorVersion != "�" || before.GeneratorVersion != "\xff" {
			t.Fatal("missing independent input normalization", err)
		}
	})
	t.Run("runtime marshal error before decoder error", func(t *testing.T) {
		s := nativeSourceVisionQueue(t)
		s.runtime.NativeEconomy.WorldEcology.Meridians[0] = math.NaN()
		s.state.NativeSourceTurn.Events.Queue = nil
		before := s.state.NativeSourceTurn
		_, _, want := s.ownedCallbackTrial()
		got := s.runUnitVisionEvents()
		if want == nil || got == nil || !strings.Contains(want.Error(), "NaN") || got.Error() != want.Error() || before != s.state.NativeSourceTurn {
			t.Fatal(got, want)
		}
	})
	t.Run("trace clone not equal to original", func(t *testing.T) {
		s := nativeSourceVisionQueue(t)
		s.state.AIObservationTrace = &aiObservationTrace{production: []AIProductionObservation{}}
		before := s.state.NativeSourceTurn
		if err := s.runUnitVisionEvents(); err != ErrNativeSourceFrameUnavailable || before != s.state.NativeSourceTurn {
			t.Fatal("normalized trace lost the original publication guard", err)
		}
	})
}

// A dynamic JSON field could invoke a caller's MarshalJSON before or after
// ownership. These trials rely on both wire graphs being closed. A new encoder
// needs review even if the field's declared type is concrete.
func TestPrivateFIFOWireRootsHaveNoBorrowedEncoders(t *testing.T) {
	seen := map[reflect.Type]bool{}
	var visit func(reflect.Type)
	visit = func(typ reflect.Type) {
		if seen[typ] {
			return
		}
		seen[typ] = true
		for _, encoder := range []reflect.Type{reflect.TypeFor[json.Marshaler](), reflect.TypeFor[encoding.TextMarshaler]()} {
			if typ.Implements(encoder) || reflect.PointerTo(typ).Implements(encoder) {
				switch typ {
				case reflect.TypeFor[*ArchivedMatchingPass]():
					// Malformed images fall back to encoding the typed receipt.
					visit(reflect.TypeFor[NativeSourceMatchingPass]())
				case reflect.TypeFor[*ArchivedHumanSort](): // Copies only sealed JSON bytes, without calling a borrowed encoder.
				case reflect.TypeFor[time.Time](), reflect.TypeFor[json.RawMessage](), reflect.TypeFor[frozenSortGeometry](), reflect.TypeFor[passCheckpoint](), reflect.TypeFor[sortCheckpoint](): // Sort delegates to the same sealed base64 encoder.
				default:
					t.Errorf("audit encoder %s", typ)
				}
				return
			}
		}
		switch typ.Kind() {
		case reflect.Interface, reflect.Func:
			t.Errorf("open wire type %v", typ)
		case reflect.Array, reflect.Slice, reflect.Pointer:
			visit(typ.Elem())
		case reflect.Map:
			visit(typ.Key())
			visit(typ.Elem())
		case reflect.Struct:
			for i := 0; i < typ.NumField(); i++ {
				f := typ.Field(i)
				if f.IsExported() && f.Tag.Get("json") != "-" {
					visit(f.Type)
				}
			}
		}
	}
	visit(reflect.TypeFor[State]())
	visit(reflect.TypeFor[rules.RuntimeRules]())
}
