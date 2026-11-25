package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/goalpolicy"
)

const eventNativeFoundingTaskQueued = "native.founding-task-queued"

// A two-intent MatchResources callback suspends AFTER queuing the first
// authenticated FoundCity order but BEFORE returning from the callback. Its
// children cannot run until the independently accepted move closes the
// traversal. No city, movement, or physical-body success is recorded here.
type NativeSourcePairedMatch struct {
	FirstCheckpoint []byte `json:"first_checkpoint"`
	FirstDigest     string `json:"first_digest"`
	Revision        int64  `json:"revision"`
	Sequence        int64  `json:"sequence"`
	WorkSequence    uint64 `json:"work_sequence"`
	WorkHash        string `json:"work_hash"`
}

func (p *NativeSourcePairedMatch) UnmarshalJSON(raw []byte) error {
	type plain NativeSourcePairedMatch
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeSourcePairedMatch(next)
	return nil
}

func cloneNativeSourcePairedMatch(p *NativeSourcePairedMatch) *NativeSourcePairedMatch {
	if p == nil {
		return nil
	}
	next := *p
	next.FirstCheckpoint = bytes.Clone(p.FirstCheckpoint)
	return &next
}

func nativeSourceScheduleGoal(cp retail.ScheduleCheckpoint, id string, types ...string) bool {
	for _, goal := range cp.Input.Goals {
		if goal.ID == id {
			return slices.Contains(types, goal.TypeID)
		}
	}
	return false
}

// Replay only real source outcomes: the queued founding is IN_PROGRESS and
// disables its own agent; any intervening plans must return ALREADY_MOVED. The
// next executable task must move a distinct free squad toward an observed objective.
func nativeSourcePairedPending(ctx context.Context, first *retail.Schedule, taskID, armyID string) (*retail.Schedule, error) {
	cp := first.Checkpoint()
	task := cp.Pending
	if cp.Done || cp.Serial != 1 || task == nil || task.ID != taskID || !task.CanExecute || !task.Satisfied || task.Complete || len(task.AgentIDs) != 1 || task.AgentIDs[0] != armyID || len(cp.Input.Squads) != 2 || len(cp.Allocation.Committed) != 1 || !nativeSourceScheduleGoal(cp, task.GoalID, "GOAL_SETTLE_LAND") {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	next, err := first.Resolve(ctx, retail.ExecutionOutcome{TaskID: task.ID, Status: retail.TaskInProgress, Agents: []retail.AgentExecution{{AgentID: armyID, Executable: false}}})
	if err != nil {
		return nil, err
	}
	for range len(cp.Allocation.Plans) {
		next, task, err = next.Next(ctx)
		if err != nil {
			return nil, err
		}
		if task == nil || task.Complete {
			break
		}
		if task.CanExecute {
			pending := next.Checkpoint()
			if !task.Satisfied || len(task.AgentIDs) != 1 || task.AgentIDs[0] == armyID || len(pending.Allocation.Committed) != 2 || !nativeSourceScheduleGoal(pending, task.GoalID, "GOAL_GOODY_HUT", "GOAL_EXPLORE") {
				break
			}
			return next, nil
		}
		next, err = next.Resolve(ctx, retail.ExecutionOutcome{TaskID: task.ID, Status: retail.TaskAlreadyMoved})
		if err != nil {
			return nil, err
		}
	}
	return nil, ErrNativeSourceTurnCallbacksUnavailable
}

func (s *nativeSourceResolutionSession) stageNativeSourcePairedMatch(ref NativeSourceCallbackReference, w *NativeSourceSchedulerWork, goals []NativeSourceGoal, first *retail.Schedule, pendingQueue int) error {
	p := w.Matching
	if p == nil || p.Founding == nil || p.Founding.CommandID != NativeSourceMatchingCommandID(p.Founding.TaskID, ref) || p.Paired != nil || p.RuinFollowup != nil || p.SelectionBounds != nil || pendingQueue != 0 || ref.MatchCycle != 0 || s.command == nil || s.command.AI == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	pending, err := nativeSourcePairedPending(s.ctx, first, p.Founding.TaskID, p.Founding.ArmyID)
	if err != nil {
		return err
	}
	cp := pending.Checkpoint()
	selected := retail.BadUtility
	for _, plan := range cp.Allocation.Plans {
		if plan.GoalID == cp.Pending.GoalID && plan.SquadID == cp.Pending.SquadID {
			selected = plan.Utility
			break
		}
	}
	program, err := s.runtime.NativeController.Program()
	if err != nil {
		return err
	}
	cursor, err := nativeParticipantCursorFor(*s.state, s.actor, s.runtime)
	if err != nil || cursor == nil {
		return ErrNativeSourceFrameUnavailable
	}
	_, strategy, err := program.AdvanceRetainedStrategy(cursor.CurrentStrategy, nil)
	if err != nil {
		return err
	}
	policies, err := goalpolicy.CompileOriginalGoalPolicies(s.ctx, program, goalpolicy.OrderPin{ContentHash: s.state.Rules.ContentHash, OrderSchemaVersion: s.runtime.OrderSchemaVersion, OrderSourceSHA256: s.runtime.OrderSourceSHA256, Orders: s.runtime.Orders})
	if err != nil {
		return err
	}
	for _, g := range goals {
		if nativeSourceUnrankedGoal(g) {
			d, known := policies.Goal(g.TypeID)
			if !known {
				return ErrNativeSourceFrameUnavailable
			}
			below, err := nativeSourceUnknownGoalBelow(g, selected, d, strategy, s.state.Topology.Width, s.state.Topology.Height)
			if err != nil || !below {
				return ErrNativeSourceTurnCallbacksUnavailable
			}
		}
	}
	raw, digest, err := retail.EncodeSchedule(first)
	if err != nil {
		return err
	}
	p.Paired = &NativeSourcePairedMatch{FirstCheckpoint: raw, FirstDigest: digest, Revision: s.state.Revision + 1, Sequence: s.state.EventSequence + 1, WorkSequence: s.command.AI.Next.Sequence, WorkHash: s.command.AI.Next.ContentHash}
	if err := installNativeSourceMatchingNoActionResult(w, first.Checkpoint(), pending, nil); err != nil {
		return err
	}
	markNativeSourceSquadExecuted(w, p.Founding.ArmyID)
	return nil
}

func markNativeSourceSquadExecuted(w *NativeSourceSchedulerWork, armyID string) {
	for i := range w.Squads {
		for j := range w.Squads[i].Agents {
			if w.Squads[i].Agents[j].ID == armyID {
				w.Squads[i].Agents[j].Executable = false
			}
		}
	}
}

func nativeSourcePairedPendingAt(w *NativeSourceSchedulerWork, ref NativeSourceCallbackReference) bool {
	return w != nil && w.Matching != nil && w.Matching.Paired != nil && w.Matching.Move == nil && w.Matching.Callback == ref
}

func validateNativeSourcePairedMatch(state State, actor string, work *NativeSourceSchedulerWork, pass *NativeSourceMatchingPass, cp retail.ScheduleCheckpoint) error {
	p, founding := pass.Paired, pass.Founding
	if p == nil || founding == nil || pass.Human || pass.ClearOnly != nil || pass.RuinFollowup != nil || pass.SelectionBounds != nil || pass.NoActionTail != nil || pass.Completion != nil || pass.Callback.MatchCycle != 0 || p.Revision <= 0 || p.Sequence <= 0 || p.WorkSequence == 0 || !aiHashValid(p.WorkHash) || founding.CommandID != NativeSourceMatchingCommandID(founding.TaskID, pass.Callback) {
		return ErrNativeSourceFrameUnavailable
	}
	if err := validateNativeSourceMatchedFoundingOrders(state, actor, pass); err != nil {
		return err
	}
	ctx := context.Background()
	first, err := retail.DecodeSchedule(ctx, p.FirstCheckpoint, p.FirstDigest, cp.Identity)
	if err != nil {
		return err
	}
	second, err := nativeSourcePairedPending(ctx, first, founding.TaskID, founding.ArmyID)
	if err != nil {
		return err
	}
	secondBytes, secondDigest, err := retail.EncodeSchedule(second)
	if err != nil {
		return err
	}
	if pass.Move != nil {
		if !bytes.Equal(secondBytes, pass.Move.BeforeCheckpoint) || secondDigest != pass.Move.BeforeDigest || pass.Move.OrderSerial != founding.ClearSerial+1 || pass.Move.CommandID != NativeSourceMatchingCommandID(pass.Move.TaskID, pass.Callback) || p.Revision > state.Revision || p.Sequence > state.EventSequence {
			return ErrNativeSourceFrameUnavailable
		}
		return validateNativeSourceMatchedMoveRecord(state, actor, pass, cp)
	}
	if pass != work.Matching || founding.ClearConsumed || founding.OrderConsumed || !bytes.Equal(secondBytes, pass.Checkpoint) || secondDigest != pass.Digest || p.Revision != state.Revision || p.Sequence != state.EventSequence {
		return ErrNativeSourceFrameUnavailable
	}
	ref := pass.Callback
	h := state.NativeSourceTurn
	e := h.Events.Current
	if h.Stage != NativeSourceStageCallback || h.Actor != actor || h.Events.SelectedActor != actor || h.Events.Pause != "" || e == nil || e.Actor != actor || e.Kind != ref.EventKind || e.Callback != ref.Callback || e.CallbackOrdinal != ref.CallbackOrdinal || e.Serial != ref.EventSerial || e.MatchCycle != ref.MatchCycle || e.CallbackFrameGeneration != ref.FrameGeneration || h.Generation != ref.FrameGeneration || h.EnteredRevision != p.Revision-1 || h.EnteredSequence != p.Sequence-1 || e.Turn != ref.FrameTurn || e.PlayerRound != ref.PlayerRound {
		return ErrNativeSourceFrameUnavailable
	}
	q := state.NativeSourceTurn.Events.Queue
	if len(q) != 2 || q[0].Kind != NativeSourceEventClearOrders || q[0].Serial != founding.ClearSerial || q[1].Kind != NativeSourceEventSettleOrder || q[1].Serial != founding.OrderSerial || state.NativeSourceTurn.Events.NextSerial != founding.ClearSerial+1 {
		return ErrNativeSourceFrameUnavailable
	}
	for _, e := range q {
		if e.Actor != actor || e.SubjectID != founding.ArmyID || e.Turn != ref.FrameTurn || e.PlayerRound != ref.PlayerRound {
			return ErrNativeSourceFrameUnavailable
		}
	}
	army, ok := armyByID(&state, founding.ArmyID)
	if !ok || army.OwnerID != actor || !nativeArmyOrdersKnownEmpty(*army) || len(army.UnitIDs) != 1 || army.UnitIDs[0] != founding.Payload.UnitID {
		return ErrNativeSourceFrameUnavailable
	}
	unit, ok := unitByID(state, founding.Payload.UnitID)
	if !ok || unit.ArmyID != army.ID || unit.OwnerID != actor {
		return ErrNativeSourceFrameUnavailable
	}
	if _, exists := cityByID(state, founding.Payload.CityID); exists {
		return ErrNativeSourceFrameUnavailable
	}
	for _, w := range state.AIControl.Players {
		if w.PlayerID == actor && w.Sequence == p.WorkSequence && w.ContentHash == p.WorkHash {
			return nil
		}
	}
	return ErrNativeSourceFrameUnavailable
}

func (s *nativeSourceResolutionSession) matchedFoundingCommandID() string {
	if s.pairedFounding != "" && s.matchedMove != nil && s.command != nil && s.command.Type == CommandMoveUnit {
		return s.pairedFounding
	}
	if s.matchedBody != nil && s.command != nil && s.command.Type == CommandFoundCity {
		return s.command.ID
	}
	return ""
}

func nativeSourceQueuedFounding(state State, command Command) bool {
	p, _ := nativeSourceCurrentPairedMatch(state, command.ActorPlayerID)
	return p != nil && p.Move == nil && p.Founding != nil && p.Founding.CommandID == command.ID && p.Paired.Revision == state.Revision+1 && p.Paired.Sequence == state.EventSequence+1
}

func nativeSourceCurrentPairedMatch(state State, actor string) (*NativeSourceMatchingPass, *NativeSourceSchedulerWork) {
	player, known := playerByIDValue(state, actor)
	if !known || player.NativeIndex == nil || state.NativeSourceTurn == nil || state.NativeSourceTurn.Scheduler == nil {
		return nil, nil
	}
	slots := state.NativeSourceTurn.Scheduler.Slots
	if *player.NativeIndex < 0 || *player.NativeIndex >= len(slots) {
		return nil, nil
	}
	w := slots[*player.NativeIndex].Work
	if w != nil && w.Matching != nil && w.Matching.Paired != nil {
		return w.Matching, w
	}
	return nil, w
}

func nativeSourcePairedFoundingOutcome(state State, admitted *NativeParticipantProgressAdmission) (Command, error) {
	if admitted == nil || admitted.origin == nil || admitted.origin.scope.SourceCallback == nil || admitted.origin.scope.Command.Type != CommandMoveUnit || admitted.origin.scope.SourceCallback.Callback != NativeSourceCallbackMatchResources {
		return Command{}, nil
	}
	p := nativeSourcePairedMovePass(state, admitted.origin.scope)
	if p == nil {
		return Command{}, nil
	}
	f := state.NativeSourceTurn.Events.Founding
	if p.Founding == nil || !p.Move.Complete || f == nil || !f.Killed || f.Created == nil || f.CommandID != p.Founding.CommandID || f.Payload != p.Founding.Payload {
		return Command{}, ErrNativeSourceFrameUnavailable
	}
	raw, err := json.Marshal(f.Payload)
	return Command{ID: f.CommandID, ActorPlayerID: f.Actor, Type: CommandFoundCity, Payload: raw}, err
}

func nativeSourcePairedMovePass(state State, scope NativeParticipantProgressRequest) *NativeSourceMatchingPass {
	_, w := nativeSourceCurrentPairedMatch(state, scope.Cursor.PlayerID)
	if w == nil || scope.SourceCallback == nil {
		return nil
	}
	matches := func(p *NativeSourceMatchingPass) bool {
		return p != nil && p.Paired != nil && p.Callback == *scope.SourceCallback && p.Move != nil && p.Move.CommandID == scope.Command.ID
	}
	if matches(w.Matching) {
		return w.Matching
	}
	for _, p := range w.MatchingHistory {
		if matches(p) {
			return p
		}
	}
	return nil
}

// Record each ordinary body's own actual physical interval. Neither observer
// receipt is emitted by the first command's queued-only transaction.
type nativeSourcePairedPhysical struct {
	founding, move *aiPhysicalBodyRecorder
	command        Command
	cityStart      int
}

func (p *nativeSourcePairedPhysical) beginFounding(s *nativeSourceResolutionSession) error {
	current, _ := nativeSourceCurrentPairedMatch(*s.state, s.actor)
	trace := s.state.AIObservationTrace
	if current == nil || current.Founding == nil || current.Move == nil || s.matchedFoundingCommandID() != current.Founding.CommandID || p.command.ID != "" || trace == nil {
		return ErrNativeSourceFrameUnavailable
	}
	f := current.Founding
	raw, err := json.Marshal(f.Payload)
	if err != nil {
		return err
	}
	p.command = Command{ID: f.CommandID, ActorPlayerID: s.actor, Type: CommandFoundCity, Payload: raw}
	p.cityStart, p.move = len(trace.cities), trace.physicalRecorder
	trace.physicalRecorder = nil
	trace.nativeArmyCommandID = p.command.ID
	p.founding = beginAIPhysicalBody(s.state, p.command, s.runtime)
	return nil
}

func (p *nativeSourcePairedPhysical) finishFounding(s *nativeSourceResolutionSession) error {
	f := s.state.NativeSourceTurn.Events.Founding
	if p.command.ID == "" || f == nil || f.CommandID != p.command.ID || !f.Killed || f.Created == nil || s.state.AIObservationTrace == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if err := annotateActualAIFounding(s.state, p.command, f.Payload, s.runtime, p.cityStart); err != nil {
		return err
	}
	if err := finishAIPhysicalBody(s.state, p.founding, "city.founded", nil); err != nil {
		return err
	}
	s.state.AIObservationTrace.nativeArmyCommandID = s.command.ID
	if p.move != nil {
		actual := beginAIPhysicalBody(s.state, *s.command, s.runtime)
		if actual == nil {
			return ErrNativeSourceFrameUnavailable
		}
		// Maintain the outer ordinary command recorder's scope while replacing
		// its before-facts with the state just after the prior actual body.
		actual.scope = p.move.scope
	}
	return nil
}
