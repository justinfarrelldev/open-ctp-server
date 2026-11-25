package engine

import (
	"context"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeMoveBatchKeepsNextIndependentTask(t *testing.T) {
	id := retail.ScheduleIdentity{GameID: 1, PlayerID: "player", RulesVersion: "v", Turn: 1, RulesHash: strings.Repeat("a", 64), AIHash: strings.Repeat("b", 64), Pass: 1}
	in := retail.AllocationInput{Budgets: []rules.OriginalAIGoalElement{{GoalID: "GOAL_EXPLORE", MaxEval: 2}}}
	for i, a := range []string{"a", "b"} {
		g := "g" + a
		in.Goals = append(in.Goals, retail.AllocationGoal{ID: g, TypeID: "GOAL_EXPLORE", Sequence: uint64(i + 1), Priority: 100, RequiredClass: retail.ClassExplore, Needed: retail.Strength{Agents: 1}})
		in.Squads = append(in.Squads, retail.AllocationSquad{ID: a, Agents: []retail.AllocationAgent{{ID: a, Executable: true, Class: retail.ClassExplore, Strength: retail.Strength{Agents: 1}}}})
		in.Bids = append(in.Bids, retail.AllocationBid{GoalID: g, AgentID: a, Value: 100})
	}
	ctx := context.Background()
	s, err := retail.NewSchedule(ctx, id, in)
	if err != nil {
		t.Fatal(err)
	}
	s, t1, err := s.Next(ctx)
	if err != nil {
		t.Fatal(err)
	}
	first, digest, err := retail.EncodeSchedule(s)
	if err != nil {
		t.Fatal(err)
	}
	s, t2, err := advanceNativeSourceMoveBatch(ctx, s, t1.ID, t1.AgentIDs[0], true)
	if err != nil || t2 == nil || t2.AgentIDs[0] == t1.AgentIDs[0] {
		t.Fatalf("second independent task lost: %+v %v", t2, err)
	}
	done, t3, err := advanceNativeSourceMoveBatch(ctx, s, t2.ID, t2.AgentIDs[0], false)
	if err != nil || t3 != nil || !done.Checkpoint().Done || len(done.Checkpoint().Allocation.Committed) != 1 {
		t.Fatalf("failed offer not rolled back: %v", err)
	}

	w := NativeSourceSchedulerWork{Matching: &NativeSourceMatchingPass{Batch: &NativeSourceMoveBatch{}}}
	if err := installNativeSourceMatchingNoActionResult(&w, s.Checkpoint(), done, nil); err != nil {
		t.Fatal(err)
	}
	if w.MaxUndercommitted == nil || *w.MaxUndercommitted != int64(done.Checkpoint().Allocation.HighestUndercommitted) {
		t.Fatal("failed offer lost undercommitted priority")
	}
	ref := NativeSourceCallbackReference{Actor: "player", EventSerial: id.Pass}
	body := NativeSourceMoveOffer{TaskID: t1.ID, ArmyID: t1.AgentIDs[0], UnitID: "one", From: "origin", To: "step", CommandID: NativeSourceMatchingCommandID(t1.ID, ref)}
	failed := NativeSourceMoveOffer{TaskID: t2.ID, ArmyID: t2.AgentIDs[0], UnitID: "two", From: "origin"}
	raw, last, _ := retail.EncodeSchedule(done)
	p := NativeSourceMatchingPass{Callback: ref, Checkpoint: raw, Digest: last, Batch: &NativeSourceMoveBatch{First: first, Digest: digest, Offers: []NativeSourceMoveOffer{body, failed}}}
	state := State{Tiles: []Tile{{ID: "origin"}, {ID: "step", X: 1}}, Armies: []Army{{ID: body.ArmyID, OwnerID: "player", UnitIDs: []string{"one"}}, {ID: failed.ArmyID, OwnerID: "player", UnitIDs: []string{"two"}}}}
	if err := validateNativeSourceMoveBatch(state, &NativeSourceSchedulerWork{}, &p, done.Checkpoint()); err != nil {
		t.Fatal(err)
	}
	later := ref
	later.MatchCycle++
	later.EventSerial = id.Pass + 1
	later.FrameGeneration++
	next, err := resumeNativeSourceMoveBatch(ctx, &p, done, later)
	if err != nil {
		t.Fatal(err)
	}
	pending, err := retail.DecodeSchedule(ctx, next.Checkpoint, next.Digest, retail.ScheduleIdentity{GameID: id.GameID, PlayerID: id.PlayerID, RulesVersion: id.RulesVersion, Turn: id.Turn, RulesHash: id.RulesHash, AIHash: id.AIHash, Pass: later.EventSerial})
	if err != nil {
		t.Fatal(err)
	}
	cp := pending.Checkpoint()
	if cp.Pending == nil || len(cp.Pending.AgentIDs) != 1 || cp.Pending.AgentIDs[0] != failed.ArmyID || len(cp.Allocation.Committed) != 2 {
		t.Fatalf("lost retained ready offer or prior commitment: %+v", cp.Pending)
	}
	work := &NativeSourceSchedulerWork{MatchingHistory: []*NativeSourceMatchingPass{&p}}
	if err := validateNativeSourceMoveBatch(state, work, next, cp); err != nil {
		t.Fatal(err)
	}
	next.Batch.PreviousDigest = "wrong"
	if err := validateNativeSourceMoveBatch(state, work, next, cp); err == nil {
		t.Fatal("retained pass trusted wrong predecessor")
	}
	p.Batch.Offers[0].UnitID = "two"
	if err := validateNativeSourceMoveBatch(state, &NativeSourceSchedulerWork{}, &p, done.Checkpoint()); err == nil {
		t.Fatal("accepted a different army's physical subject")
	}
}
