package engine

import (
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeCompletionHistoryCapture(tb testing.TB) (State, string, *NativeSourceSchedulerWork, *rules.RuntimeRules) {
	tb.Helper()
	state, r := nativeSchedulerWorkCapture(tb)
	for _, slot := range state.NativeSourceTurn.Scheduler.Slots {
		w := slot.Work
		if w == nil {
			continue
		}
		n := 0
		for _, p := range w.MatchingHistory.rows() {
			if p.Completion != nil {
				n++
			}
		}
		if n >= 3 {
			return state, w.MatchingHistory[0].borrow().Callback.Actor, w, r
		}
	}
	tb.Fatal("capture lacks repeated retained-cycle completions")
	return State{}, "", nil, nil
}

func TestNativeMatchingCompletionHistoryWorkBudget(t *testing.T) {
	s, a, w, r := nativeCompletionHistoryCapture(t)
	start := time.Now()
	alloc := testing.AllocsPerRun(5, func() {
		if err := validateNativeSourceMatchingWork(s, a, w, r); err != nil {
			t.Fatal(err)
		}
	})
	t.Logf("%.0f allocs, warmup + five validations %v", alloc, time.Since(start))
	// Even with a warm retired-chain receipt, resolving the live cursor for
	// each reference used 429 allocations on 596ab447.
	if alloc > 375 {
		t.Fatalf("repeated completion validation: %.0f allocations", alloc)
	}
}

func TestNativeMatchingCompletionHistoryRejectsMutableInputs(t *testing.T) {
	state, actor, work, r := nativeCompletionHistoryCapture(t)
	validate := func() error { return validateNativeSourceMatchingWork(state, actor, work, r) }
	var last *ArchivedMatchingPass
	for _, h := range work.MatchingHistory {
		if h.borrow().Completion != nil {
			last = h
		}
	}
	row := last.borrow()
	founding := historicalFoundingPass(work, row.Callback, row.Completion.FoundingDigest)
	var founder *ArchivedMatchingPass
	for _, h := range work.MatchingHistory {
		if h.borrow() == founding {
			founder = h
			break
		}
	}
	if founder == nil || len(work.AgentDeaths) == 0 {
		t.Fatal("expected physical founding and death")
	}
	for _, tc := range []struct {
		name   string
		mutate func() func()
	}{
		{"live cursor invalid at unchanged revision", func() func() {
			player, _ := playerByIDValue(state, actor)
			cursor := nationForID(&state, player.NationID).NativeParticipant
			old := cursor.Genesis.Sequence
			cursor.Genesis.Sequence = state.EventSequence + 1
			return func() { cursor.Genesis.Sequence = old }
		}},
		{"founding checkpoint", func() func() {
			return editMatchingFixture(t, founder, func(p *NativeSourceMatchingPass) { flipPassByte(&p.Checkpoint, 0) })
		}},
		{"physical death", func() func() {
			death := &work.AgentDeaths[0]
			old := death.UnitID
			death.UnitID += "changed"
			return func() { death.UnitID = old }
		}},
		{"later goal link", func() func() {
			return editMatchingFixture(t, last, func(p *NativeSourceMatchingPass) { p.Completion.GoalID += "changed" })
		}},
		{"later policy link", func() func() {
			return editMatchingFixture(t, last, func(p *NativeSourceMatchingPass) { p.Completion.RemoveWhenComplete = !p.Completion.RemoveWhenComplete })
		}},
		{"later predecessor", func() func() {
			return editMatchingFixture(t, last, func(p *NativeSourceMatchingPass) { p.Completion.PreviousDigest = p.Digest })
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := validate(); err != nil {
				t.Fatal(err)
			}
			undo := tc.mutate()
			defer undo()
			assertMatchingFixtureWire(t, work.MatchingHistory)
			if err := validate(); err == nil {
				t.Fatal("accepted mutated work at identical revision")
			}
		})
	}
}

// The receipt is process-local, not ownership. A cloned foreign slot can hit,
// but identical revision, digest and object addresses cannot hide changed data.
func TestRetiredFoundingReplayMatchesColdHistory(t *testing.T) {
	state, actor, work, r := nativeCompletionHistoryCapture(t)
	var cache retiredFoundingCache
	validator := func() *nativeMatchingWorkValidation {
		return &nativeMatchingWorkValidation{nativeSchedulerReferenceValidator: newNativeSchedulerReferenceValidator(state, actor, r), work: work}
	}
	if err := validator().validateHistoryWithCache(&cache, nil); err != nil {
		t.Fatal(err)
	}
	work = cloneNativeSourceSchedulerWork(work)
	prefix := retiredFoundingPrefix(work.MatchingHistory.rows())
	if len(prefix) < 2 || cache.validatedPrefix(validator(), prefix) != len(prefix) {
		t.Fatal("unchanged restored history did not reuse exact records")
	}
	first, last := prefix[0], prefix[len(prefix)-1]
	for _, tc := range []struct {
		name   string
		change func() func()
	}{
		{"terminal bytes", func() func() {
			return editMatchingFixture(t, work.MatchingHistory[len(prefix)-1], func(p *NativeSourceMatchingPass) { flipPassByte(&p.Checkpoint, 0) })
		}},
		{"intermediate callback", func() func() {
			return editMatchingFixture(t, work.MatchingHistory[1], func(p *NativeSourceMatchingPass) { p.Callback.EventSerial++ })
		}},
		{"physical receipt", func() func() {
			return editMatchingFixture(t, work.MatchingHistory[0], func(p *NativeSourceMatchingPass) { p.Founding.ArmyID += "x" })
		}},
		{"source goal no longer settlement", func() func() {
			player, _ := playerByIDValue(state, actor)
			goals := state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex].Goals
			for i := range goals {
				if nativeSourceGoalAllocationID(goals[i]) == last.Completion.GoalID {
					old := goals[i].TypeID
					goals[i].TypeID = "GOAL_EXPLORE"
					return func() { goals[i].TypeID = old }
				}
			}
			t.Fatal("capture missing retained founding goal")
			return nil
		}},
		{"actual schedule identity", func() func() {
			old := state.Rules.Version
			state.Rules.Version += "x"
			return func() { state.Rules.Version = old }
		}},
		{"last serial no longer historical", func() func() {
			frontier := state.NativeSourceTurn.Events
			old := frontier.NextSerial
			frontier.NextSerial = last.Callback.EventSerial
			return func() { frontier.NextSerial = old }
		}},
		{"resurrected founder", func() func() {
			old := state.Armies
			state.Armies = append(state.Armies, Army{ID: first.Founding.ArmyID})
			return func() { state.Armies = old }
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			undo := tc.change()
			defer undo()
			cold := validator().validateHistoryWithCache(nil, nil)
			hot := validator().validateHistoryWithCache(&cache, nil)
			if cold == nil || hot == nil || cold.Error() != hot.Error() {
				t.Fatalf("hot=%v cold=%v", hot, cold)
			}
		})
	}
}

func TestRetiredFoundingReplayExtendsValidatedPrefix(t *testing.T) {
	state, actor, original, r := nativeCompletionHistoryCapture(t)
	work := cloneNativeSourceSchedulerWork(original)
	all := work.MatchingHistory
	if len(retiredFoundingPrefix(all.rows())) < 3 {
		t.Fatal("missing retained-cycle chain")
	}
	// The next callback can append the newly retired pass to the same chain.
	work.MatchingHistory = all[:2]
	work.Matching = cloneNativeSourceMatchingPass(all[2].borrow())
	var cache retiredFoundingCache
	validator := func() *nativeMatchingWorkValidation {
		return &nativeMatchingWorkValidation{nativeSchedulerReferenceValidator: newNativeSchedulerReferenceValidator(state, actor, r), work: work}
	}
	if err := validator().validateHistoryWithCache(&cache, nil); err != nil {
		t.Fatal(err)
	}
	work.MatchingHistory = all
	work.Matching = original.Matching
	if got := cache.validatedPrefix(validator(), retiredFoundingPrefix(all.rows())); got != 2 {
		t.Fatal("replayed unchanged prefix on append")
	}
	editMatchingFixture(t, all[2], func(p *NativeSourceMatchingPass) { flipPassByte(&p.Checkpoint, 0) })
	if err := validator().validateHistoryWithCache(&cache, nil); err == nil {
		t.Fatal("accepted malformed appended pass")
	}
}

func TestSchedulerWorkRechecksRetiredForeignSlot(t *testing.T) {
	state, actor, w, r := nativeCompletionHistoryCapture(t)
	// Select another country's frame. The work validator must still inspect
	// the old owner's history, independently of dispatcher admission.
	for _, player := range state.Players {
		if player.ID != actor && player.Controller == ControllerHuman {
			state.NativeSourceTurn.Actor = player.ID
			break
		}
	}
	if state.NativeSourceTurn.Actor == actor {
		t.Fatal("capture lacks another country")
	}

	if err := validateNativeSourceSchedulerWork(state, r); err != nil {
		t.Fatal(err)
	}
	editMatchingFixture(t, w.MatchingHistory[len(w.MatchingHistory)-1], func(p *NativeSourceMatchingPass) { flipPassByte(&p.Checkpoint, len(p.Checkpoint.raw)-1) }) // same handle, digest, generation and revision
	v := nativeMatchingWorkValidation{nativeSchedulerReferenceValidator: newNativeSchedulerReferenceValidator(state, actor, r), work: w}
	cold := v.validateHistoryWithCache(nil, nil)
	hot := validateNativeSourceSchedulerWork(state, r)
	if cold == nil || hot == nil || hot.Error() != cold.Error() {
		t.Fatalf("foreign corruption: hot=%v cold=%v", hot, cold)
	}
}

// A restored established slot need not pass through the earlier, founder-only
// turn in this process. Later retired Move rows cannot prevent admission of
// its separately validated prefix, nor are those rows covered by the receipt.
func TestRetiredFoundingPrefixAfterMixedRestore(t *testing.T) {
	s := establishedSlotState(t)
	r, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	var chains, passes int
	for _, slot := range s.NativeSourceTurn.Scheduler.Slots {
		w := slot.Work
		if w == nil {
			continue
		}
		prefix := retiredFoundingPrefix(w.MatchingHistory.rows())
		if len(prefix) < 2 || len(prefix) == len(w.MatchingHistory) {
			continue
		}
		a := prefix[0].Callback.Actor
		validator := func() *nativeMatchingWorkValidation {
			return &nativeMatchingWorkValidation{nativeSchedulerReferenceValidator: newNativeSchedulerReferenceValidator(s, a, r), work: w}
		}
		var receipts retiredFoundingCache
		if err := validator().validateHistoryWithCache(&receipts, nil); err != nil {
			t.Fatal(err)
		}
		passes += receipts.validatedPrefix(validator(), prefix)
		chains++
		restore := editMatchingFixture(t, w.MatchingHistory[len(prefix)], func(p *NativeSourceMatchingPass) { flipPassByte(&p.Checkpoint, 0) })
		hot, cold := validator().validateHistoryWithCache(&receipts, nil), validator().validateHistoryWithCache(nil, nil)
		restore()
		if cold == nil || hot == nil || cold.Error() != hot.Error() {
			t.Fatalf("suffix: warm=%v cold=%v", hot, cold)
		}
	}
	t.Logf("mixed restored chains: %d, reusable retired passes: %d", chains, passes)
	if chains != 5 || passes != 30 {
		t.Fatal("restored prefix replayed")
	}
}
