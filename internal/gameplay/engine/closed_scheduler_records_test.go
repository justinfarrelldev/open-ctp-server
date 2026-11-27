package engine

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"reflect"
	"strings"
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

	// Prime the writer with a detached prior turn. The captured refusal must
	// exercise a partial idle row, not just a cold copy with no candidates.
	warm, err := copyOwnedSourceTurnFields(h)
	if err != nil {
		t.Fatal(err)
	}
	const idle = 2
	if idle == selected || len(warm.Scheduler.Slots[idle].Goals) == 0 {
		t.Fatal("need populated idle slot in matching capture")
	}
	warm.Scheduler.Slots[idle].Work.ExecCounts["previous"]++
	writer := s.sources.actorWriter
	if _, ok := writer.closedSchedulerTurn(warm, selected); !ok || writer.slotImages[idle] == nil {
		t.Fatal("no private idle comparison image")
	}
	previous := writer.slotImages[idle]
	_, got := s.runMatchingPrefix()
	if got == nil || got.Error() != want.Error() || s.state.NativeSourceTurn != h || work.Classes != prior {
		t.Fatalf("failed matching prefix published a slot write: got %v, want %v", got, want)
	}
	current := writer.slotImages[idle]
	if current == previous || &current.Goals[0] != &previous.Goals[0] || current.Work.ExecCounts["previous"] != 0 {
		t.Fatal("refusal did not exercise partial idle goal reuse")
	}
}

func TestClosedSchedulerPartialGoalBranches(t *testing.T) {
	for _, change := range []string{"Work", "Goals", "NewGoals", "normalized Work", "spare goal"} {
		t.Run(change, func(t *testing.T) {
			h := nativeSourceCallbackCopyFixture().NativeSourceTurn
			seed := h.Scheduler.Slots[0]
			seed.NewGoals = cloneNativeSourceSchedulerSlot(seed).Goals
			seed.FieldObjective = &seed.Goals[0]
			h.Scheduler = newNativeSourceScheduler()
			slots := h.Scheduler.Slots
			slots[0], slots[1] = seed, seed
			var w LockedActorWriter
			// Warm both slots while idle. The second fork promotes slot 1
			// to a writer despite the presence of its own matching image.
			if _, ok := w.closedSchedulerTurn(h, -1); !ok || w.slotImages[0] == nil || w.slotImages[1] == nil {
				t.Fatal("missing prior private image for idle or newly selected slot")
			}
			prior := w.slotImages[0]
			switch change {
			case "Work":
				seed.Work.ExecCounts["changed"]++
			case "Goals":
				seed.Goals[0].Sequence++
			case "NewGoals":
				seed.NewGoals[0].Sequence++
			case "normalized Work":
				seed.Work.ExecCounts["invalid\xff"]++
			case "spare goal":
				spare := []NativeSourceGoal{seed.Goals[0], {Sequence: 7}}
				slots[0].Goals = spare[:1]
			}
			next, ok := w.closedSchedulerTurn(h, 1)
			cold, err := copyOwnedSourceTurnFields(h)
			if !ok || err != nil || !sameActorStorage(reflect.ValueOf(next), reflect.ValueOf(cold)) {
				t.Fatal("partial result differs from detached codec", err)
			}
			idle, selected := next.Scheduler.Slots[0], next.Scheduler.Slots[1]
			image := w.slotImages[0]
			if idle.Work == image.Work || selected.Work == image.Work {
				t.Fatal("published private Work")
			}
			if change != "Goals" && change != "spare goal" && (&idle.Goals[0] != &slots[0].Goals[0] || &image.Goals[0] != &prior.Goals[0]) {
				t.Error("recopied fixed Goals")
			}
			if change != "NewGoals" && (&idle.NewGoals[0] != &slots[0].NewGoals[0] || &image.NewGoals[0] != &prior.NewGoals[0]) {
				t.Error("recopied fixed NewGoals")
			}
			// The returned row can be a future writer. Even a normalized
			// remainder must not publish the reused private comparison lists.
			idle.Goals[0].Evaluation.Unavailable = "published goals"
			idle.NewGoals[0].Evaluation.Unavailable = "published new goals"
			if image.Goals[0].Evaluation.Unavailable == "published goals" || image.NewGoals[0].Evaluation.Unavailable == "published new goals" {
				t.Error("private witness escaped")
			}
			*selected.FieldObjective.SettlementValue = 2
			*selected.Goals[0].SettlementValue = 3
			*selected.NewGoals[0].SettlementValue = 4
			if *seed.Goals[0].SettlementValue != 1 || *seed.NewGoals[0].SettlementValue != 1 || *selected.FieldObjective.SettlementValue != 2 {
				t.Error("selected writable alias was not detached")
			}
		})
	}
}

func TestClosedSchedulerPartialGoalFallback(t *testing.T) {
	s := phaseTailSession(t)
	w := new(LockedActorWriter)
	s.sources.actorWriter = w
	h := s.state.NativeSourceTurn
	h.Scheduler = newNativeSourceScheduler()
	slots := h.Scheduler.Slots
	slots[0].Goals = []NativeSourceGoal{{Sequence: 1}}
	if _, ok := w.closedSchedulerTurn(h, -1); !ok || w.slotImages[0] == nil {
		t.Fatal("no fixed image")
	}
	slots[0].Work.ExecCounts[strings.Repeat("<", maxNativeSchedulerWorkBytes/6)]++
	if _, ok := w.closedSchedulerTurn(h, -1); ok {
		t.Fatal("fixed goals bypassed Work's escaped wire bound")
	}
	// The original whole-turn marshal encounters NaN before Work's decode bound.
	nan := math.NaN()
	slots[1].NewGoals = []NativeSourceGoal{{SettlementValue: &nan}}
	_, _, want := s.ownedCallbackTrial()
	_, _, got := s.closedRecordHandlerTrial(0, nil, readSchedulerSlots)
	if want == nil || !strings.Contains(want.Error(), "NaN") || got == nil || got.Error() != want.Error() {
		t.Fatalf("closed refusal %v, cold %v", got, want)
	}
}

func BenchmarkCapturedClosedSchedulerChangedWork(b *testing.B) {
	h, err := copyOwnedSourceTurnFields(capturedBatchState(b).NativeSourceTurn)
	if err != nil {
		b.Fatal(err)
	}
	var writer LockedActorWriter
	if _, ok := writer.closedSchedulerTurn(h, 1); !ok {
		b.Fatal("no closed turn")
	}
	slot := &h.Scheduler.Slots[2]
	if len(slot.Goals) == 0 || writer.slotImages[2] == nil {
		b.Fatal("expected fixed populated idle row")
	}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		slot.Work.ExecCounts["changed"]++
		if _, ok := writer.closedSchedulerTurn(h, 1); !ok {
			b.Fatal("no closed turn")
		}
	}
}
