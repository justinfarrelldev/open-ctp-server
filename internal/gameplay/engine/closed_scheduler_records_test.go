package engine

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"reflect"
	"testing"
)

func TestClosedSchedulerRecords(t *testing.T) {
	h := nativeSourceCallbackCopyFixture().NativeSourceTurn
	seed := h.Scheduler.Slots[0]
	h.Scheduler.Slots = make([]NativeSourceSchedulerSlot, 32)
	for i := range h.Scheduler.Slots {
		h.Scheduler.Slots[i] = cloneNativeSourceSchedulerSlot(seed)
	}
	h.Scheduler.Slots[0], h.Scheduler.Slots[1] = seed, seed // the writable candidate still detaches
	w := new(LockedActorWriter)
	for range 2 {
		next, ok := w.closedSchedulerTurn(h, 1)
		if !ok {
			t.Fatal("no closed turn")
		}
		cold, err := copyOwnedSourceTurnFields(h)
		if err != nil || !sameActorStorage(reflect.ValueOf(next), reflect.ValueOf(cold)) {
			t.Fatal("wrong codec image", err)
		}
		idle, selected := next.Scheduler.Slots[0].Work, next.Scheduler.Slots[1].Work
		if idle != seed.Work || selected == idle || next.Scheduler == h.Scheduler || &next.Scheduler.Slots[0] == &h.Scheduler.Slots[0] {
			t.Fatal("wrong slot ownership")
		}
		selected.ExecCounts["late refusal"] = 1
		if seed.Work.ExecCounts["late refusal"] != 0 {
			t.Fatal("write escaped rejected trial")
		}
	}
	// Replacing reachable storage on the very same live pointer must not change the witness.
	seed.Work.ExecCounts["mutated in place"] = 2
	if w.slotImages[0].Work.ExecCounts["mutated in place"] != 0 {
		t.Fatal("journal held a mutable Work")
	}
	seed.Goals = make([]NativeSourceGoal, 1, 3)
	h.Scheduler.Slots[0] = seed
	next, ok := w.closedSchedulerTurn(h, 1)
	if !ok || cap(next.Scheduler.Slots[0].Goals) != 1 || &next.Scheduler.Slots[0].Goals[0] == &seed.Goals[0] {
		t.Fatal("loaned nonfixed storage")
	}
	h.Scheduler.Slots[0].Work.MatchingHistory = matchingHistory{new(ArchivedMatchingPass)}
	if _, ok = w.closedSchedulerTurn(h, 1); ok {
		t.Fatal("admitted broken archive")
	}
}

func BenchmarkCapturedClosedSchedulerRecords(b *testing.B) {
	h := capturedBatchState(b).NativeSourceTurn
	for _, mode := range []string{"cold", "closed"} {
		b.Run(mode, func(b *testing.B) {
			var writer LockedActorWriter
			writer.closedSchedulerTurn(h, 1)
			hits := 0
			for _, w := range writer.slotImages {
				if w != nil && w.Work != nil {
					hits++
				}
			}
			b.ResetTimer()
			b.ReportAllocs()
			for range b.N {
				if mode == "cold" {
					if _, err := copyOwnedSourceTurnFields(h); err != nil {
						b.Fatal(err)
					}
				} else if _, ok := writer.closedSchedulerTurn(h, 1); !ok {
					b.Fatal("no turn")
				}
			}
			if mode == "closed" {
				b.ReportMetric(float64(hits), "fixedWork/op")
			}
		})
	}
}

func TestClosedSchedulerSavepointAfterFactoryEscape(t *testing.T) {
	s := unrankedMatchingFixture(t)
	s.sources.actorWriter = new(LockedActorWriter)
	var retained *NativeSourceSchedulerWork
	s.sources.PrepareNativePolicyResult = func(state State, req NativeParticipantProgressRequest) (*NativePolicyFactoryResult, error) {
		retained = state.NativeSourceTurn.Scheduler.Slots[0].Work
		return NewNativePolicyDecision(req, NativeParticipantPolicyKnownNone, nil)
	}
	admitted, err := requestNativeSourcePolicy(*s.state, s.actor, nil, s.runtime, s.sources, s.purpose)
	if err != nil || admitted == nil || retained == nil {
		t.Fatal("factory never acquired the live slot", err)
	}
	// A fresh session with the same writer cannot reclaim the retained slot.
	later := &nativeSourceResolutionSession{state: s.state, runtime: s.runtime, ctx: s.ctx, actor: s.actor, processing: true, sources: Sources{actorWriter: s.sources.actorWriter}}
	if !later.canUseActorSavepoint() {
		t.Fatal("test did not reach the writer")
	}
	next, _, err := later.closedRecordHandlerTrial(0, nil, readSchedulerSlots)
	if err != nil {
		t.Fatal(err)
	}
	retained.ExecCounts["escape"] = 1
	if next.state.NativeSourceTurn.Scheduler.Slots[0].Work.ExecCounts["escape"] != 0 {
		t.Fatal("reloaned escaped Work")
	}
}

func TestClosedSelectedSlotLateRefusal(t *testing.T) {
	s := phaseTailSession(t)
	s.sources.actorWriter = new(LockedActorWriter)
	s.state.NativeSourceTurn.Scheduler = newNativeSourceScheduler()
	p, _ := playerByIDValue(*s.state, s.actor)
	actor := *p.NativeIndex
	idle := (actor + 1) % 32
	slots := s.state.NativeSourceTurn.Scheduler.Slots
	trial, check, err := s.closedRecordHandlerTrial(0, nil, writeActorSlot)
	if err != nil {
		t.Fatal(err)
	}
	fork := trial.state.NativeSourceTurn.Scheduler.Slots
	if fork[actor].Work == slots[actor].Work || fork[idle].Work != slots[idle].Work {
		t.Fatal("wrong selected writer")
	}
	fork[actor].Work.ExecCounts["refusal"] = 1
	s.state.NativeSourcePreflight = true
	if err := check(); err != ErrNativeSourceFrameUnavailable || slots[actor].Work.ExecCounts["refusal"] != 0 {
		t.Fatal("late refusal published selected writes", err)
	}
	s.state.NativeSourcePreflight = false
	s.state.NativeSourceTurn.Events.Current.Actor = "other"
	trial, _, err = s.closedRecordHandlerTrial(0, nil, writeActorSlot)
	if err != nil {
		t.Fatal(err)
	}
	if trial.state.NativeSourceTurn.Scheduler.Slots[idle].Work == slots[idle].Work {
		t.Fatal("ambiguous actor borrowed slots")
	}
}

func TestClosedExploreGoalStorage(t *testing.T) {
	makeRows := func() []NativeSourceGoal {
		d := new(NativeSourceExploreDecision)
		d.Strategy.Overlays = make([]string, 0, 2)
		return []NativeSourceGoal{{Evaluation: &NativeSourceGoalEvaluation{Explore: d}}}
	}
	a, b := makeRows(), makeRows()
	if !sameClosedGoals(a, b) {
		t.Fatal("identical storage missed")
	}
	// An unused outer goal is still reachable by reslicing the loan.
	if sameClosedGoals(a[:0], make([]NativeSourceGoal, 0, 1)) {
		t.Fatal("ignored spare goal")
	}
	aa, bb := a[0].Evaluation.Explore, b[0].Evaluation.Explore
	aa.Strategy.Overlays[:2][1] = "spare"
	if sameClosedGoals(a, b) {
		t.Fatal("ignored spare element")
	}
	aa.Strategy.Overlays = aa.Strategy.Overlays[:0:0]
	if sameClosedGoals(a, b) {
		t.Fatal("ignored capacity")
	}
	bb.Strategy.Overlays = nil
	if sameClosedGoals(a, b) {
		t.Fatal("ignored nil")
	}
	aa.Strategy.Overlays = nil
	aa.NeededWitness.Attack = math.Copysign(0, -1)
	if sameClosedGoals(a, b) {
		t.Fatal("ignored sign")
	}
}

// The captured Process_Squad_Changes writes a fresh class pass, then fails
// to enter Match_Resources. That write must die with the closed handler.
func TestClosedMatchingRefusalDiscardsClassPass(t *testing.T) {
	path := os.Getenv("CTP_MATCH_CYCLE_FRONTIER")
	if path == "" {
		t.Skip("requires entered ProcessSquadChanges capture")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var state State
	if err := json.Unmarshal(raw, &state); err != nil {
		t.Fatal(err)
	}
	r, err := runtimeRulesForState(state)
	if err != nil {
		t.Fatal(err)
	}
	state.NativeSourceTurn, err = copyOwnedSourceTurnFields(state.NativeSourceTurn)
	if err != nil {
		t.Fatal(err)
	}
	h := state.NativeSourceTurn
	h.Generation = math.MaxUint64
	h.Events.Current.CallbackFrameGeneration = h.Generation
	s := &nativeSourceResolutionSession{state: &state, runtime: r, ctx: context.Background(), actor: h.Actor, purpose: nativeParticipantExecute, processing: true, sources: Sources{actorWriter: new(LockedActorWriter)}}
	p, _ := playerByIDValue(state, s.actor)
	selected := *p.NativeIndex
	work := h.Scheduler.Slots[selected].Work
	prior := work.Classes
	cold, _, err := s.ownedCallbackTrial()
	if err != nil {
		t.Fatal(err)
	}
	_, want := cold.runMatchingPrefixInTrial()
	pass := cold.state.NativeSourceTurn.Scheduler.Slots[selected].Work.Classes
	if want == nil || pass == nil || pass.Callback.FrameGeneration != math.MaxUint64 {
		t.Fatal("expected real refusal after class pass", want)
	}
	// No reader has renewed this failed producer. It may have sized the
	// speculative successor, but it cannot authorize the rollback root.
	candidate := remainderWireSizes.candidate(work.LastGoalChanges.Actor)
	if candidate.owned == nil || candidate.owned.Classes == nil || candidate.owned.Classes.Callback != pass.Callback {
		t.Fatal("closed class writer did not account for its changed callback")
	}
	checkProcessedSquadWorkBound(t, work)

	_, got := s.runMatchingPrefix()
	if got == nil || got.Error() != want.Error() || s.state.NativeSourceTurn != h || work.Classes != prior {
		t.Fatalf("failed matching prefix published a slot write: got %v, want %v", got, want)
	}
}
