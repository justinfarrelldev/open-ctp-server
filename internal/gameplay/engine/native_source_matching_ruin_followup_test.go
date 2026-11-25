package engine

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestRuinFollowupCanonicalNextTaskAfterMove(t *testing.T) {
	ctx := context.Background()
	id := retail.ScheduleIdentity{GameID: 1, PlayerID: "ai", Turn: 7, RulesVersion: "test", RulesHash: strings.Repeat("a", 64), AIHash: strings.Repeat("b", 64), Pass: 10}
	priorRef := NativeSourceCallbackReference{Actor: "ai", EventActor: "ai", EventKind: NativeSourceEventProcessMatches, Callback: NativeSourceCallbackMatchResources, EventSerial: 10, FrameGeneration: 20}
	ref := priorRef
	ref.MatchCycle, ref.EventSerial, ref.FrameGeneration = 2, 16, 30
	birth := &NativeSourceSquadBirth{Callback: &NativeSourceCallbackReference{EventSerial: 15, FrameGeneration: 28}}
	tooEarly := ref
	tooEarly.MatchCycle, tooEarly.EventSerial = 1, 12
	if !nativeSourceRuinFollowupCycle(priorRef, ref, birth) || nativeSourceRuinFollowupCycle(priorRef, tooEarly, birth) {
		t.Fatal("the new squad did not wait for the cycle after CreatedArmy")
	}
	const kind = "GOAL_SETTLE_LAND"
	goal := func(id string, seq uint64) retail.AllocationGoal {
		return retail.AllocationGoal{ID: id, TypeID: kind, Sequence: seq, Priority: retail.Utility(100 - seq), RequiredClass: retail.ClassSpecial, Needed: retail.Strength{Agents: 1}}
	}
	mover := retail.AllocationAgent{ID: "mover", Class: retail.ClassSpecial, Executable: true, NeedsOrders: true}
	schedule, err := retail.NewSchedule(ctx, id, retail.AllocationInput{
		Budgets: []rules.OriginalAIGoalElement{{GoalID: kind, MaxEval: 2}}, Goals: []retail.AllocationGoal{goal("first", 1), goal("second", 2)},
		Squads: []retail.AllocationSquad{{ID: mover.ID, Agents: []retail.AllocationAgent{mover}}},
		Bids:   []retail.AllocationBid{{GoalID: "first", AgentID: mover.ID, Value: 100}}, FreshStrengths: []retail.AllocationStrength{{AgentID: mover.ID, Strength: retail.Strength{Agents: 1}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	pending, _, err := schedule.Next(ctx)
	if err != nil {
		t.Fatal(err)
	}
	prior, _, err := resolveNativeSourceMatchedMoveTail(ctx, pending, priorRef, nil, 12)
	if err != nil {
		t.Fatal(err)
	}
	raw, digest, err := retail.EncodeSchedule(prior)
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := retail.DecodeSchedule(ctx, raw, digest, id)
	if err != nil {
		t.Fatal(err)
	}
	nomads := retail.AllocationSquad{ID: "nomads", Agents: []retail.AllocationAgent{{ID: "nomads", Class: retail.ClassSpecial, Executable: true, NeedsOrders: true}}}
	proof := &NativeSourceRuinFollowup{Bids: []retail.AllocationBid{{GoalID: "first", AgentID: nomads.ID, Value: 100}, {GoalID: "second", AgentID: nomads.ID, Value: 80}}, Strength: retail.AllocationStrength{AgentID: nomads.ID, Strength: retail.Strength{Agents: 1}}}
	nextID := id
	nextID.Pass = ref.EventSerial
	next, err := nativeSourceRuinFollowupPending(ctx, prior, nextID, nomads, proof)
	if err != nil {
		t.Fatal(err)
	}
	replayed, err := nativeSourceRuinFollowupPending(ctx, reopened, nextID, nomads, proof)
	if err != nil {
		t.Fatal(err)
	}
	before, beforeDigest, err := retail.EncodeSchedule(next)
	if err != nil {
		t.Fatal(err)
	}
	after, afterDigest, err := retail.EncodeSchedule(replayed)
	if err != nil || !bytes.Equal(before, after) || beforeDigest != afterDigest {
		t.Fatalf("saved predecessor did not produce the exact pending bytes: %v", err)
	}
	cp := replayed.Checkpoint()
	if cp.Pending == nil || !cp.Pending.CanExecute || cp.Pending.GoalID != "second" || len(cp.Pending.AgentIDs) != 1 || cp.Pending.AgentIDs[0] != nomads.ID || cp.Input.Squads[0].Agents[0].Executable || !cp.Input.Squads[1].Agents[0].Executable || len(cp.Allocation.Committed) != 2 {
		t.Fatalf("the next ordinary body was not the unused fresh squad: %+v", cp)
	}
	finished, _, err := resolveNativeSourceMatchedMoveTail(ctx, replayed, ref, nil, 20)
	if err != nil || finished.Checkpoint().Input.Squads[1].Agents[0].Executable || len(finished.Checkpoint().Allocation.Committed) != 2 {
		t.Fatalf("second ordinary move outcome lost real commitments or flags: %v", err)
	}
}
