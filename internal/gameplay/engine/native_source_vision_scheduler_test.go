package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"testing"
)

// Exact-current proofs restrict individual slots, not the entire writer.
func TestVisionSchedulerHistoryEligibility(t *testing.T) {
	s := nativeSourceVisionQueue(t)
	h := s.state.NativeSourceTurn
	h.Scheduler = newNativeSourceScheduler()
	w := h.Scheduler.Slots[1].Work
	if !visionSchedulerWriterEligible(*s.state) {
		t.Fatal("ordinary private vision frontier not eligible")
	}
	for _, p := range []*NativeSourceMatchingPass{{Batch: &NativeSourceMoveBatch{}}, {Paired: &NativeSourcePairedMatch{}}, {RuinFollowup: &NativeSourceRuinFollowup{}}} {
		w.Matching = p
		if !visionSchedulerWriterEligible(*s.state) {
			t.Fatal("one slot forced a full sweep")
		}
	}
	w.Matching = nil
	s.state.Proposals = []DiplomaticProposal{{}}
	if visionSchedulerWriterEligible(*s.state) {
		t.Fatal("proposal state reused")
	}
}

// Compare both the decision and the complete transactional result with the
// old full path. Vary callback count, observable and inert vision writes,
// negative historical inputs, event arguments and late generation overflow.
func FuzzVisionSchedulerDispatch(f *testing.F) {
	for i := uint8(0); i < 10; i++ {
		f.Add(i, i+1, uint32(0x12345678))
	}
	f.Fuzz(func(t *testing.T, kind, n uint8, mask uint32) {
		s := nativeSourceVisionQueue(t)
		h := s.state.NativeSourceTurn
		if !visionSchedulerWriterEligible(*s.state) {
			t.Fatal("differential did not exercise scheduler")
		}
		p := h.Events
		e := p.Queue[0]
		p.Queue = nil
		for i := 0; i < int(n%17)+1; i++ {
			e.Serial = uint64(2 + i)
			p.Queue = append(p.Queue, e)
		}
		p.NextSerial = uint64(len(p.Queue)) + 2
		v := s.state.Units[0].NativeVision
		v.Direct, v.Temporary, v.Radar = mask>>1, mask, mask
		switch kind % 10 {
		case 3:
			h.Scheduler.NextGoalSequence = 0
		case 4:
			h.Scheduler.Slots[0].Work.PrunedCounts["corrupt"] = 1
		case 5:
			p.Queue[len(p.Queue)-1].SubjectID = "missing"
		case 6:
			h.Generation = ^uint64(0) - 2
			p.Current.CallbackFrameGeneration = h.Generation
		case 7:
			p.Queue[len(p.Queue)-1].CitySizeDelta = 1
		case 8:
			h.Scheduler.Slots[0].Goals = []NativeSourceGoal{{Sequence: 1}}
		case 9:
			v.Duration[0] = mask
		}
		before := *s.state
		ref := *s
		refState := before
		ref.state = &refState
		want := fullVisionBatch(&ref)
		got := s.runUnitVisionEvents()
		positive := kind%10 < 3 || kind%10 == 9
		if (want == nil) != positive {
			t.Fatalf("oracle returned unexpected result kind=%d: %v", kind, want)
		}
		if (want == nil) != (got == nil) || (want != nil && got.Error() != want.Error()) || !reflect.DeepEqual(*ref.state, *s.state) {
			t.Fatalf("kind=%d want %v got %v; unequal decision or result", kind, want, got)
		}
		if got != nil && s.state.NativeSourceTurn != before.NativeSourceTurn {
			t.Fatal("rejected run published header")
		}
	})
}

func TestVisionHeaderAdvanceClosedWriteSet(t *testing.T) {
	s := nativeSourceVisionQueue(t)
	h := s.state.NativeSourceTurn
	q := clonePrivateEventFrontier(h)
	q.Generation++
	q.Stage = NativeSourceStageDispatch
	q.Actor = q.Events.SelectedActor
	q.EnteredRevision = s.state.Revision
	q.EnteredSequence = s.state.EventSequence
	q.Events.Current = nil
	q.Events.Consumed++
	check := func(h2 *NativeSourceTurnState) bool {
		return visionHeaderAdvance(h, h2, s.state.Revision, s.state.EventSequence)
	}
	if !check(q) {
		t.Fatal("exact vision consumption rejected")
	}
	for _, mutate := range []func(*NativeSourceTurnState){
		func(n *NativeSourceTurnState) { n.Generation++ },
		func(n *NativeSourceTurnState) { n.EnteredRevision++ },
		func(n *NativeSourceTurnState) { n.Events.NextSerial++ },
		func(n *NativeSourceTurnState) { n.Events.Consumed-- },
		func(n *NativeSourceTurnState) { n.Events.Queue[0].Actor = "other" },
		func(n *NativeSourceTurnState) { n.Events.Queue = n.Events.Queue[1:] },
		func(n *NativeSourceTurnState) { n.Scheduler = cloneNativeSourceScheduler(h.Scheduler) },
		func(n *NativeSourceTurnState) { n.Events.Pause = "other" },
		func(n *NativeSourceTurnState) { n.Stage = NativeSourceStageCallback },
	} {
		candidate := clonePrivateEventFrontier(q)
		mutate(candidate)
		if check(candidate) {
			t.Fatal("non-vision delta inherited history")
		}
	}
}

func TestCapturedVisionSchedulerDispatchMatchesFullValidation(t *testing.T) {
	state, r := nativeSchedulerWorkCapture(t)
	h := state.NativeSourceTurn
	p := h.Events
	// Isolate the captured actor's actual contiguous foreign vision subjects
	// without rewriting any scheduler slot, participant, body or vision record.
	for len(p.Queue) > 0 && !isVisionEvent(p.Queue[0].Kind) {
		p.Queue = p.Queue[1:]
		p.Consumed++
	}
	if len(p.Queue) < 2 || !isVisionEvent(p.Queue[1].Kind) {
		t.Fatal("capture lacks contiguous source vision subjects")
	}
	s := nativeSourceResolutionSession{ctx: context.Background(), processing: true, state: &state, runtime: r, actor: h.Actor}
	if err := beginNativeSourceEvent(&state, &s); err != nil {
		t.Fatal(err)
	}
	if !visionSchedulerWriterEligible(state) {
		t.Fatal("expected eligible populated scheduler")
	}
	inputScheduler := state.NativeSourceTurn.Scheduler
	before := state
	ref := s
	ref.state = &before
	if err := fullVisionBatch(&ref); err != nil {
		t.Fatal(err)
	}
	if err := s.runUnitVisionEvents(); err != nil {
		t.Fatal(err)
	}
	// A full header write clones each matching row; the vision-only writer
	// retains the typed Work image. These routes had different spare capacity
	// even before sealing. Compare each with its own plain-row reference.
	for i, slot := range inputScheduler.Slots {
		if slot.Work == nil || len(slot.Work.MatchingHistory) == 0 {
			continue
		}
		owned, err := ownedSchedulerWorkCopier.CopyReflect(reflect.ValueOf(slot.Work.MatchingHistory.rows()))
		if err != nil {
			t.Fatal(err)
		}
		rows := owned.Interface().([]*NativeSourceMatchingPass)
		fast := state.NativeSourceTurn.Scheduler.Slots[i].Work.MatchingHistory
		full := before.NativeSourceTurn.Scheduler.Slots[i].Work.MatchingHistory
		if len(fast) != len(rows) || len(full) != len(rows) || cap(fast) != cap(rows) || cap(full) != len(rows) {
			t.Fatalf("slot %d history length or capacity changed", i)
		}
		for j, row := range rows {
			if !sameActorStorage(reflect.ValueOf(fast[j].borrow()), reflect.ValueOf(row)) || !sameActorStorage(reflect.ValueOf(full[j].borrow()), reflect.ValueOf(cloneNativeSourceMatchingPass(row))) {
				t.Fatalf("slot %d history row %d differs from pre-archive writer storage", i, j)
			}
		}
	}
	// The whole-world comparison inspects typed archive rows instead of the
	// private projections they cache. Check their serialized form as well.
	if !samePhysicalValue(reflect.ValueOf(state), reflect.ValueOf(before)) {
		t.Fatal("capture diverged from full validation")
	}
	got, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	want, err := json.Marshal(before)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("capture wire diverged from full validation")
	}
}

func TestCapturedVisionSchedulerHistoryWork(t *testing.T) {
	state, r := nativeSchedulerWorkCapture(t)
	h := state.NativeSourceTurn
	p := h.Events
	var subjects []NativeSourceEvent
	for _, e := range p.Queue {
		if isVisionEvent(e.Kind) {
			subjects = append(subjects, e)
		}
	}
	if len(subjects) < 2 {
		t.Fatal("capture lacks repeated actual vision subjects")
	}
	p.Consumed = p.NextSerial - 1
	p.Queue = nil
	for i := 0; i < 14; i++ {
		e := subjects[i%len(subjects)]
		e.Serial = p.NextSerial
		p.NextSerial++
		p.Queue = append(p.Queue, e)
	}
	s := nativeSourceResolutionSession{ctx: context.Background(), processing: true, state: &state, runtime: r, actor: h.Actor}
	if err := beginNativeSourceEvent(&state, &s); err != nil {
		t.Fatal(err)
	}
	measure := func(fast bool) float64 {
		// AllocsPerRun(1) drains one warmup and one measured trial. Prepare
		// both before measuring: guard capture, clone and shared ingress are
		// not callback history work and must not dilute its ratio.
		var trials [2]*nativeSourceResolutionSession
		for i := range trials {
			trial, _, err := s.ownedCallbackTrial()
			if err != nil {
				t.Fatal(err)
			}
			if err := validateNativeSourceTurn(*trial.state, trial.runtime); err != nil {
				t.Fatal(err)
			}
			trials[i] = trial
		}
		i := 0
		return testing.AllocsPerRun(1, func() {
			trial := trials[i]
			i++
			var history *visionSchedulerFrontier
			if fast {
				if !visionSchedulerWriterEligible(*trial.state) {
					t.Fatal("capture not eligible")
				}
				history = &visionSchedulerFrontier{world: trial.state, runtime: trial.runtime, admitted: trial.state.NativeSourceTurn}
			}
			if err := trial.drainValidatedVisionRun(history); err != nil {
				t.Fatal(err)
			}
		})
	}
	full, fast := measure(false), measure(true)
	t.Logf("14 callbacks after common owned ingress: full %.0f inherited %.0f allocations", full, fast)
	if fast >= full*.5 {
		t.Fatal("repeated scheduler history replay in private vision run")
	}
}

func TestVisionFrontierDoesNotValidateDifferentWorldOrScheduler(t *testing.T) {
	s := nativeSourceVisionQueue(t)
	trial, _, err := s.ownedCallbackTrial()
	if err != nil {
		t.Fatal(err)
	}
	if err := validateNativeSourceTurn(*trial.state, trial.runtime); err != nil {
		t.Fatal(err)
	}
	h := trial.state.NativeSourceTurn
	receipt := visionSchedulerFrontier{world: trial.state, admitted: h, runtime: trial.runtime}
	// A shallow state with exactly the same generation, revision and pointers is
	// not the closed trial. No transition may publish through that alias.
	alias := *trial.state
	if err := receipt.publishAdvance(&alias, h, trial.runtime); err == nil {
		t.Fatal("borrowed alias inherited scheduler")
	}
	// This is otherwise the exact completion, but a replaced scheduler has an
	// invalid lifetime. Full validation must reject before publishing anything.
	next := clonePrivateEventFrontier(h)
	next.Stage = NativeSourceStageDispatch
	next.Actor = next.Events.SelectedActor
	next.Generation++
	next.Events.Current = nil
	next.Events.Consumed++
	next.EnteredRevision = trial.state.Revision
	next.EnteredSequence = trial.state.EventSequence
	next.Scheduler = cloneNativeSourceScheduler(h.Scheduler)
	next.Scheduler.NextGoalSequence = 0
	if err := receipt.publishAdvance(trial.state, next, trial.runtime); err == nil || trial.state.NativeSourceTurn != h || !receipt.disabled {
		t.Fatal("malformed scheduler proposal inherited or published", err)
	}
}

func TestVisionSchedulerWriterUsesEffectiveViewerBits(t *testing.T) {
	header := new(NativeSourceTurnState)
	writer := visionSchedulerFrontier{admitted: header}
	old := NativeUnitVision{Direct: 1 << 3, Temporary: 1 << 7, Version: nativeUnitVisionVersion}
	next := old
	next.Temporary = 1<<3 | 1<<31
	next.Radar = 1 << 2
	writer.observeVision(old, next)
	if writer.admitted != header || writer.changedViewers != 1<<7|1<<31 {
		t.Fatalf("wrong vision invalidation %032b", writer.changedViewers)
	}
	old = next
	next.Version = "unexpected"
	writer.observeVision(old, next)
	if writer.admitted != nil {
		t.Fatal("unclassified sight mutation inherited admission")
	}
}
