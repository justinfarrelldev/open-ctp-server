package engine

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func phaseTailSession(t *testing.T, configure ...func(*rules.RuntimeRules)) *nativeSourceResolutionSession {
	t.Helper()
	state, r := nativeSourceYearFixture(t, sourceYearWarningScript, configure...)
	h := state.NativeSourceTurn
	h.Stage, h.Generation, h.Actor = NativeSourceStageDispatch, 3, "normal"
	h.Events.SelectedActor = "normal"
	round := int32(1)
	nationForID(&state, "nation-normal").NativeParticipant.SourceRound = &round
	state.Phase.ActivePlayerIndex = 0
	h.Events.Queue = []NativeSourceEvent{{Kind: NativeSourceEventFinishBegin, Actor: "normal", Turn: 1, PlayerRound: 1, Serial: 1}}
	h.Events.NextSerial = 2
	state.AIObservationTrace = &aiObservationTrace{cities: []AICityObservation{{CityID: "city"}}}
	s := &nativeSourceResolutionSession{state: &state, runtime: r, ctx: context.Background(), actor: "normal", processing: true}
	if err := beginNativeSourceEvent(&state, s); err != nil {
		t.Fatal(err)
	}
	return s
}
func TestPrivatePhaseTailConsumptionTransfersScheduler(t *testing.T) {
	trial := phaseTailSession(t, func(r *rules.RuntimeRules) { r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion })
	if err := trial.insert(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventFinishBuildPhase, Actor: trial.actor}); err != nil {
		t.Fatal(err)
	}
	owned := trial.state.NativeSourceTurn
	if err := trial.finishPrivateInsertedEvent(); err != nil {
		t.Fatal(err)
	}
	if owned.Scheduler == nil || owned.Scheduler != trial.state.NativeSourceTurn.Scheduler || owned.Events.Current == nil || trial.state.NativeSourceTurn.Events.Current != nil {
		t.Fatal("private consumption copied scheduler or modified input events")
	}
}
func TestOwnedPhaseTailRunRetainsNormalizedIdleWork(t *testing.T) {
	s := phaseTailSession(t, func(r *rules.RuntimeRules) { r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion })
	trial, err := s.cloneTrial()
	if err != nil {
		t.Fatal(err)
	}
	owned := trial.state.NativeSourceTurn.Scheduler
	if owned == nil || owned == s.state.NativeSourceTurn.Scheduler {
		t.Fatal("fixture did not start with a detached scheduler")
	}
	ref, refErr := trial.enteredPhaseTailReference(callbackNeedsAdmission)
	if err := trial.runPhaseTailsInTrial(ref, refErr, nil); err != nil {
		t.Fatal(err)
	}
	h := trial.state.NativeSourceTurn
	if len(h.Events.Queue) != 1 || h.Events.Queue[0].Kind != NativeSourceEventAIFinishBegin {
		t.Fatal("phase chain did not run")
	}
	if owned.Slots[31].Work == nil || h.Scheduler.Slots[31].Work != owned.Slots[31].Work {
		t.Fatal("renewed untouched slot work between private phase tails")
	}
}

func TestPhaseTailRenewalCapturedHistory(t *testing.T) {
	s := capturedBatchState(t)
	before := s.NativeSourceTurn.Scheduler
	s.NativeSourceTurn = privateEventWriterTurn(s.NativeSourceTurn)
	want, err := copyOwnedSourceTurnFields(s.NativeSourceTurn)
	if err != nil {
		t.Fatal(err)
	}
	trial := nativeSourceResolutionSession{ctx: context.Background(), state: &s}
	if err := trial.renewPhaseTailHeader(before); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(want, s.NativeSourceTurn) {
		t.Fatal("writer/codec representation changed")
	}
	var retained, replaced, archived int
	for i, slot := range before.Slots {
		if slot.Work != nil {
			if s.NativeSourceTurn.Scheduler.Slots[i].Work == slot.Work {
				retained++
				if len(slot.Work.MatchingHistory) > 0 {
					archived++
				}
			} else {
				replaced++
			}
		}
	}
	if s.NativeSourceTurn.Scheduler != before {
		t.Fatal("recopied an equivalent normalized registry")
	}
	if archived == 0 {
		t.Fatal("did not transfer any identical private archive", retained, replaced)
	}
	t.Logf("retained %d, renewed %d", retained, replaced)
}

func TestPhaseTailRenewalUsesFullCodecOnMiss(t *testing.T) {
	for _, mode := range []string{"changed", "borrowed", "invalid"} {
		t.Run(mode, func(t *testing.T) {
			s := phaseTailSession(t, func(r *rules.RuntimeRules) { r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion })
			trial, err := s.cloneTrial()
			if err != nil {
				t.Fatal(err)
			}
			before := trial.state.NativeSourceTurn.Scheduler
			h := privateEventWriterTurn(trial.state.NativeSourceTurn)
			trial.state.NativeSourceTurn = h
			switch mode {
			case "changed":
				h.Scheduler.NextGoalSequence++
			case "borrowed":
				trial.ctx = struct{ context.Context }{context.Background()}
			case "invalid":
				h.Scheduler.Slots[1].Goals = nil
			}
			want, werr := copyOwnedSourceTurnFields(h)
			got := trial.renewPhaseTailHeader(before)
			if mode == "invalid" {
				if werr == nil || got == nil || werr.Error() != got.Error() || h != trial.state.NativeSourceTurn {
					t.Fatal("wrong codec error or partial publication", got, werr)
				}
				return
			}
			if werr != nil || got != nil || !reflect.DeepEqual(want, trial.state.NativeSourceTurn) || trial.state.NativeSourceTurn.Scheduler == before {
				t.Fatal("did not take full renewal", got, werr)
			}
		})
	}
}

func TestPhaseTailRenewalRejectsInvalidHeaderWithEqualScheduler(t *testing.T) {
	s := phaseTailSession(t, func(r *rules.RuntimeRules) { r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion })
	trial, err := s.cloneTrial()
	if err != nil {
		t.Fatal(err)
	}
	before := trial.state.NativeSourceTurn.Scheduler
	old := privateEventWriterTurn(trial.state.NativeSourceTurn)
	writer := old.Scheduler
	if before == nil || writer == before || !samePhysicalValue(reflect.ValueOf(before), reflect.ValueOf(writer)) {
		t.Fatal("expected a distinct but equal writer scheduler")
	}
	old.Events.LegacyTriggerLinkVersion = "unknown"
	trial.state.NativeSourceTurn = old
	_, want := copyOwnedSourceTurnFields(old)
	if want == nil || want.Error() != "unknown native legacy SLIC link" {
		t.Fatalf("expected event link codec error, got %v", want)
	}
	got := trial.renewPhaseTailHeader(before)
	if got == nil || got.Error() != want.Error() {
		t.Fatalf("renewal error = %v; full codec error = %v", got, want)
	}
	if trial.state.NativeSourceTurn != old || old.Scheduler != writer || old.Events.LegacyTriggerLinkVersion != "unknown" {
		t.Fatal("failed header renewal changed the old turn")
	}
}

func BenchmarkPhaseTailRenewal(b *testing.B) {
	s := capturedBatchState(b)
	before := s.NativeSourceTurn.Scheduler
	header := privateEventWriterTurn(s.NativeSourceTurn)
	for _, mode := range []string{"full", "phase"} {
		b.Run(mode, func(b *testing.B) {
			trial := nativeSourceResolutionSession{ctx: context.Background(), state: &s}
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				s.NativeSourceTurn = header
				var err error
				if mode == "full" {
					err = trial.renewOwnedSourceTurn()
				} else {
					err = trial.renewPhaseTailHeader(before)
				}
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestPhaseTailRunMatchesSeparateCallbacks(t *testing.T) {
	s := phaseTailSession(t)
	ref := *s
	state := *s.state
	ref.state = &state
	for i, run := range []func() error{ref.runFinishBeginEvent, ref.runFinishBuildPhaseEvent, ref.runStartMovePhaseEvent} {
		if i > 0 {
			if err := beginNativeSourceEvent(ref.state, &ref); err != nil {
				t.Fatal(err)
			}
		}
		if err := run(); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.runPhaseTailCallbacks(callbackNeedsAdmission); err != nil || !reflect.DeepEqual(state, *s.state) {
		t.Fatal("phase run differs from separate callbacks", err)
	}
}
func TestPhaseTailRunBorrowedMutation(t *testing.T) {
	s := phaseTailSession(t)
	h := s.state.NativeSourceTurn
	s.ctx = &controllerRuleMutationContext{Context: context.Background(), mutate: func() { s.state.AIObservationTrace.cities[0].CityID = "changed" }}
	if err := s.runPhaseTailCallbacks(callbackNeedsAdmission); !errors.Is(err, ErrNativeSourceFrameUnavailable) || s.state.NativeSourceTurn != h {
		t.Fatal("published despite changed trace", err)
	}
}

// Separate full-world callback oracle from before the run optimization.
func (s *nativeSourceResolutionSession) runFinishBeginEvent() error {
	return s.runSourcePhaseTailEvent(NativeSourceCallbackFinishBegin, "FinishBeginTurn", NativeSourceEventFinishBuildPhase)
}

// PlayerEvent.cpp624–644: the server has no active retail network client;
// append StartMovePhase at TAIL, never inline and never via a phase-mode flag.
func (s *nativeSourceResolutionSession) runFinishBuildPhaseEvent() error {
	return s.runSourcePhaseTailEvent(NativeSourceCallbackFinishBuildPhase, "FinishBuildPhase", NativeSourceEventStartMovePhase)
}

// PlayerEvent.cpp646–683: robot-specific block is commented out; the real
// non-client branch appends AIFinishBeginTurn. Governor work is NOT performed
// or claimed here; the next actual callback must execute its source body.
func (s *nativeSourceResolutionSession) runStartMovePhaseEvent() error {
	return s.runSourcePhaseTailEvent(NativeSourceCallbackStartMovePhase, "StartMovePhase", NativeSourceEventAIFinishBegin)
}

func (s *nativeSourceResolutionSession) runSourcePhaseTailEvent(callback NativeSourceCallbackKind, scriptEvent string, next NativeSourceEventKind) error {
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing || (s.state.AIObservationTrace != nil && s.state.AIObservationTrace.nuclearExecution != nil) {
		return ErrNativeSourceFrameUnavailable
	}
	before, err := captureGuardedWorld(*s.state, s.runtime)
	if err != nil {
		return err
	}
	trial, err := s.cloneTrial()
	if err != nil {
		return err
	}
	if !nativeSourcePlayerScriptsExclude(s.runtime, scriptEvent) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	ref, err := CurrentNativeSourceCallbackReference(*trial.state, s.actor, callback)
	if err != nil {
		return err
	}
	if err := ValidateNativeSourceCallbackReference(*s.state, ref, callback, s.actor); err != nil {
		return err
	}
	if err := trial.insert(nativeSourceTail, NativeSourceEvent{Kind: next, Actor: s.actor}); err != nil {
		return err
	}
	if err := trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err := s.check(); err != nil {
		return err
	}
	same, err := before.matches(*s.state, s.runtime)
	if err != nil {
		return err
	}
	if !same {
		return ErrNativeSourceFrameUnavailable
	}
	*s.state = *trial.state
	return nil
}

func TestPhaseTailRunLeavesOlderFIFOHead(t *testing.T) {
	s := phaseTailSession(t)
	p := s.state.NativeSourceTurn.Events
	p.Queue = append(p.Queue, NativeSourceEvent{Serial: p.NextSerial, Kind: NativeSourceEventBeginAgreements, Actor: s.actor, Turn: 1, PlayerRound: 1})
	p.NextSerial++
	if err := s.runPhaseTailCallbacks(callbackNeedsAdmission); err != nil {
		t.Fatal(err)
	}
	p = s.state.NativeSourceTurn.Events
	if p.Current != nil || p.Consumed != 1 || len(p.Queue) != 2 || p.Queue[0].Kind != NativeSourceEventBeginAgreements || p.Queue[1].Kind != NativeSourceEventFinishBuildPhase {
		t.Fatal("older tail skipped", p)
	}
}
func TestPhaseTailRunSecondEntryFailureRollsBack(t *testing.T) {
	s := phaseTailSession(t)
	s.state.NativeSourceTurn.Generation = ^uint64(0) - 1
	s.state.NativeSourceTurn.Events.Current.CallbackFrameGeneration = s.state.NativeSourceTurn.Generation
	ref := *s
	state := *s.state
	ref.state = &state
	if err := ref.runFinishBeginEvent(); err != nil {
		t.Fatal(err)
	}
	want := beginNativeSourceEvent(ref.state, &ref)
	h := s.state.NativeSourceTurn
	if err := s.runPhaseTailCallbacks(callbackNeedsAdmission); want == nil || err == nil || err.Error() != want.Error() || s.state.NativeSourceTurn != h {
		t.Fatal("different entry failure or partial publication", err, want)
	}
}

func TestPhaseTailRunCancellationRollsBack(t *testing.T) {
	s := phaseTailSession(t)
	h := s.state.NativeSourceTurn
	s.ctx = &nativeCancelAfterChecks{Context: context.Background(), limit: 8}
	if err := s.runPhaseTailCallbacks(callbackNeedsAdmission); !errors.Is(err, context.Canceled) || s.state.NativeSourceTurn != h {
		t.Fatal("published cancelled tail", err)
	}
}

// The manual writer and owned codec can produce different Work images. Every
// completion must check new/changed rows, but an already admitted writer can
// be read again across the two phase-only FIFO steps without replaying them.
func TestPhaseTailSchedulerReadUsesAdmittedWriter(t *testing.T) {
	s := phaseTailSession(t, func(r *rules.RuntimeRules) { r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion })
	var read phaseTailSchedulerRead
	first := *s.state
	if err := s.appendPrivateTailAndFinish(NativeSourceEvent{Kind: NativeSourceEventFinishBuildPhase, Actor: s.actor}, nil); err != nil {
		t.Fatal(err)
	}
	writer := cloneNativeSourceTurn(s.state.NativeSourceTurn)
	writer.Scheduler.Slots[31].Work = nil // valid distinct writer image
	check := func(admitted State, h *NativeSourceTurnState, changed uint32) {
		t.Helper()
		got, _, ok := read.workDelta(admitted, h)
		if !ok || got != changed {
			t.Fatalf("work delta = %032b, %v; want %032b", got, ok, changed)
		}
	}
	check(first, writer, 1<<31)
	if err := read.publish(first, s.state, writer, s.runtime); err != nil {
		t.Fatal(err)
	}
	if err := s.beginJustFinishedPrivateEvent(); err != nil {
		t.Fatal(err)
	}
	// Supply the other (also valid) Work image at the next codec boundary.
	s.state.NativeSourceTurn.Scheduler = first.NativeSourceTurn.Scheduler
	second := *s.state
	if err := s.appendPrivateTailAndFinish(NativeSourceEvent{Kind: NativeSourceEventStartMovePhase, Actor: s.actor}, nil); err != nil {
		t.Fatal(err)
	}
	h := cloneNativeSourceTurn(s.state.NativeSourceTurn)
	h.Scheduler.Slots[31].Work = nil
	check(second, h, 0)
	h.Scheduler.Slots[17].Work.PrunedCounts["invalid"] = 7
	check(second, h, 1<<17)
	candidate := second
	candidate.NativeSourceTurn = h
	want := validateNativeSourceTurn(candidate, s.runtime)
	old := s.state.NativeSourceTurn
	if got := read.publish(second, s.state, h, s.runtime); want == nil || got == nil || got.Error() != want.Error() || s.state.NativeSourceTurn != old || read.writer != writer {
		t.Fatalf("failed completion: %v vs %v, published=%v", got, want, s.state.NativeSourceTurn != old)
	}
	// A changed entry serial breaks continuity with the prior writer; compare
	// with the current admitted input instead (the callback itself stays bound).
	second.NativeSourceTurn.Events.Current.Serial++
	check(second, h, 1<<17|1<<31)
}

func TestPhaseTailSchedulerReadComparesArchivedRowsNotProjectionMetadata(t *testing.T) {
	s := phaseTailSession(t, func(r *rules.RuntimeRules) { r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion })
	admitted := *s.state
	if err := s.appendPrivateTailAndFinish(NativeSourceEvent{Kind: NativeSourceEventFinishBuildPhase, Actor: s.actor}, nil); err != nil {
		t.Fatal(err)
	}
	// Delta classification only: the immutable archive's typed row is what
	// validators read. The private writer and codec can attach different
	// cached wire sizes or writer projections to equal rows.
	h := cloneNativeSourceTurn(s.state.NativeSourceTurn)
	row := &NativeSourceMatchingPass{ClearOnly: &NativeSourceMatchedClear{BeforeCheckpoint: make([]byte, 1, 64)}}
	before := matchingHistory{archiveMatchingRaw(row)}
	after := before.cloneWriter()
	if before[0].record == after[0].record {
		t.Fatal("fixture lacks a distinct archive writer projection")
	}
	admitted.NativeSourceTurn.Scheduler.Slots[31].Work.MatchingHistory = before
	h.Scheduler.Slots[31].Work.MatchingHistory = after
	read := phaseTailSchedulerRead{}
	if dirty, _, ok := read.workDelta(admitted, h); !ok || dirty != 0 {
		t.Fatalf("equal validator inputs classified dirty: %032b %v", dirty, ok)
	}
	different := cloneNativeSourceMatchingPass(row)
	different.Digest = "changed"
	after[0] = archiveMatchingRaw(different)
	if dirty, _, ok := read.workDelta(admitted, h); !ok || dirty != 1<<31 {
		t.Fatalf("changed archived row inherited: %032b %v", dirty, ok)
	}
}

func TestPhaseTailSchedulerReadKeepsBirthAndFIFOChecks(t *testing.T) {
	s := phaseTailSession(t, func(r *rules.RuntimeRules) { r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion })
	admitted := *s.state
	if err := s.appendPrivateTailAndFinish(NativeSourceEvent{Kind: NativeSourceEventFinishBuildPhase, Actor: s.actor}, nil); err != nil {
		t.Fatal(err)
	}
	old := s.state.NativeSourceTurn
	for _, tc := range []struct {
		name string
		edit func(*NativeSourceTurnState)
	}{
		{"birth before earlier slot", func(h *NativeSourceTurnState) {
			h.Scheduler.Slots[1].Work.Squads = nil
			h.Scheduler.Slots[31].Work.SquadBirths = []NativeSourceSquadBirth{{ArmyID: "orphan"}}
		}},
		{"invalid goal outside work delta", func(h *NativeSourceTurnState) { h.Scheduler.Slots[31].Goals = nil }},
		{"invalid queue", func(h *NativeSourceTurnState) { h.Events.Queue[0].Serial++ }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := cloneNativeSourceTurn(old)
			tc.edit(h)
			candidate := admitted
			candidate.NativeSourceTurn = h
			read := phaseTailSchedulerRead{}
			world := *s.state
			want, got := validateNativeSourceTurn(candidate, s.runtime), read.publish(admitted, &world, h, s.runtime)
			if want == nil || got == nil || want.Error() != got.Error() || world.NativeSourceTurn != old || read.writer != nil {
				t.Fatalf("cold %v reader %v", want, got)
			}
		})
	}
	// A batch bound to the just-admitted generation is not a monotone
	// historical upper bound. Neither unchanged Work nor metadata equality
	// permits dropping its FIFO recheck when the generation advances.
	w := admitted.NativeSourceTurn.Scheduler.Slots[31].Work
	w.Matching = &NativeSourceMatchingPass{Callback: NativeSourceCallbackReference{FrameGeneration: admitted.NativeSourceTurn.Generation}, Batch: &NativeSourceMoveBatch{WorkBase: &NativeSourceBatchWork{}}}
	h := cloneNativeSourceTurn(old)
	h.Scheduler.Slots[31].Work = w
	read := phaseTailSchedulerRead{}
	if changed, dependent, ok := read.workDelta(admitted, h); !ok || changed != 0 || dependent != 1<<31 {
		t.Fatalf("changed %032b dependent %032b ok %v", changed, dependent, ok)
	}
}
