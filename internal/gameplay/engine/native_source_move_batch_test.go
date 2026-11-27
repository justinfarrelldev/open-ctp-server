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
	s, t2, err := resolveNativeSourceBatchOffer(ctx, s, nil, NativeSourceMoveOffer{TaskID: t1.ID, ArmyID: t1.AgentIDs[0], To: "step"})
	if err != nil || t2 == nil || t2.AgentIDs[0] == t1.AgentIDs[0] {
		t.Fatalf("second independent task lost: %+v %v", t2, err)
	}
	done, t3, err := resolveNativeSourceBatchOffer(ctx, s, nil, NativeSourceMoveOffer{TaskID: t2.ID, ArmyID: t2.AgentIDs[0]})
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
	ref := NativeSourceCallbackReference{Actor: "player", EventSerial: id.Pass, NativeIdentityHash: strings.Repeat("c", 64)}
	body := NativeSourceMoveOffer{TaskID: t1.ID, ArmyID: t1.AgentIDs[0], UnitID: "one", From: "origin", To: "step", CommandID: NativeSourceMatchingCommandID(t1.ID, ref)}
	failed := NativeSourceMoveOffer{TaskID: t2.ID, ArmyID: t2.AgentIDs[0], UnitID: "two", From: "origin"}
	raw, last, _ := retail.EncodeSchedule(done)
	p := NativeSourceMatchingPass{Callback: ref, Checkpoint: freezePassCheckpoint(raw), Digest: last, Batch: &NativeSourceMoveBatch{First: first, Digest: digest, Offers: []NativeSourceMoveOffer{body, failed}}}
	state := State{Tiles: []Tile{{ID: "origin"}, {ID: "step", X: 1}}, Armies: []Army{{ID: body.ArmyID, OwnerID: "player", UnitIDs: []string{"one"}}, {ID: failed.ArmyID, OwnerID: "player", UnitIDs: []string{"two"}}}}
	if err := validateNativeSourceMoveBatch(state, &NativeSourceSchedulerWork{}, &p, done.Checkpoint()); err != nil {
		t.Fatal(err)
	}
	// A defender's old batch keeps its own replay identity after the
	// attacker's CombatKill removes the unit from the live roster.
	killed := state
	killed.Armies = state.Armies[1:]
	deaths := &NativeSourceSchedulerWork{AgentDeaths: []NativeSourceAgentDeath{{ArmyID: body.ArmyID, UnitID: body.UnitID, Birth: NativeSourceSquadBirth{NativeIdentityHash: p.Callback.NativeIdentityHash}, Callback: NativeSourceCallbackReference{Actor: "opponent", Callback: NativeSourceCallbackCombatKill, FrameGeneration: 1}}}}
	if err := validateNativeSourceMoveBatch(killed, deaths, &p, done.Checkpoint()); err != nil {
		t.Fatal(err)
	}
	deaths.AgentDeaths[0].Birth.NativeIdentityHash = strings.Repeat("d", 64)
	if err := validateNativeSourceMoveBatch(killed, deaths, &p, done.Checkpoint()); err == nil {
		t.Fatal("batch accepted another owner's death")
	}
	later := ref
	later.MatchCycle++
	later.EventSerial = id.Pass + 1
	later.FrameGeneration++
	next, err := resumeNativeSourceMoveBatch(ctx, &p, done, later)
	if err != nil {
		t.Fatal(err)
	}
	pending, err := retail.DecodeSchedule(ctx, next.Checkpoint.raw, next.Digest, retail.ScheduleIdentity{GameID: id.GameID, PlayerID: id.PlayerID, RulesVersion: id.RulesVersion, Turn: id.Turn, RulesHash: id.RulesHash, AIHash: id.AIHash, Pass: later.EventSerial})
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

func TestNativeMoveBatchReplaysMixedSquadsAfterFailure(t *testing.T) {
	ctx := context.Background()
	id := retail.ScheduleIdentity{GameID: 1, PlayerID: "p", Turn: 1, RulesVersion: "v", RulesHash: strings.Repeat("a", 64), AIHash: strings.Repeat("b", 64), Pass: 1}
	ref := NativeSourceCallbackReference{Actor: "p", EventSerial: 1}
	var in retail.AllocationInput
	state := State{Tiles: []Tile{{ID: "origin"}, {ID: "step", X: 1}}}
	kinds := []string{"GOAL_SETTLE_LAND", "GOAL_EXPLORE", "GOAL_DEFEND"}
	classes := []retail.Class{retail.ClassSpecial, retail.ClassExplore, retail.ClassDefend}
	for i, k := range kinds {
		g := "g" + k
		a := "a" + k
		u := "u" + k
		in.Budgets = append(in.Budgets, rules.OriginalAIGoalElement{GoalID: k, MaxEval: 1})
		in.Goals = append(in.Goals, retail.AllocationGoal{ID: g, TypeID: k, Sequence: uint64(i + 1), TypeOrder: uint32(i), Priority: retail.Utility(100 - i), RequiredClass: classes[i], Needed: retail.Strength{Agents: 1}})
		in.Squads = append(in.Squads, retail.AllocationSquad{ID: a, Agents: []retail.AllocationAgent{{ID: a, Executable: true, Class: classes[i], Strength: retail.Strength{Agents: 1}}}})
		in.Bids = append(in.Bids, retail.AllocationBid{GoalID: g, AgentID: a, Value: retail.Utility(100 - i)})
		state.Armies = append(state.Armies, Army{ID: a, OwnerID: "p", UnitIDs: []string{u}})
		state.Units = append(state.Units, Unit{ID: u, ArmyID: a, TileID: "origin", OwnerID: "p"})
	}
	s, err := retail.NewSchedule(ctx, id, in)
	if err != nil {
		t.Fatal(err)
	}
	s, task, err := s.Next(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !nativeSourceMoveBatchEligible(s.Checkpoint(), nil) {
		t.Fatal("rejected mixed selected plans")
	}
	first, digest, err := retail.EncodeSchedule(s)
	if err != nil {
		t.Fatal(err)
	}
	p := NativeSourceMatchingPass{Callback: ref, Batch: &NativeSourceMoveBatch{First: first, Digest: digest}}
	state.AIControl = &AIControlState{}
	state.NativeSourceTurn = &NativeSourceTurnState{Generation: ref.FrameGeneration}
	p.Batch.WorkBase = &NativeSourceBatchWork{}
	w := &NativeSourceSchedulerWork{Matching: &p}
	var sequence uint64
	for i, k := range kinds {
		if task == nil || task.GoalID != "g"+k || task.AgentIDs[0] != "a"+k {
			t.Fatalf("expected %s: %+v", k, task)
		}
		o := NativeSourceMoveOffer{TaskID: task.ID, ArmyID: task.AgentIDs[0], UnitID: "u" + k, From: "origin"}
		moved := i != 1
		if moved {
			if sequence != 0 {
				o.ExpectedWorkHash = state.AIControl.Players[0].ContentHash
			}
			sequence++
			state.Units[i].TileID = "step"
			o.WorkHash = strings.Repeat(string(rune('a'+i)), 64)
			state.AIControl.Players = []AIPlayerWork{{PlayerID: "p", Sequence: sequence, ContentHash: o.WorkHash}}
			o.To = "step"
			o.CommandID = NativeSourceMatchingCommandID(task.ID, ref)
		}
		s, task, err = resolveNativeSourceBatchOffer(ctx, s, p.Batch.Offers, o)
		if err != nil {
			t.Fatal(err)
		}
		p.Batch.Offers = append(p.Batch.Offers, o)
		encoded, digest, err := retail.EncodeSchedule(s)
		p.Checkpoint, p.Digest = freezePassCheckpoint(encoded), digest
		if err != nil {
			t.Fatal(err)
		}
		if err := validateNativeSourceMoveBatch(state, w, &p, s.Checkpoint()); err != nil {
			t.Fatal(err)
		}
		if err := checkNativeSourceBatchExhaustion(&p, ref, s.Checkpoint()); (task == nil) != (err == nil) {
			t.Fatalf("callback closeout mismatch: pending=%v err=%v", task, err)
		}
		if task != nil && moved {
			state.Units[i].TileID = "origin"
			if err := validateNativeSourceMoveBatch(state, w, &p, s.Checkpoint()); err == nil {
				t.Fatal("accepted missing pending physical movement")
			}
			state.Units[i].TileID = "step"
			state.AIControl.Players[0].Sequence++
			if err := validateNativeSourceMoveBatch(state, w, &p, s.Checkpoint()); err == nil {
				t.Fatal("pending work sequence substitution accepted")
			}
			state.AIControl.Players[0].Sequence--
		}
	}
	if !s.Checkpoint().Done || len(s.Checkpoint().Allocation.Committed) != 2 {
		t.Fatal("mixed release lost separate commitments")
	}
	state.AIControl.Players[0].ContentHash = strings.Repeat("d", 64)
	if err := validateNativeSourceMoveBatch(state, w, &p, s.Checkpoint()); err == nil {
		t.Fatal("last body work could be rebound before callback returned")
	}
	state.AIControl.Players[0].ContentHash = p.Batch.Offers[2].WorkHash
	prior := p.Batch.Offers[0].WorkHash
	p.Batch.Offers[0].WorkHash = strings.Repeat("d", 64)
	if err := validateNativeSourceMoveBatch(state, w, &p, s.Checkpoint()); err == nil {
		t.Fatal("rewritten preceding work accepted")
	}
	p.Batch.Offers[0].WorkHash = prior
	p.Batch.Offers[2], p.Batch.Offers[0] = p.Batch.Offers[0], p.Batch.Offers[2]
	if err := validateNativeSourceMoveBatch(state, w, &p, s.Checkpoint()); err == nil {
		t.Fatal("reordered mixed receipts accepted")
	}
}

func TestNativeMoveBatchPartialForceFailureKeepsSpentArmy(t *testing.T) {
	ctx := context.Background()
	id := retail.ScheduleIdentity{GameID: 1, PlayerID: "p", Turn: 1, RulesVersion: "v", RulesHash: strings.Repeat("a", 64), AIHash: strings.Repeat("b", 64), Pass: 1}
	in := retail.AllocationInput{Budgets: []rules.OriginalAIGoalElement{{GoalID: "GOAL_DEFEND", MaxEval: 1}, {GoalID: "GOAL_EXPLORE", MaxEval: 1}}, Goals: []retail.AllocationGoal{{ID: "city", TypeID: "GOAL_DEFEND", Priority: 100, Sequence: 1, Needed: retail.Strength{Agents: 2, Defense: 2}, RequiredClass: retail.ClassDefend}, {ID: "frontier", TypeID: "GOAL_EXPLORE", Priority: 50, Sequence: 2, TypeOrder: 1, Needed: retail.Strength{Agents: 1}, RequiredClass: retail.ClassExplore}}, Bids: []retail.AllocationBid{{GoalID: "city", AgentID: "guard", Value: 100}, {GoalID: "city", AgentID: "scout", Value: 99}, {GoalID: "frontier", AgentID: "scout", Value: 50}}}
	for i, a := range []string{"guard", "scout"} {
		class := retail.ClassDefend
		if i == 1 {
			class |= retail.ClassExplore
		}
		in.Squads = append(in.Squads, retail.AllocationSquad{ID: a, Agents: []retail.AllocationAgent{{ID: a, Class: class, Executable: true, Strength: retail.Strength{Agents: 1, Defense: 1}}}})
	}
	s, err := retail.NewSchedule(ctx, id, in)
	if err != nil {
		t.Fatal(err)
	}
	one := in
	one.Goals = one.Goals[:1]
	one.Bids = one.Bids[:2]
	one.Budgets = one.Budgets[:1]
	single, err := retail.NewSchedule(ctx, id, one)
	if err != nil {
		t.Fatal(err)
	}
	single, _, err = single.Next(ctx)
	if err != nil || !nativeSourceMoveBatchEligible(single.Checkpoint(), nil) {
		t.Fatalf("heterogeneous multiple plans for one force not admitted: %v", err)
	}
	s, task, err := nextNativeSourceFieldTask(ctx, s)
	if err != nil || task == nil || len(task.AgentIDs) != 2 {
		t.Fatalf("expected full city force: %+v %v", task, err)
	}
	first := NativeSourceMoveOffer{TaskID: task.ID, ArmyID: "guard", To: "city"}
	s, _, err = resolveNativeSourceBatchOffer(ctx, s, nil, first)
	if err != nil {
		t.Fatal(err)
	}
	if s.Checkpoint().Pending == nil || s.Checkpoint().Pending.ID != task.ID {
		t.Fatal("premature force completion")
	}
	prefix := []NativeSourceMoveOffer{first}
	if _, _, err := resolveNativeSourceBatchOffer(ctx, s, prefix, first); err == nil {
		t.Fatal("replayed first army")
	}
	failed := NativeSourceMoveOffer{TaskID: task.ID + "-2", ArmyID: "scout"}
	deferred := failed
	deferred.DeferredGoal = "city"
	d, next, err := resolveNativeSourceBatchOffer(ctx, s, prefix, deferred)
	if err != nil || next == nil || next.GoalID != "frontier" || d.Checkpoint().Allocation.HighestUndercommitted != retail.BadUtility || d.Checkpoint().Input.Squads[0].Agents[0].Executable {
		t.Fatalf("child deferral fabricated demand, lost next task or spent army: %+v %v", next, err)
	}
	s, task, err = resolveNativeSourceBatchOffer(ctx, s, prefix, failed)
	if err != nil || task == nil || task.GoalID != "frontier" || task.AgentIDs[0] != "scout" {
		t.Fatalf("released wrong army: %+v %v", task, err)
	}
	if s.Checkpoint().Input.Squads[0].Agents[0].Executable {
		t.Fatal("rollback undid issued movement")
	}
}

func TestNativeMoveBatchLosesFormerCityWithoutIssuingMove(t *testing.T) {
	a := Army{ID: "army", OwnerID: "owner", UnitIDs: []string{"guard"}, NativeOrders: &NativeArmyOrders{Version: nativeArmyOrdersVersion, Empty: true}}
	u := Unit{ID: "guard", OwnerID: "owner", ArmyID: a.ID, TileID: "start", NativeMovement: &NativeUnitMovement{Version: NativeUnitMovementVersion, Current: 100}}
	g := NativeSourceGoal{Sequence: 1, TargetCityID: "lost", Evaluation: &NativeSourceGoalEvaluation{City: &NativeSourceCityEvaluation{}}}
	s := State{Armies: []Army{a}, Units: []Unit{u}}
	tsk := retail.ExecutionTask{ID: "next", GoalID: nativeSourceGoalAllocationID(g), AgentIDs: []string{a.ID}, CanExecute: true, Satisfied: true}
	o, task, err := nativeSourceBatchTask(context.Background(), s, u.OwnerID, []NativeSourceGoal{g}, &tsk, &rules.RuntimeRules{})
	if err != nil || task != nil || o.UnitID != u.ID {
		t.Fatal("lost city should release the offer, not block the pass", task, err)
	}
}

func TestNativeMoveBatchProposalBindsNextBody(t *testing.T) {
	ref := NativeSourceCallbackReference{Actor: "p", EventSerial: 9, FrameGeneration: 12}
	task := NativeSourceMatchingTask{TaskID: "task-2", UnitID: "guard", OrderID: "ORDER_MOVE", NextTileID: "city"}
	cmd := Command{ID: NativeSourceMatchingCommandID(task.TaskID, ref), ActorPlayerID: ref.Actor, Type: CommandMoveUnit, Payload: []byte(`{"path":["city"],"unit_id":"guard"}`)}
	if !nativeSourceBatchProposalMatches(&cmd, &task, &ref) {
		t.Fatal("ordinary next move rejected")
	}
	for _, change := range []func(*Command){func(c *Command) { c.Type = CommandPass }, func(c *Command) { c.ID = NativeSourceMatchingCommandID("task", ref) }, func(c *Command) { c.Payload = []byte(`{"path":["city"],"unit_id":"other"}`) }} {
		wrong := cmd
		change(&wrong)
		if nativeSourceBatchProposalMatches(&wrong, &task, &ref) {
			t.Fatal("rebound mixed command")
		}
	}
}

func TestNativeMoveBatchHiddenOccupantReleasesSelectedStep(t *testing.T) {
	state := task8State()
	state.Units[1].Effects = []Effect{{Kind: EffectStealth}}
	rt, err := runtimeRulesForState(state)
	if err != nil {
		t.Fatal(err)
	}
	ref := NativeSourceCallbackReference{Actor: "player-a", EventSerial: 1, Callback: NativeSourceCallbackMatchResources}
	ctx := context.Background()
	if MovementUnitVisible(state, ref.Actor, map[string]bool{"d": true}, state.Units[1]) {
		t.Fatal("fixture occupant disclosed")
	}
	id := retail.ScheduleIdentity{GameID: 1, PlayerID: ref.Actor, Turn: 1, RulesVersion: "v", RulesHash: strings.Repeat("a", 64), AIHash: strings.Repeat("b", 64), Pass: ref.EventSerial}
	var in retail.AllocationInput
	units := []string{"land", "land-2"}
	destinations := []string{"d", "b"}
	for i, kind := range []string{"GOAL_DEFEND", "GOAL_EXPLORE"} {
		a := "army-" + units[i]
		u, _ := unitByID(state, units[i])
		u.ArmyID = a
		u.MaxMovement, u.VisibilityRange = 4, 3
		state.Armies = append(state.Armies, Army{NativeBegin: &NativeArmyBeginFlags{}, ID: a, OwnerID: ref.Actor, UnitIDs: []string{u.ID}})
		in.Budgets = append(in.Budgets, rules.OriginalAIGoalElement{GoalID: kind, MaxEval: 1})
		in.Goals = append(in.Goals, retail.AllocationGoal{ID: kind, TypeID: kind, Sequence: uint64(i + 1), TypeOrder: uint32(i), Priority: retail.Utility(100 - i), RequiredClass: retail.ClassExplore, Needed: retail.Strength{Agents: 1}})
		in.Squads = append(in.Squads, retail.AllocationSquad{ID: a, Agents: []retail.AllocationAgent{{ID: a, Executable: true, Class: retail.ClassExplore, Strength: retail.Strength{Agents: 1}}}})
		in.Bids = append(in.Bids, retail.AllocationBid{GoalID: kind, AgentID: a, Value: 100})
	}
	sch, err := retail.NewSchedule(ctx, id, in)
	if err != nil {
		t.Fatal(err)
	}
	sch, pending, err := sch.Next(ctx)
	if err != nil {
		t.Fatal(err)
	}
	raw, digest, err := retail.EncodeSchedule(sch)
	if err != nil {
		t.Fatal(err)
	}
	p := &NativeSourceMatchingPass{Callback: ref, Batch: &NativeSourceMoveBatch{First: raw, Digest: digest, WorkBase: &NativeSourceBatchWork{}}}
	w := &NativeSourceSchedulerWork{Matching: p, Squads: in.Squads}
	state.AIControl = &AIControlState{Version: AIControllerVersion}
	state.NativeSourceTurn = &NativeSourceTurnState{Generation: ref.FrameGeneration}
	state.Players[1].Controller = ControllerAI
	for i, unit := range units {
		if pending == nil || pending.AgentIDs[0] != "army-"+unit {
			t.Fatalf("wrong task after resume: %+v", pending)
		}
		mover, _ := unitByID(state, unit)
		target, _ := tileByID(state, destinations[i])
		step, ready, err := nativeSourceObservedArmyApproach(ctx, state, state.Armies[i], *mover, target, rt)
		if err != nil || !ready || step.ID != target.ID {
			t.Fatalf("observer did not select step to %s: %+v, %v", target.ID, step, err)
		}
		task := NativeSourceMatchingTask{TaskID: pending.ID, OrderID: "ORDER_MOVE", UnitID: unit, NextTileID: step.ID}
		cmd := task8Command(t, CommandMoveUnit, map[string]any{"unit_id": task.UnitID, "path": []string{task.NextTileID}})
		cmd.ID = NativeSourceMatchingCommandID(task.TaskID, ref)
		head := nativeSourceBatchWork(state, ref.Actor)
		cmd.AI = &AIWorkTransition{ExpectedSequence: head.Sequence, ExpectedHash: head.Hash, Next: aiWork(t, ref.Actor, state.Phase.Turn, head.Sequence+1, unit)}
		if err := validateAIWorkTransition(state, cmd); err != nil {
			t.Fatal(err)
		}
		sources := fixtureSources()
		sources.context = ctx
		a := &NativeParticipantProgressAdmission{callbackBody: true, batchTask: &task, batchFrom: "a", origin: &nativeParticipantProgressOrigin{purpose: nativeParticipantExecute, scope: NativeParticipantProgressRequest{SourceCallback: &ref, Command: cmd}}}
		sources.nativeParticipantProgress = a
		if i == 0 {
			// A formerly empty step is not an order to assault a concealed city.
			cityOnly := state
			cityOnly.Units = []Unit{*mover}
			cityOnly.Cities = []City{{ID: "hidden", OwnerID: "foreign", TileID: step.ID}}
			blocked, err := nativeSourceBatchStepBlocked(cityOnly, cmd, a)
			if !blocked || err != nil {
				t.Fatal("concealed foreign city did not release selected step", err)
			}
		}
		event, _, _, err := applyValidatedMutation(&state, cmd, rt, sources)
		if err != nil {
			t.Fatal(err)
		}
		u, _ := unitByID(state, unit)
		o, err := nativeSourceBatchBodyOffer(a, *u, event, true)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 && (event != eventNativeBatchMoveFailed || u.TileID != "a" || u.Movement != 4 || o.To != "" || o.BlockedTo != "d") {
			t.Fatalf("blocked step recorded movement: %s %+v", event, o)
		}
		if i == 1 && (event != EventUnitMoved || u.TileID != "b" || o.To != "b" || o.BlockedTo != "") {
			t.Fatalf("second body did not move: %s %+v", event, o)
		}
		if err := reconcileNativeSourceBatchBody(&state, w, sch, o); err != nil {
			t.Fatal(err)
		}
		if state.Armies[i].NativeBegin.ExecutedThisTurn != (i == 1) || w.Squads[i].Agents[0].Executable != (i == 0) {
			t.Fatal("reconciliation spent the wrong squad")
		}
		attachAIWork(&state, cmd)
		if validateAIWorkTransition(state, cmd) == nil {
			t.Fatal("stale attempt remained admissible")
		}
		sch, err = retail.DecodeSchedule(ctx, p.Checkpoint.raw, p.Digest, id)
		if err != nil {
			t.Fatal(err)
		}
		if err := validateNativeSourceMoveBatch(state, w, p, sch.Checkpoint()); err != nil {
			t.Fatal(err)
		}
		pending = sch.Checkpoint().Pending
	}
	if pending != nil || !sch.Checkpoint().Done || w.CommittedAgents != 1 {
		t.Fatal("second body failed to exhaust pass with only its own commitment")
	}
	p.Batch.Offers[0].WorkHash = strings.Repeat("e", 64)
	if err := validateNativeSourceMoveBatch(state, w, p, sch.Checkpoint()); err == nil {
		t.Fatal("failed attempt escaped work chain")
	}
}
