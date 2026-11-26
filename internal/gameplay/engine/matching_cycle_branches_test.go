package engine

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func TestCapturedMatchingCyclePrefix(t *testing.T) {
	path := os.Getenv("CTP_MATCH_CYCLE_FRONTIER")
	if path == "" {
		t.Skip("requires entered established human ProcessSquadChanges capture")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	session := func() *nativeSourceResolutionSession {
		var state State
		if err := json.Unmarshal(raw, &state); err != nil {
			t.Fatal(err)
		}
		r, err := runtimeRulesForState(state)
		if err != nil {
			t.Fatal(err)
		}
		return &nativeSourceResolutionSession{ctx: context.Background(), state: &state, runtime: r, actor: state.NativeSourceTurn.Actor, purpose: nativeParticipantExecute, processing: true}
	}
	base, group := session(), session()
	want := separateMatchingRun(t, base)
	got, err := group.runMatchingPrefix()
	if err != nil || !reflect.DeepEqual(want, got) || !reflect.DeepEqual(base.state, group.state) || got.ref.MatchCycle < 5 {
		t.Fatalf("matching prefix differs from separate event trials: %v", err)
	}
}

func TestCapturedMatchingCycleBranches(t *testing.T) {
	s := capturedBatchState(t)
	p, _ := playerByIDValue(s, "account-13")
	if p.NativeIndex == nil {
		t.Fatal("missing actor")
	}
	h, err := copyOwnedSourceTurnFields(s.NativeSourceTurn)
	if err != nil {
		t.Fatal(err)
	}
	run := func(b *matchingCycleBranches) *NativeSourceTurnState {
		turn := h
		for i := 0; i < 4; i++ {
			w := b.writerTurn(turn)
			w.Scheduler.Slots[*p.NativeIndex].Work.TotalAgents += int32(i)
			var e error
			turn, e = b.renewTurn(w)
			if e != nil {
				t.Fatal(e)
			}
		}
		return turn
	}
	branches := func() *matchingCycleBranches { return &matchingCycleBranches{selected: *p.NativeIndex} }
	b := branches()
	a := run(b)
	if !b.ready || !reflect.DeepEqual(a, run(nil)) {
		t.Fatal("established codec images differ")
	}
	single := testing.AllocsPerRun(2, func() { run(nil) })
	group := testing.AllocsPerRun(2, func() { run(branches()) })
	t.Logf("four matching writer/codec boundaries: %.0f -> %.0f allocations", single, group)
	if group >= single*0.85 {
		t.Fatal("idle branches repeatedly cloned")
	}
}

func TestPrivateMatchingCycleFallsBackAfterCodecChange(t *testing.T) {
	s := unrankedMatchingFixture(t)
	h := s.state.NativeSourceTurn
	slots := h.Scheduler.Slots
	slots[31].Work.GoalRemovals = []NativeSourceGoalRemoval{}
	b := matchingCycleBranches{selected: 1}
	w := b.writerTurn(h)
	c, err := b.renewTurn(w)
	if err != nil || !b.disabled || c.Scheduler.Slots[31].Work.GoalRemovals != nil {
		t.Fatal("unexpected idle codec change not handled", err)
	}
	w = b.writerTurn(c)
	if w.Scheduler.Slots[31].Work == c.Scheduler.Slots[31].Work || !reflect.DeepEqual(w, cloneNativeSourceTurn(c)) {
		t.Fatal("did not return to full writer")
	}
}

func TestPrivateMatchingCycleKeepsIdleBranches(t *testing.T) {
	s := unrankedMatchingFixture(t)
	h, err := copyOwnedSourceTurnFields(s.state.NativeSourceTurn)
	if err != nil {
		t.Fatal(err)
	}
	p, _ := playerByIDValue(*s.state, s.actor)
	i := *p.NativeIndex
	cycle := matchingCycleBranches{selected: i}
	for step := 0; step < 3; step++ {
		old := h
		w := cycle.writerTurn(h)
		want := cloneNativeSourceTurn(h)
		if !reflect.DeepEqual(w, want) {
			t.Fatal("writer representation changed", step)
		}
		if step > 0 && w.Scheduler.Slots[31].Work != cycle.writer[31].Work {
			t.Fatal("idle writer copied again")
		}
		if w.Scheduler.Slots[i].Work == old.Scheduler.Slots[i].Work {
			t.Fatal("selected writer aliases input")
		}
		w.Generation++
		h, err = cycle.renewTurn(w)
		if err != nil {
			t.Fatal(err)
		}
		c, err := copyOwnedSourceTurnFields(w)
		if err != nil || !reflect.DeepEqual(h, c) {
			t.Fatal("codec changed", step, err)
		}
		if !cycle.ready {
			t.Fatal("codec-stable idle rows not retained")
		}
		if h.Scheduler.Slots[i].Work == w.Scheduler.Slots[i].Work {
			t.Fatal("selected codec branch aliases writer")
		}
	}
}

func TestCapturedOwnedMatchingSuccessor(t *testing.T) {
	path := os.Getenv("CTP_MATCH_CYCLE_FRONTIER")
	if path == "" {
		t.Skip("requires six-cycle ProcessSquadChanges capture")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var state State
	if err = json.Unmarshal(raw, &state); err != nil {
		t.Fatal(err)
	}
	r, err := runtimeRulesForState(state)
	if err != nil {
		t.Fatal(err)
	}
	s := &nativeSourceResolutionSession{ctx: context.Background(), state: &state, runtime: r, actor: state.NativeSourceTurn.Actor, purpose: nativeParticipantExecute, processing: true}
	d, err := s.runMatchingPrefix()
	if err != nil || d == nil || d.ref.MatchCycle != 5 {
		t.Fatal("did not reach full captured six-cycle prefix", d, err)
	}
	root := *s.state
	old := *s
	old.state = &root
	if a, err := old.runUnrankedMatchingCycle(); err != nil || a != nil {
		t.Fatal(a, err)
	}
	cold := s.state.Tiles
	if a, err := s.finishOwnedMatchingDecision(); err != nil || a != nil {
		t.Fatal(a, err)
	}
	if !reflect.DeepEqual(s.state, old.state) || &cold[0] != &s.state.Tiles[0] {
		t.Fatal("final published state or cold branch ownership differs")
	}
}
