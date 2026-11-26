package engine

import (
	"context"
	"os"
	"reflect"
	"testing"
)

func beginSchedulerCapture(t testing.TB) *nativeSourceResolutionSession {
	t.Helper()
	path := os.Getenv("CTP_NATIVE_GOODY_HUT_STATE")
	if path == "" {
		t.Skip("requires BeginScheduler checkpoint")
	}
	raw, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	state, e := DecodeCanonicalStateJSON(raw)
	if e != nil {
		t.Fatal(e)
	}
	r, e := runtimeRulesForState(state)
	if e != nil {
		t.Fatal(e)
	}
	return &nativeSourceResolutionSession{state: &state, runtime: r, ctx: context.Background(), actor: "account-8", processing: true, purpose: nativeParticipantReadPlan}
}
func TestBeginSchedulerRunCancelsBeforeBindingInvalidPre(t *testing.T) {
	s := beginSchedulerCapture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s.ctx = ctx
	s.state.NativeSourceTurn.Events.Current.Callback = NativeSourceCallbackConsiderNuclearWar
	s.state.NativeSourceTurn.Director = nil
	if e := s.runBeginSchedulerCallbacks(callbackNeedsAdmission); e != context.Canceled {
		t.Fatal("admitted malformed PRE before observing cancellation", e)
	}
}

func TestBeginSchedulerRunMatchesSeparateTrials(t *testing.T) {
	for _, pre := range []bool{false, true} {
		s := beginSchedulerCapture(t)
		if pre {
			// Resume the same captured event one callback earlier. PRE overwrites the
			// AI's nuclear target/reference; preserve its genuine scheduler producer.
			h := s.state.NativeSourceTurn
			h.Generation--
			cur := h.Events.Current
			cur.CallbackFrameGeneration--
			cur.CallbackOrdinal--
			cur.Callback = NativeSourceCallbackConsiderNuclearWar
		}
		s.state.AIObservationTrace = &aiObservationTrace{cities: []AICityObservation{{CityID: "private"}}}
		ref := *s
		state := *s.state
		ref.state = &state
		if pre {
			cur := ref.state.NativeSourceTurn.Events.Current
			if err := nativeSourceBeginSchedulerEntry(*ref.state, *cur, ref.runtime); err != nil {
				t.Fatal(err)
			}
			preRef, err := CurrentNativeSourceCallbackReference(*ref.state, ref.actor, cur.Callback)
			if err != nil {
				t.Fatal(err)
			}
			tr, err := ref.cloneTrial()
			if err != nil {
				t.Fatal(err)
			}
			if err := tr.considerNuclearInTrial(preRef); err != nil {
				t.Fatal(err)
			}
			state = *tr.state
		}
		if err := ref.runUnrankedSchedulerPrimary(); err != nil {
			t.Fatal(err)
		}
		if err := ref.releaseDirectorSchedulerPost(); err != nil {
			t.Fatal(err)
		}
		if err := s.runBeginSchedulerCallbacks(callbackNeedsAdmission); err != nil || !reflect.DeepEqual(*s.state, state) {
			t.Fatal("scheduler run differs", pre, err)
		}
	}
}

// Separate publication boundaries used by the differential and FIFO tests.
func (s *nativeSourceResolutionSession) runUnrankedSchedulerPrimary() error {
	trial, unchanged, err := s.ownedCallbackTrial()
	if err != nil {
		return err
	}
	before, err := captureGuardedWorld(*trial.state, trial.runtime)
	if err != nil {
		return err
	}
	inner, err := trial.cloneTrial()
	if err != nil {
		return err
	}
	if err = inner.runUnrankedSchedulerPrimaryInTrial(); err != nil {
		return err
	}
	same, err := before.matches(*trial.state, trial.runtime)
	if err != nil {
		return err
	}
	if !same {
		return ErrNativeSourceFrameUnavailable
	}
	*trial.state = *inner.state
	if err = unchanged(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}

func (s *nativeSourceResolutionSession) releaseDirectorSchedulerPost() error {
	ref, err := s.directorReleaseReference()
	if err != nil {
		return err
	}
	trial, err := s.cloneTrial()
	if err != nil {
		return err
	}
	if err := trial.releaseDirectorInTrial(ref); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}

func BenchmarkBeginSchedulerCallbackTrials(b *testing.B) {
	session := beginSchedulerCapture(b)
	base := *session.state
	for _, name := range []string{"separate", "run"} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				state := base
				s := *session
				s.state = &state
				var err error
				if name == "separate" {
					err = s.runUnrankedSchedulerPrimary()
					if err == nil {
						err = s.releaseDirectorSchedulerPost()
					}
				} else {
					err = s.runBeginSchedulerCallbacks(callbackNeedsAdmission)
				}
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// The publication comparison alone cannot catch a transient mutation that is
// restored before it runs. Poison the original callback across the PRIMARY's
// reference/squad reads, then restore it well before POST.
type transientSchedulerSerial struct {
	context.Context
	event  *NativeSourceEvent
	checks int
}

func (c *transientSchedulerSerial) Err() error {
	c.checks++
	switch c.checks {
	case 2:
		c.event.Serial++
	case 12:
		c.event.Serial--
	}
	return c.Context.Err()
}
func TestBeginSchedulerRunIgnoresTransientBorrowedSerial(t *testing.T) {
	s := beginSchedulerCapture(t)
	reference := *s
	state := *s.state
	reference.state = &state
	if err := reference.runUnrankedSchedulerPrimary(); err != nil {
		t.Fatal(err)
	}
	if err := reference.releaseDirectorSchedulerPost(); err != nil {
		t.Fatal(err)
	}
	c := &transientSchedulerSerial{Context: context.Background(), event: s.state.NativeSourceTurn.Events.Current}
	s.ctx = c
	if err := s.runBeginSchedulerCallbacks(callbackNeedsAdmission); err != nil || c.checks <= 12 || !reflect.DeepEqual(state, *s.state) {
		t.Fatal("transient serial influenced trial", err, c.checks)
	}
}

func (s *nativeSourceResolutionSession) runBeginSchedulerCallbacks(read callbackInputRead) error {
	ref, err := s.beginSchedulerReference(read)
	if err != nil {
		return err
	}
	return s.runOwnedCallbacks(runtimeRulesForState, func(trial *nativeSourceResolutionSession) error { return trial.runBeginSchedulerInTrial(ref) })
}
