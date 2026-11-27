package engine

import (
	"bytes"
	"context"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/replaycache"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const (
	NativeSourceEventMoveOrder          NativeSourceEventKind    = "move-order"
	NativeSourceEventMoveArmy           NativeSourceEventKind    = "move-army"
	NativeSourceEventMoveUnits          NativeSourceEventKind    = "move-units"
	NativeSourceCallbackMoveOrder       NativeSourceCallbackKind = "move-order"
	NativeSourceCallbackMoveArmy        NativeSourceCallbackKind = "move-army"
	NativeSourceCallbackMoveUnits       NativeSourceCallbackKind = "move-units"
	NativeSourceCallbackCheckMoveOrders NativeSourceCallbackKind = "check-move-orders"
)

type NativeSourceMatchedMove struct {
	BeforeCheckpoint passCheckpoint                  `json:"before_checkpoint"`
	BeforeDigest     string                          `json:"before_digest"`
	TaskID           string                          `json:"task_id"`
	CommandID        string                          `json:"command_id"`
	ArmyID           string                          `json:"army_id"`
	UnitID           string                          `json:"unit_id"`
	FromTileID       string                          `json:"from_tile_id"`
	ToTileID         string                          `json:"to_tile_id"`
	OrderSerial      uint64                          `json:"order_serial"`
	ArmySerial       uint64                          `json:"army_serial"`
	UnitsSerial      uint64                          `json:"units_serial"`
	Steps            []NativeSourceCallbackReference `json:"steps"`
	Complete         bool                            `json:"complete"`
}

func (p *NativeSourceMatchedMove) UnmarshalJSON(raw []byte) error {
	var next NativeSourceMatchedMove
	var before []byte
	if err := decodePhysicalOrderObject(raw, map[string]any{"before_checkpoint": &before, "before_digest": &next.BeforeDigest, "task_id": &next.TaskID, "command_id": &next.CommandID, "army_id": &next.ArmyID, "unit_id": &next.UnitID, "from_tile_id": &next.FromTileID, "to_tile_id": &next.ToTileID, "order_serial": &next.OrderSerial, "army_serial": &next.ArmySerial, "units_serial": &next.UnitsSerial, "steps": &next.Steps, "complete": &next.Complete}); err != nil {
		return err
	}
	next.BeforeCheckpoint = freezePassCheckpoint(before)
	*p = next
	return nil
}
func cloneNativeSourceMatchedMove(p *NativeSourceMatchedMove) *NativeSourceMatchedMove {
	if p == nil {
		return nil
	}
	next := *p
	next.Steps = append([]NativeSourceCallbackReference{}, p.Steps...)
	return &next
}

// Request-private continuation. Neither a task nor its serialized audit can
// recreate the accepted command, original-work CAS or live processing session.
type nativeSourceMatchedMoveBody struct {
	ref              NativeSourceCallbackReference
	taskID           string
	unitID, toTileID string
}

func nativeSourceMatchedMoveAdmission(state State, command Command, sources Sources) (*NativeSourceMatchingTask, error) {
	a := sources.nativeParticipantProgress
	if command.Type != CommandMoveUnit || a == nil || !a.callbackBody || a.origin == nil || a.origin.scope.SourceCallback == nil || a.origin.scope.SourceCallback.Callback != NativeSourceCallbackMatchResources {
		return nil, nil
	}
	if a.disposition != NativeParticipantPolicyProposeBody || a.origin.purpose != nativeParticipantExecute || a.proposal == nil || !reflect.DeepEqual(*a.proposal, command) || sources.nativeSourceSession == nil || sources.nativeSourceSession.command == nil || sources.nativeSourceSession.command.ID != command.ID {
		return nil, ErrNativeSourceFrameUnavailable
	}
	task, err := currentNativeSourceMatchingTask(state, command.ActorPlayerID, a.origin.scope.SourceCallback)
	if err != nil {
		return nil, err
	}
	var p moveUnitPayload
	if err = decodePayload(command.Payload, &p); err != nil {
		return nil, err
	}
	if task == nil || task.OrderID != "ORDER_MOVE" || task.UnitID != p.UnitID || len(p.Path) != 1 || p.Path[0] != task.NextTileID || p.TargetX != nil || p.TargetY != nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	return task, nil
}
func applyNativeSourceMatchedMove(state *State, command Command, r *rules.RuntimeRules, sources Sources) error {
	task, err := nativeSourceMatchedMoveAdmission(*state, command, sources)
	if err != nil {
		return err
	}
	if task == nil {
		return ErrNativeSourceFrameUnavailable
	}
	bound := *sources.nativeSourceSession
	bound.state, bound.runtime, bound.sources = state, r, sources
	bound.matchedMove = &nativeSourceMatchedMoveBody{ref: *sources.nativeParticipantProgress.origin.scope.SourceCallback, taskID: task.TaskID, unitID: task.UnitID, toTileID: task.NextTileID}
	if p, w := nativeSourceCurrentPairedMatch(*state, bound.actor); p != nil && nativeSourcePairedPendingAt(w, bound.matchedMove.ref) {
		if err := validateNativeSourceMatchingWork(*state, bound.actor, w, r); err != nil {
			return err
		}
		bound.pairedFounding = p.Founding.CommandID
	}
	admitted, err := bound.runInline()
	if err != nil {
		return err
	}
	if admitted != nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	return finishNativeSourceMatchedMoveBody(*state, sources.nativeParticipantProgress)
}
func (s *nativeSourceResolutionSession) runNativeSourceMatchedMoveTask(successor *ownedSchedulerHead) error {
	if !s.processing || s.matchedMove == nil || s.command == nil {
		return ErrNativeSourceFrameUnavailable
	}
	ref, err := CurrentNativeSourceCallbackReference(*s.state, s.actor, NativeSourceCallbackMatchResources)
	if err != nil {
		return err
	}
	if ref != s.matchedMove.ref {
		return ErrNativeSourceFrameUnavailable
	}
	trial, unchanged, err := s.actorCallbackTrial(0)
	if err != nil {
		return err
	}
	player, _ := playerByIDValue(*trial.state, s.actor)
	codec := trial.state.NativeSourceTurn.Scheduler
	slot := codec.Slots[*player.NativeIndex]
	w := slot.Work
	if w == nil || w.Matching == nil || w.Matching.Callback != ref || w.Matching.Move != nil {
		return ErrNativeSourceFrameUnavailable
	}
	id, err := newNativeSchedulerReferenceValidator(*trial.state, s.actor, trial.runtime).matchingScheduleIdentity(w.Matching)
	if err != nil {
		return err
	}
	before, err := openMatchingResult(trial.ctx, w.Matching.Checkpoint, w.Matching.Digest, id)
	if err != nil {
		return err
	}
	schedule := before.schedule
	task := schedule.Checkpoint().Pending
	if task == nil || task.ID != s.matchedMove.taskID || !nativeSourceTaskCanAct(task) || len(task.AgentIDs) != 1 {
		return ErrNativeSourceFrameUnavailable
	}
	unit, alive := unitByID(*trial.state, s.matchedMove.unitID)
	if !alive || unit.ArmyID != task.AgentIDs[0] || unit.OwnerID != s.actor {
		return ErrNativeSourceFrameUnavailable
	}
	for _, event := range []string{"MoveOrder", "MoveArmy", "MoveUnits"} {
		if !nativeSourceScriptsExcludeEvent(s.runtime, event) {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	w.Matching.Move = &NativeSourceMatchedMove{BeforeCheckpoint: before.checkpoint, BeforeDigest: before.digest, TaskID: task.ID, CommandID: s.command.ID, ArmyID: unit.ArmyID, UnitID: unit.ID, FromTileID: unit.TileID, ToTileID: s.matchedMove.toTileID, OrderSerial: trial.state.NativeSourceTurn.Events.NextSerial, Steps: []NativeSourceCallbackReference{}}
	// CTPAgent::Follow_Path queues the real MoveOrder at GLOBAL TAIL, marks
	// the agent nonexecutable, and returns IN_PROGRESS before any move executes.
	beforeResolve := schedule.Checkpoint()
	schedule, witness, err := resolveNativeSourceMatchedMoveTail(trial.ctx, schedule, ref, slot.Goals, trial.state.NativeSourceTurn.Events.NextSerial+1)
	if err != nil {
		return err
	}
	if err := nativeSourceCheckMovedExplorationGoal(*trial.state, s.actor, slot.Goals, schedule.Checkpoint(), s.matchedMove.toTileID); err != nil {
		return err
	}
	if w.Matching.Paired != nil && (s.pairedFounding != w.Matching.Founding.CommandID || witness != nil || !schedule.Checkpoint().Done) {
		return ErrNativeSourceFrameUnavailable
	}
	if err := installNativeSourceMatchingNoActionResult(w, beforeResolve, schedule, witness); err != nil {
		return err
	}
	markNativeSourceSquadExecuted(w, unit.ArmyID)
	if err = trial.insertPrivateEvent(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventMoveOrder, Actor: s.actor, SubjectID: unit.ArmyID}); err != nil {
		return err
	}
	cycles, err := nativeSourceMatchingCycles(s.runtime)
	if err != nil {
		return err
	}
	if ref.MatchCycle+1 >= cycles {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	// The preceding insertion already installed the scheduler writer image.
	writer := privateEventWriterTurn
	if successor != nil {
		writer = clonePrivateWriterSuccessor
	}
	if err = trial.insertBatchWithClone(nativeSourceTail, []NativeSourceEvent{{Kind: NativeSourceEventProcessMatches, Actor: s.actor, MatchCycle: ref.MatchCycle + 1}}, writer); err != nil {
		return err
	}
	if err = trial.finishPrivateInsertedEvent(); err != nil {
		return err
	}
	if err = unchanged(); err != nil {
		return err
	}
	if successor != nil {
		*successor = ownedSchedulerHead{turn: trial.state.NativeSourceTurn, kind: NativeSourceEventMoveOrder, moveCodec: codec}
	}
	*s.state = *trial.state
	return nil
}
func nativeSourceMoveRecord(state *State, actor string) (*NativeSourceMatchedMove, error) {
	p, known := playerByIDValue(*state, actor)
	if !known || p.NativeIndex == nil || state.NativeSourceTurn == nil || state.NativeSourceTurn.Scheduler == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	w := state.NativeSourceTurn.Scheduler.Slots[*p.NativeIndex].Work
	if w == nil || w.Matching == nil || w.Matching.Move == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	return w.Matching.Move, nil
}
func (s *nativeSourceResolutionSession) nativeSourceMoveEventInputs(event NativeSourceEvent) error {
	if s != nil && s.refuelMove.ref.Callback != "" {
		return s.nativeSourceRefuelMoveEventInputs(event)
	}
	if s == nil || s.matchedMove == nil || s.command == nil || s.command.Type != CommandMoveUnit || event.Actor != s.actor || event.Kind == NativeSourceEventFinishMove {
		return ErrNativeSourceFrameUnavailable
	}
	p, err := nativeSourceMoveRecord(s.state, s.actor)
	if err != nil {
		return err
	}
	if p.CommandID != s.command.ID || p.TaskID != s.matchedMove.taskID || p.UnitID != s.matchedMove.unitID || p.ToTileID != s.matchedMove.toTileID || p.ArmyID != event.SubjectID || p.Complete {
		return ErrNativeSourceFrameUnavailable
	}
	expected := p.OrderSerial
	if event.Kind == NativeSourceEventMoveArmy {
		expected = p.ArmySerial
	}
	if event.Kind == NativeSourceEventMoveUnits {
		expected = p.UnitsSerial
	}
	if expected == 0 || event.Serial != expected {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}
func (s *nativeSourceResolutionSession) runNativeSourceMoveEvent() error {
	if s.refuelMove.ref.Callback != "" {
		return s.runNativeSourceRefuelMoveEvent()
	}
	fork := s.ownedCallbackTrial
	if s.state != nil && s.state.NativeSourceTurn != nil && s.state.NativeSourceTurn.Events != nil && s.state.NativeSourceTurn.Events.Current != nil && s.state.NativeSourceTurn.Events.Current.Callback == NativeSourceCallbackCheckMoveOrders {
		fork = func() (*nativeSourceResolutionSession, func() error, error) { return s.actorCallbackTrial(actorArmies) }
	}
	trial, unchanged, err := fork()
	if err != nil {
		return err
	}
	if err = trial.applyMatchedMoveEvent(); err != nil {
		return err
	}
	if err = unchanged(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}

// Work only on the owned trial. MoveOrder and MoveArmy write the move receipt
// and enqueue the next event; the physical MoveUnits callback is separate.
func (trial *nativeSourceResolutionSession) applyMatchedMoveEvent() error {
	return trial.applyMatchedMoveEventWithWriter(privateEventWriterTurn)
}

func (trial *nativeSourceResolutionSession) applyMatchedMoveEventWithWriter(writer func(*NativeSourceTurnState) *NativeSourceTurnState) error {
	if !trial.processing || trial.state.NativeSourceTurn.Events.Current == nil {
		return ErrNativeSourceFrameUnavailable
	}
	event := *trial.state.NativeSourceTurn.Events.Current
	if err := trial.nativeSourceMoveEventInputs(event); err != nil {
		return err
	}
	ref, err := CurrentNativeSourceCallbackReference(*trial.state, trial.actor, event.Callback)
	if err != nil {
		return err
	}
	p, err := nativeSourceMoveRecord(trial.state, trial.actor)
	if err != nil {
		return err
	}
	army, alive := armyByID(trial.state, p.ArmyID)
	if !alive || len(army.UnitIDs) != 1 || army.UnitIDs[0] != p.UnitID || army.NativeBegin == nil {
		return ErrNativeSourceFrameUnavailable
	}
	finish := true
	switch event.Callback {
	case NativeSourceCallbackMoveOrder:
		if len(p.Steps) != 0 || !nativeArmyOrdersKnownEmpty(*army) {
			return ErrNativeSourceFrameUnavailable
		}
		army.NativeOrders = nil
		army.NativeBegin.ExecutedThisTurn = true
		p.Steps = append(p.Steps, ref)
		p.ArmySerial = trial.state.NativeSourceTurn.Events.NextSerial
		err = trial.insertPrivateEvent(nativeSourceAfterCurrent, NativeSourceEvent{Kind: NativeSourceEventMoveArmy, Actor: trial.actor, SubjectID: p.ArmyID})
	case NativeSourceCallbackMoveArmy:
		if len(p.Steps) != 1 {
			return ErrNativeSourceFrameUnavailable
		}
		unit, alive := unitByID(*trial.state, p.UnitID)
		from, fromKnown := tileByID(*trial.state, p.FromTileID)
		to, toKnown := tileByID(*trial.state, p.ToTileID)
		if !alive || unit.TileID != p.FromTileID || !fromKnown || !toKnown || !trial.state.adjacent(from, to) {
			return ErrNativeSourceFrameUnavailable
		}
		p.Steps = append(p.Steps, ref)
		p.UnitsSerial = trial.state.NativeSourceTurn.Events.NextSerial
		err = trial.insertBatchWithClone(nativeSourceAfterCurrent, []NativeSourceEvent{{Kind: NativeSourceEventMoveUnits, Actor: trial.actor, SubjectID: p.ArmyID}}, writer)
	case NativeSourceCallbackMoveUnits:
		if len(p.Steps) != 2 {
			return ErrNativeSourceFrameUnavailable
		}
		unitID, toID := p.UnitID, p.ToTileID
		p.Steps = append(p.Steps, ref)
		trial.ruinMove = ref
		err = moveUnitWithNativeFuelExecution(trial.ctx, trial.state, trial.actor, moveUnitPayload{UnitID: unitID, Path: []string{toID}}, trial.runtime, trial.runtime.NativeNuclearAttack, trial)
		trial.ruinMove = NativeSourceCallbackReference{}
		if err != nil {
			return err
		}
		err = enterNativeSourceCallback(trial.state, NativeSourceCallbackCheckMoveOrders)
		finish = false
	case NativeSourceCallbackCheckMoveOrders:
		if len(p.Steps) != 3 {
			return ErrNativeSourceFrameUnavailable
		}
		unit, alive := unitByID(*trial.state, p.UnitID)
		if !alive || unit.TileID != p.ToTileID {
			return ErrNativeSourceFrameUnavailable
		}
		army.NativeOrders = &NativeArmyOrders{Version: nativeArmyOrdersVersion, Empty: true}
		p.Steps = append(p.Steps, ref)
		p.Complete = true
	default:
		return ErrNativeSourceFrameUnavailable
	}
	if err != nil {
		return err
	}
	if !finish {
		return nil
	}
	if event.Callback == NativeSourceCallbackMoveOrder || event.Callback == NativeSourceCallbackMoveArmy {
		return trial.finishPrivateInsertedEvent()
	}
	return trial.finishOwnedEvent()
}

const maxMoveReplayCheckpointBytes = 256 << 10

// Two moves per empire can be live in the same historical sweep (13 at
// rev97). Bound both sides of each large transition: 16 exact predecessors
// and their canonical results, each at most maxMoveReplayCheckpointBytes.
var singletonMoveTransitions = replaycache.NewTiered[verifiedSingletonMove](16, maxMoveReplayCheckpointBytes)

type encodedTransitionCheckpoint struct{ raw, digest string }

func (e encodedTransitionCheckpoint) matches(raw []byte, digest string) bool {
	return e.digest == digest && e.raw == string(raw)
}

func validateNativeSourceMatchedMoveRecord(state State, actor string, pass *NativeSourceMatchingPass, cp retail.ScheduleCheckpoint) error {
	p := pass.Move
	if p == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if p.TaskID == "" || !physicalBodyToken(p.CommandID) || !physicalBodyToken(p.ArmyID) || !physicalBodyToken(p.UnitID) || !physicalBodyToken(p.FromTileID) || !physicalBodyToken(p.ToTileID) || p.FromTileID == p.ToTileID || p.OrderSerial <= pass.Callback.EventSerial || p.OrderSerial >= state.NativeSourceTurn.Events.NextSerial || cp.Pending != nil || !cp.Done || cp.LastReceipt == nil || len(p.Steps) > 4 || p.Complete != (len(p.Steps) == 4) {
		return ErrNativeSourceFrameUnavailable
	}
	binding := singletonMoveBinding{nativeSourceMatchingIdentity(state, actor, pass.Callback), p.TaskID, p.ArmyID, pass.Paired == nil && pass.RuinFollowup == nil}
	if pass.NoActionTail != nil {
		before, err := binding.pending(p.BeforeCheckpoint.raw, p.BeforeDigest)
		if err != nil {
			return err
		}
		if !bytes.Equal(p.BeforeCheckpoint.bytes(), pass.NoActionTail.BeforeCheckpoint) || p.BeforeDigest != pass.NoActionTail.BeforeDigest {
			return ErrNativeSourceFrameUnavailable
		}
		// A caller projection with a different identity must take the
		// original tail decode path, including its error ordering.
		if cp.Identity != binding.identity {
			before = nil
		}
		if _, err := replayNativeSourceMatchingNoActionTailFromPending(context.Background(), pass.NoActionTail, pass.Callback, cp, p.TaskID, p.ArmyID, pass.RuinFollowup == nil, before); err != nil {
			return err
		}
	} else if err := binding.validateTransition(p.BeforeCheckpoint.raw, p.BeforeDigest, pass.Checkpoint.raw, pass.Digest, cp); err != nil {
		return err
	}
	if len(p.Steps) == 0 && (p.ArmySerial != 0 || p.UnitsSerial != 0) || len(p.Steps) > 0 && (p.ArmySerial <= p.OrderSerial || p.ArmySerial >= state.NativeSourceTurn.Events.NextSerial) || len(p.Steps) < 2 && p.UnitsSerial != 0 || len(p.Steps) >= 2 && (p.UnitsSerial <= p.ArmySerial || p.UnitsSerial >= state.NativeSourceTurn.Events.NextSerial) {
		return ErrNativeSourceFrameUnavailable
	}
	callbacks := []NativeSourceCallbackKind{NativeSourceCallbackMoveOrder, NativeSourceCallbackMoveArmy, NativeSourceCallbackMoveUnits, NativeSourceCallbackCheckMoveOrders}
	kinds := []NativeSourceEventKind{NativeSourceEventMoveOrder, NativeSourceEventMoveArmy, NativeSourceEventMoveUnits, NativeSourceEventMoveUnits}
	serials := []uint64{p.OrderSerial, p.ArmySerial, p.UnitsSerial, p.UnitsSerial}
	generation := pass.Callback.FrameGeneration
	for i, ref := range p.Steps {
		ordinal := 0
		if i == 3 {
			ordinal = 1
		}
		if ref.Callback != callbacks[i] || ref.EventKind != kinds[i] || ref.EventSerial != serials[i] || ref.CallbackOrdinal != ordinal || ref.Actor != actor || ref.EventActor != actor || ref.SubjectID != p.ArmyID || ref.FrameStage != NativeSourceStageCallback || ref.MatchCycle != 0 || ref.Version != pass.Callback.Version || ref.RulesHash != pass.Callback.RulesHash || ref.ProgramHash != pass.Callback.ProgramHash || ref.NativeIdentityHash != pass.Callback.NativeIdentityHash || ref.PlayerRound != pass.Callback.PlayerRound || ref.ParticipantInvocation != pass.Callback.ParticipantInvocation || ref.FrameTurn != pass.Callback.FrameTurn || ref.FrameGeneration <= generation || ref.FrameGeneration > state.NativeSourceTurn.Generation {
			return ErrNativeSourceFrameUnavailable
		}
		generation = ref.FrameGeneration
	}
	return nil
}

// Only these scalar inputs cross the boundary between live slot work and the
// immutable pending-task kernel. The cache compares the entire binding; a new
// dependency cannot be read from State, a callback or a caller's pass here.
type singletonMoveBinding struct {
	identity       retail.ScheduleIdentity
	taskID, armyID string
	requireFirst   bool
}

type verifiedSingletonMove struct {
	binding  singletonMoveBinding
	terminal encodedTransitionCheckpoint
}

func (b singletonMoveBinding) pending(raw, digest string) (*retail.Schedule, error) {
	before, err := retail.OpenSchedule(context.Background(), raw, digest, b.identity)
	if err != nil {
		return nil, err
	}
	first := before.Checkpoint()
	task := first.Pending
	if b.requireFirst && (first.Serial != 1 || first.LastReceipt != nil) || task == nil || task.ID != b.taskID || !nativeSourceTaskCanAct(task) || len(task.AgentIDs) != 1 || task.AgentIDs[0] != b.armyID {
		return nil, ErrNativeSourceFrameUnavailable
	}
	return before, nil
}

func (b singletonMoveBinding) validateTransition(prior, priorDigest, terminal, terminalDigest string, cp retail.ScheduleCheckpoint) error {
	hit, ok := replaycache.LookupTiered(singletonMoveTransitions, prior, priorDigest)
	cached := ok && hit.binding == b
	var before *retail.Schedule
	if !cached {
		var err error
		before, err = b.pending(prior, priorDigest)
		if err != nil {
			return err
		}
	}
	// cp is the caller's projection, not the retained receipt. Check it even
	// on hits, and before the terminal bytes as on the cold path.
	if cp.LastReceipt.TaskID != b.taskID || b.requireFirst && (len(cp.Allocation.Committed) != 1 || cp.Allocation.Committed[0].AgentID != b.armyID) {
		return ErrNativeSourceFrameUnavailable
	}
	if cached {
		if !hit.terminal.matches([]byte(terminal), terminalDigest) {
			return ErrNativeSourceFrameUnavailable
		}
		return nil
	}
	expected, err := before.Resolve(context.Background(), retail.ExecutionOutcome{TaskID: b.taskID, Status: retail.TaskInProgress, Agents: []retail.AgentExecution{{AgentID: b.armyID, Executable: false}}})
	if err != nil {
		return err
	}
	expected, next, err := expected.Next(context.Background())
	if err != nil {
		return err
	}
	if next != nil {
		return ErrNativeSourceFrameUnavailable
	}
	raw, digest, err := retail.EncodeSchedule(expected)
	if err != nil {
		return err
	}
	if string(raw) != terminal || digest != terminalDigest {
		return ErrNativeSourceFrameUnavailable
	}
	if len(raw) <= maxMoveReplayCheckpointBytes && singletonMoveTransitions.Eligible([]byte(prior), priorDigest) {
		singletonMoveTransitions.Put([]byte(prior), priorDigest, verifiedSingletonMove{b, encodedTransitionCheckpoint{string(raw), digest}})
	}
	return nil
}

// Classify a later callback, not its outcome. MatchResources must still replay
// the retained traversal; the existence of a completed move is not exhaustion.
func nativeSourceMovedCycles(actor string, w *NativeSourceSchedulerWork, ref NativeSourceCallbackReference) bool {
	if w == nil || w.Matching == nil || w.Matching.Move == nil || w.Matching.Paired != nil || !w.Matching.Move.Complete || len(w.Matching.Move.Steps) != 4 || ref.Actor != actor || (ref.Callback != NativeSourceCallbackProcessSquadChanges && ref.Callback != NativeSourceCallbackMatchResources) {
		return false
	}
	base := w.Matching.Callback
	if ref.MatchCycle <= base.MatchCycle || ref.EventSerial <= base.EventSerial || ref.FrameGeneration <= w.Matching.Move.Steps[3].FrameGeneration {
		return false
	}
	base.MatchCycle, base.EventSerial, base.FrameGeneration = ref.MatchCycle, ref.EventSerial, ref.FrameGeneration
	if ref.Callback == NativeSourceCallbackProcessSquadChanges {
		base.Callback, base.CallbackOrdinal = NativeSourceCallbackProcessSquadChanges, 0
	}
	return base == ref
}
func finishNativeSourceMatchedMoveBody(state State, a *NativeParticipantProgressAdmission) error {
	if a == nil || a.origin == nil || a.origin.scope.SourceCallback == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if current := state.NativeSourceTurn.Events.Current; current != nil && current.Callback == NativeSourceCallbackMatchResources {
		return finishNativeSourceMoveAtRuinFollowup(state, a.origin.scope)
	}
	var p *NativeSourceMatchedMove
	if paired := nativeSourcePairedMovePass(state, a.origin.scope); paired != nil {
		p = paired.Move
	} else {
		var err error
		p, err = nativeSourceMoveRecord(&state, a.origin.scope.Cursor.PlayerID)
		if err != nil {
			return err
		}
	}
	if !p.Complete || p.CommandID != a.origin.scope.Command.ID || len(state.NativeSourceTurn.Events.Queue) != 0 {
		return ErrNativeSourceFrameUnavailable
	}
	current := state.NativeSourceTurn.Events.Current
	if current == nil {
		return nil
	}
	if current.Callback != NativeSourceCallbackPlayerEnd || current.Actor != a.origin.scope.Cursor.PlayerID {
		return ErrNativeSourceFrameUnavailable
	}
	r, err := runtimeRulesForState(state)
	if err != nil {
		return err
	}
	ref, err := CurrentNativeSourceCallbackReference(state, current.Actor, current.Callback)
	if err != nil {
		return err
	}
	return nativeSourceDirectorEndBody(state, ref, r)
}
