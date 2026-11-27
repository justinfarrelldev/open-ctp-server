package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type localEventGuardCase struct {
	name string
	run  func(*nativeSourceResolutionSession, callbackInputRead) error
}

var guardedLocalEvents = []localEventGuardCase{
	{"runSupportEvent", (*nativeSourceResolutionSession).runSupportEvent},
	{"runEmptyLegacyAgreementsEvent", (*nativeSourceResolutionSession).runEmptyLegacyAgreementsEvent},
	{"runStrategicSelectionEvent", (*nativeSourceResolutionSession).runStrategicSelectionEvent},
}

func TestLocalEventGuardRouting(t *testing.T) {
	for _, tc := range guardedLocalEvents[:2] {
		t.Run(tc.name, func(t *testing.T) {
			for _, mode := range []string{"owned", "borrowed", "escaped", "runtime before codec", "runtime before denial", "physical denial"} {
				t.Run(mode, func(t *testing.T) {
					s := phaseTailSession(t, func(r *rules.RuntimeRules) { r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion })
					w := new(LockedActorWriter)
					s.sources.actorWriter = w
					denial := errors.New("prior physical denial")
					switch mode {
					case "borrowed":
						s.ctx = struct{ context.Context }{s.ctx}
					case "escaped":
						s.sources.disableTileSharing()
					case "runtime before codec", "runtime before denial":
						s.runtime.NativeEconomy.WorldEcology.Meridians[0] = math.NaN()
						s.state.NativeSourceTurn.Events.Queue = nil
						if mode == "runtime before denial" {
							s.state.NativePhysicalOrderError = denial
						}
					case "physical denial":
						s.state.NativePhysicalOrderError = denial
					}
					before := s.state.NativeSourceTurn
					err := tc.run(s, callbackNeedsAdmission)
					if err == nil || before != s.state.NativeSourceTurn {
						t.Fatalf("wrong event must not publish: %v", err)
					}
					if strings.HasPrefix(mode, "runtime before") && !strings.Contains(err.Error(), "NaN") || mode == "physical denial" && err != denial {
						t.Fatalf("guard/clone error order: %v", err)
					}
					if (w.slotImages[0] != nil) != (mode == "owned") {
						t.Fatalf("%s: wrong savepoint route", mode)
					}
				})
			}
		})
	}
}

type localEventPoll struct {
	context.Context
	calls  int
	onPoll func(int) error
}

func (c *localEventPoll) Err() error { c.calls++; return c.onPoll(c.calls) }

// The first borrowed Err already ran in the preamble. Guard encoding must
// fail before the clone can borrow Err a second time, even with a writer.
func TestLocalEventGuardBeforeClonePoll(t *testing.T) {
	for _, tc := range guardedLocalEvents[:2] {
		t.Run(tc.name, func(t *testing.T) {
			s := phaseTailSession(t)
			s.sources.actorWriter = new(LockedActorWriter)
			s.runtime.NativeEconomy.WorldEcology.Meridians[0] = math.NaN()
			ctx := &localEventPoll{Context: s.ctx, onPoll: func(call int) error {
				if call > 1 {
					return context.Canceled
				}
				return nil
			}}
			s.ctx = ctx
			err := tc.run(s, callbackNeedsAdmission)
			if err == nil || !strings.Contains(err.Error(), "NaN") || ctx.calls != 1 {
				t.Fatalf("err=%v polls=%d", err, ctx.calls)
			}
		})
	}
}

func TestLocalEventSavepointExclusions(t *testing.T) {
	for _, mode := range []string{"closed", "escaped", "rebound context", "changed runtime", "lossy trace", "reply execution"} {
		t.Run(mode, func(t *testing.T) {
			s := phaseTailSession(t)
			s.sources.actorWriter = new(LockedActorWriter)
			switch mode {
			case "escaped":
				s.sources.disableTileSharing()
			case "rebound context":
				s.ctx = struct{ context.Context }{s.ctx}
				s.observeTileReadScope()
				s.ctx = context.Background()
			case "changed runtime":
				s.runtime.PollutionDisabled = !s.runtime.PollutionDisabled
			case "lossy trace":
				s.state.AIObservationTrace.production = []AIProductionObservation{}
			case "reply execution":
				s.state.AIObservationTrace.nativeReplyDate = new(NativeSourceWarDate)
			}
			trial := s.tryLocalEventSavepoint(0)
			if (trial != nil) != (mode == "closed") {
				t.Fatal("unexpected private trial")
			}
			if trial != nil && (!reflect.DeepEqual(trial.sources, Sources{}) || trial.command != nil) {
				t.Fatal("lent caller source or command")
			}
		})
	}
}

// Independently decoded roots catch writes through a shallow copy even when
// both the ordinary and private handler would otherwise return the same state.
func TestCapturedLocalEventGuard(t *testing.T) {
	dir := os.Getenv("CTP_LOCAL_EVENT_CAPTURES")
	if dir == "" {
		t.Skip("requires captured local event inputs")
	}
	for _, tc := range guardedLocalEvents {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(dir, tc.name+".json"))
			if err != nil {
				t.Fatal(err)
			}
			modes := []string{"accepted", "exhausted", "borrowed mutation"}
			if tc.name == "runSupportEvent" {
				modes = append(modes, "queued grant")
			}
			for _, mode := range modes {
				t.Run(mode, func(t *testing.T) {
					want, e1 := tc.runCapture(t, raw, mode, false)
					got, e2 := tc.runCapture(t, raw, mode, true)
					if e1 != nil && e1.Error() != e2.Error() || !reflect.DeepEqual(want, got) {
						t.Fatalf("guarded and locked outcomes differ (%v, %v)", e1, e2)
					}
					// Equality alone misses decoder/writer capacity and spare elements.
					x, y := reflect.ValueOf(want), reflect.ValueOf(got)
					for i := range x.NumField() {
						f := x.Type().Field(i)
						if f.Tag.Get("json") != "-" && !sameActorStorage(x.Field(i), y.Field(i)) {
							t.Fatalf("published storage differs for %s", f.Name)
						}
					}

				})
			}
		})
	}
}

func (tc localEventGuardCase) runCapture(t *testing.T, raw []byte, mode string, locked bool) (State, error) {
	t.Helper()
	var st State
	if err := json.Unmarshal(raw, &st); err != nil {
		t.Fatal(err)
	}
	r, err := runtimeRulesForState(st)
	if err != nil {
		t.Fatal(err)
	}
	s := nativeSourceResolutionSession{state: &st, runtime: r, actor: st.NativeSourceTurn.Events.SelectedActor, ctx: context.Background(), processing: true, purpose: nativeParticipantExecute}
	w := new(LockedActorWriter)
	if locked {
		s.sources.actorWriter = w
	}
	st.AIObservationTrace = &aiObservationTrace{cities: []AICityObservation{{CityID: "retained"}}}
	st.Generation = &GenerationMetadata{GeneratorVersion: "\xff"}
	switch mode {
	case "exhausted":
		h := st.NativeSourceTurn
		h.Generation = math.MaxUint64
		if tc.name == "runStrategicSelectionEvent" {
			h.Generation -= 11
		}
		h.Events.Current.CallbackFrameGeneration = h.Generation
	case "queued grant":
		price, err := nativeSourceSupportPrice(st, s.actor, r)
		if err != nil || price < 1 {
			t.Fatal(price, err)
		}
		nationForID(&st, nationForPlayer(st, s.actor)).ResearchProgress = int(price)
	case "borrowed mutation":
		s.ctx = &localEventPoll{Context: s.ctx, onPoll: func(call int) error {
			if call == 2 {
				st.Generation = &GenerationMetadata{GeneratorVersion: "lent"}
			}
			return nil
		}}
	}
	prior := st
	b, err := json.Marshal(prior)
	if err != nil {
		t.Fatal(err)
	}
	err = tc.run(&s, callbackNeedsAdmission)
	failure := mode == "exhausted" || mode == "borrowed mutation"
	if (err != nil) != failure {
		t.Fatalf("locked=%v: %v", locked, err)
	}
	if mode == "borrowed mutation" && (err != ErrNativeSourceFrameUnavailable || st.Generation.GeneratorVersion != "lent" || st.NativeSourceTurn != prior.NativeSourceTurn) {
		t.Fatalf("lost mutation or published rejected trial: %v", err)
	}
	// The codec may populate a slot even when a later check declines the
	// savepoint. The standalone selector's guard count is tested by overlay.
	if (w.slotImages[0] != nil) != (locked && mode != "borrowed mutation") {
		t.Fatalf("locked=%v: unexpected scheduler image population (%v)", locked, err)
	}
	if err == nil {
		if st.Generation.GeneratorVersion != "�" {
			t.Fatal("missing codec normalization")
		}
		st.AIObservationTrace.cities[0].CityID = "published"
		// A codec-fixed read slot can belong to the predecessor.
		// It must not become a writable alias through the finishing writer.
		st.NativeSourceTurn.Scheduler.Slots[0].Work.ExecCounts["test-after-publication"] = 1
		if mode == "queued grant" {
			q := st.NativeSourceTurn.Events.Queue
			if q[len(q)-1].Kind != NativeSourceEventGrantAdvance {
				t.Fatal("missing deferred grant")
			}
		}
	}
	if prior.AIObservationTrace.cities[0].CityID != "retained" {
		t.Fatal("mutated original trace")
	}
	after, e := json.Marshal(prior)
	if e != nil || !bytes.Equal(after, b) {
		t.Fatal("mutated predecessor world", e)
	}
	return st, err
}
