package engine

import (
	"context"
	"reflect"
	"slices"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/goalpolicy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// NativeSourceMatchingCompletion records a real retained traversal, not a
// physical outcome or load-time permission. Its predecessor remains in history.
type NativeSourceMatchingCompletion struct {
	PreviousDigest     string   `json:"previous_digest"`
	RemovedSquadIDs    []string `json:"removed_squad_ids"`
	FoundingDigest     string   `json:"founding_digest"`
	GoalID             string   `json:"goal_id"`
	RemoveWhenComplete bool     `json:"remove_when_complete"`
	TaskIDs            []string `json:"task_ids"`
}

func (p *NativeSourceMatchingCompletion) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceMatchingCompletion
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeSourceMatchingCompletion(next)
	return nil
}
func cloneNativeSourceMatchingCompletion(p *NativeSourceMatchingCompletion) *NativeSourceMatchingCompletion {
	if p == nil {
		return nil
	}
	n := *p
	n.RemovedSquadIDs = slices.Clone(p.RemovedSquadIDs)
	n.TaskIDs = slices.Clone(p.TaskIDs)
	return &n
}

func nativeSourceFoundingPass(state State, actor string, work *NativeSourceSchedulerWork) *NativeSourceMatchingPass {
	if work == nil || state.NativeSourceTurn == nil || state.NativeSourceTurn.Events == nil {
		return nil
	}
	f := state.NativeSourceTurn.Events.Founding
	if f == nil || !f.Killed || f.Created == nil || f.Actor != actor {
		return nil
	}
	for _, pass := range append(append([]*NativeSourceMatchingPass{}, work.MatchingHistory...), work.Matching) {
		if pass == nil || pass.Founding == nil {
			continue
		}
		p := pass.Founding
		if p.ClearConsumed && p.OrderConsumed && p.CommandID == f.CommandID && p.ArmyID == f.ArmyID && p.Payload == f.Payload {
			return pass
		}
	}
	return nil
}

// The physical founding task was validated at its own callback. Join that exact
// goal identity, never another settlement target inferred from current census.
func nativeSourceFoundedGoal(ctx context.Context, state State, actor string, work *NativeSourceSchedulerWork, r *rules.RuntimeRules) (*NativeSourceMatchingPass, string, error) {
	return nativeSourceGoalForFoundingPass(ctx, state, actor, work, nativeSourceFoundingPass(state, actor, work), r)
}

func nativeSourceGoalForFoundingPass(ctx context.Context, state State, actor string, work *NativeSourceSchedulerWork, pass *NativeSourceMatchingPass, r *rules.RuntimeRules) (*NativeSourceMatchingPass, string, error) {
	if pass == nil {
		return nil, "", ErrNativeSourceFrameUnavailable
	}
	schedule, err := nativeSourceMatchingSchedule(ctx, state, actor, pass, r)
	if err != nil {
		return nil, "", err
	}
	cp := schedule.Checkpoint()
	if pass.Paired != nil {
		if err := validateNativeSourcePairedMatch(state, actor, work, pass, cp); err != nil {
			return nil, "", err
		}
		first, err := retail.DecodeSchedule(ctx, pass.Paired.FirstCheckpoint, pass.Paired.FirstDigest, cp.Identity)
		if err != nil {
			return nil, "", err
		}
		return pass, first.Checkpoint().Pending.GoalID, nil
	}
	if err := validateNativeSourceMatchedFoundingRecord(state, actor, pass, cp); err != nil {
		return nil, "", err
	}
	if len(cp.Allocation.Committed) != 1 || cp.Allocation.Committed[0].AgentID != pass.Founding.ArmyID {
		return nil, "", ErrNativeSourceFrameUnavailable
	}
	return pass, cp.Allocation.Committed[0].GoalID, nil
}

func nativeSourceCompletionPolicy(ctx context.Context, state State, actor, goalID string, founding *NativeSourceMatchingPass, r *rules.RuntimeRules) (bool, error) {
	return completionPolicyWithRetainedType(ctx, state, actor, goalID, founding, r, "")
}

// Only an exact retired-prefix hit can supply a historical type. It replaces
// the checkpoint lookup, not the live goal search or current policy binding.
func completionPolicyWithRetainedType(ctx context.Context, state State, actor, goalID string, founding *NativeSourceMatchingPass, r *rules.RuntimeRules, historicalType string) (bool, error) {
	return (*nativeExploreStaticPreparation)(nil).completionPolicy(ctx, state, actor, goalID, founding, r, historicalType)
}

func (prep *nativeExploreStaticPreparation) completionPolicy(ctx context.Context, state State, actor, goalID string, founding *NativeSourceMatchingPass, r *rules.RuntimeRules, historicalType string) (bool, error) {
	player, known := playerByIDValue(state, actor)
	if !known || player.Controller != ControllerAI || player.NativeIndex == nil {
		return false, ErrNativeSourceFrameUnavailable
	}
	program, err := prep.exploreProgram(r)
	if err != nil {
		return false, err
	}
	policies, err := prep.policiesForReplay(ctx, state.Rules.ContentHash, r, program)
	if err != nil {
		return false, err
	}
	for _, g := range state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex].Goals {
		if nativeSourceGoalAllocationID(g) != goalID {
			continue
		}
		p, known := policies.Goal(g.TypeID)
		if !known || p.Order.ID != "ORDER_SETTLE" || p.Targets != retail.GoalTargetSettleLand || g.Evaluation == nil || g.Evaluation.Settlement == nil {
			return false, ErrNativeSourceTurnCallbacksUnavailable
		}
		return p.RemoveWhenComplete, nil
	}
	// Current Get_Invalid may legitimately retire this settlement target on a
	// later Begin. Resolve ONLY the same validated physical founding's pinned
	// historical goal type; never reconstruct a goal from today's city census.
	if founding == nil || founding.Callback.Actor != actor {
		return false, ErrNativeSourceFrameUnavailable
	}
	if historicalType != "" {
		return retainedSettlerPolicy(historicalType, policies)
	}
	schedule, err := nativeSourceMatchingSchedule(ctx, state, actor, founding, r)
	if err != nil {
		return false, err
	}
	return nativeSourceRetainedCompletionPolicy(schedule.Checkpoint().Input.Goals, goalID, policies)
}

// Historical policy DATA only. Its caller has already validated the same
// physical founding pass/committed goal and army; these bytes grant no task.
func nativeSourceRetainedCompletionPolicy(goals []retail.AllocationGoal, goalID string, policies *goalpolicy.OriginalGoalPolicies) (bool, error) {
	typ, ok := uniqueAllocationGoalType(goals, goalID)
	if !ok {
		return false, ErrNativeSourceFrameUnavailable
	}
	return retainedSettlerPolicy(typ, policies)
}

func uniqueAllocationGoalType(goals []retail.AllocationGoal, goalID string) (string, bool) {
	var matched *retail.AllocationGoal
	for i := range goals {
		if goals[i].ID != goalID {
			continue
		}
		if matched != nil {
			return "", false
		}
		matched = &goals[i]
	}
	if matched == nil {
		return "", false
	}
	return matched.TypeID, true
}

func retainedSettlerPolicy(typ string, policies *goalpolicy.OriginalGoalPolicies) (bool, error) {
	policy, known := policies.Goal(typ)
	if !known || policy.Order.ID != "ORDER_SETTLE" || policy.Targets != retail.GoalTargetSettleLand {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	return policy.RemoveWhenComplete, nil
}

// Completion precedes Can_Be_Executed in the source. No AlreadyMoved outcome,
// agent flag write, fake body, or ordinary action is substituted for it.
func drainNativeSourceFoundedCompletion(ctx context.Context, s *retail.Schedule, goalID string, remove bool) (*retail.Schedule, []string, error) {
	tasks := []string{}
	limit := len(s.Checkpoint().Allocation.Plans)
	for i := 0; i <= limit; i++ {
		next, task, err := s.Next(ctx)
		if err != nil {
			return nil, nil, err
		}
		if task == nil {
			if !next.Checkpoint().Done {
				return nil, nil, ErrNativeSourceFrameUnavailable
			}
			return next, tasks, nil
		}
		if task.GoalID != goalID {
			return nil, nil, ErrNativeSourceTurnCallbacksUnavailable
		}
		next, err = next.Resolve(ctx, retail.ExecutionOutcome{TaskID: task.ID, Status: retail.TaskComplete, RemoveGoal: remove})
		if err != nil {
			return nil, nil, err
		}
		tasks = append(tasks, task.ID)
		s = next
	}
	return nil, nil, ErrNativeSourceFrameUnavailable
}

func nativeSourceRetainedFoundingCurrent(state State, actor string, w *NativeSourceSchedulerWork, ref NativeSourceCallbackReference) bool {
	return w != nil && w.Matching != nil && w.Matching.Completion != nil && w.Matching.Callback == ref && nativeSourceMatchingFounded(state, actor, w)
}

func (s *nativeSourceResolutionSession) prepareNativeSourceRetainedFounding(ref NativeSourceCallbackReference) (bool, error) {
	player, _ := playerByIDValue(*s.state, s.actor)
	w := s.state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex].Work
	if w == nil || w.Matching == nil || ref.MatchCycle == 0 || !nativeSourceMatchingFounded(*s.state, s.actor, w) {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	if w.Matching.Callback == ref {
		return false, nil
	}
	previous := w.Matching
	if !nativeSourceRetainedCycleReferences(previous.Callback, ref) || len(w.MatchingHistory) >= maxNativeSourceGoals || w.Classes == nil || w.Classes.Callback.EventSerial != ref.EventSerial || w.Classes.Callback.FrameGeneration >= ref.FrameGeneration || w.Classes.Callback.Callback != NativeSourceCallbackProcessSquadChanges || len(w.NewSquads) != 0 || w.Sort != nil {
		return false, ErrNativeSourceFrameUnavailable
	}
	if err := validateNativeSourceMatchingWork(*s.state, s.actor, w, s.runtime); err != nil {
		return false, err
	}
	predecessor, err := nativeSourceMatchingSchedule(s.ctx, *s.state, s.actor, previous, s.runtime)
	if err != nil {
		return false, err
	}
	deaths, err := validateNativeSourceAgentDeaths(*s.state, s.actor, w, s.runtime)
	if err != nil {
		return false, err
	}
	removed := []string{}
	for _, squad := range predecessor.Checkpoint().Input.Squads {
		if d, known := deaths[squad.ID]; known && d.Removed != nil && nativeSourceRetainedRemovalReference(*d.Removed, ref) {
			removed = append(removed, squad.ID)
		}
	}
	next, err := retail.ResumeRetainedCycle(s.ctx, predecessor, nativeSourceMatchingIdentity(*s.state, s.actor, ref), removed)
	if err != nil {
		return false, err
	}
	start := next.Checkpoint()
	if !reflect.DeepEqual(start.Allocation.Plans, w.Matches) || len(start.Allocation.Committed) != int(w.CommittedAgents) || len(start.Input.Squads) != int(w.TotalAgents) {
		return false, ErrNativeSourceFrameUnavailable
	}
	// Reconstruct only prior actual cache writes to compare with the PRIMARY's
	// surviving classified squads. No current strength/census hydration occurs.
	expected := start.Input.Squads
	for _, write := range start.Allocation.StrengthWrites {
		for i := range expected {
			for j := range expected[i].Agents {
				if expected[i].Agents[j].ID == write.AgentID {
					expected[i].Agents[j].Strength = write.After
				}
			}
		}
	}
	if !reflect.DeepEqual(expected, w.Squads) {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	founding, goalID, err := nativeSourceFoundedGoal(s.ctx, *s.state, s.actor, w, s.runtime)
	if err != nil {
		return false, err
	}
	remove, err := nativeSourceCompletionPolicy(s.ctx, *s.state, s.actor, goalID, founding, s.runtime)
	if err != nil {
		return false, err
	}
	// Actual PRIVATE Execute_Task observation: only the exact actor-owned city
	// produced by that earlier physical command can prove HasCity at its target.
	f := s.state.NativeSourceTurn.Events.Founding
	city, known := cityByID(*s.state, f.Payload.CityID)
	if !known || city.OwnerID != s.actor || city.TileID != f.TileID || f.Created.FrameGeneration >= ref.FrameGeneration {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	// Get_Removal_Time1347 tests Get_Invalid FIRST: this owned HasCity
	// proof removes matches regardless of the retained raw policy tag.
	next, tasks, err := drainNativeSourceFoundedCompletion(s.ctx, next, goalID, true)
	if err != nil {
		return false, err
	}
	w.MatchingHistory = append(w.MatchingHistory, cloneNativeSourceMatchingPass(previous))
	result := matchingResultWire{schedule: next}
	if err := result.encode(); err != nil {
		return false, err
	}
	w.Matching = &NativeSourceMatchingPass{Callback: ref, Checkpoint: result.checkpoint, Digest: result.digest, Completion: &NativeSourceMatchingCompletion{PreviousDigest: previous.Digest, RemovedSquadIDs: removed, FoundingDigest: founding.Digest, GoalID: goalID, RemoveWhenComplete: remove, TaskIDs: tasks}}
	if err := result.installNoActionResult(w, start, nil); err != nil {
		return false, err
	}
	return false, nil
}

func historicalFoundingPass(work *NativeSourceSchedulerWork, end NativeSourceCallbackReference, digest string) *NativeSourceMatchingPass {
	for _, pass := range work.MatchingHistory {
		if pass == nil || pass.Founding == nil || pass.Digest != digest || pass.Callback.Actor != end.Actor {
			continue
		}
		f := pass.Founding
		if !f.ClearConsumed || !f.OrderConsumed {
			return nil
		}
		for _, d := range work.AgentDeaths {
			ref := d.Callback
			if d.ArmyID == f.ArmyID && d.UnitID == f.Payload.UnitID && ref.SubjectID == d.UnitID && ref.Actor == end.Actor && ref.Callback == NativeSourceCallbackKillFounder && ref.ParticipantInvocation == pass.Callback.ParticipantInvocation && ref.PlayerRound == pass.Callback.PlayerRound && ref.FrameGeneration > pass.Callback.FrameGeneration && ref.FrameGeneration < end.FrameGeneration {
				return pass
			}
		}
	}
	return nil
}

func nativeSourceRetainedCycleReferences(before, after NativeSourceCallbackReference) bool {
	expected := before
	expected.EventSerial = after.EventSerial
	expected.FrameGeneration = after.FrameGeneration
	expected.MatchCycle = after.MatchCycle
	return expected == after && after.MatchCycle == before.MatchCycle+1 && after.EventSerial > before.EventSerial && after.FrameGeneration > before.FrameGeneration
}

// Lives only for one synchronous, read-only walk of one actor's scheduler work.
// Never retain these facts on a session: aliases can change between callbacks.
type nativeMatchingWorkValidation struct {
	currentHumanSort nativeSourceHumanSortHistoryLink
	lastClosedMove   *closedMoveReceipt
	retiredMoves     *closedMoveWindow
	*nativeSchedulerReferenceValidator
	work     *NativeSourceSchedulerWork
	founding *NativeSourceMatchingPass
	goalID   string
	remove   bool
	deaths   map[string]NativeSourceAgentDeath
	previous *NativeSourceMatchingPass
	prior    *retail.Schedule
}

func validateNativeSourceMatchingCompletion(state State, actor string, w *NativeSourceSchedulerWork, p *NativeSourceMatchingPass, r *rules.RuntimeRules) error {
	v := nativeMatchingWorkValidation{nativeSchedulerReferenceValidator: newNativeSchedulerReferenceValidator(state, actor, r), work: w}
	return v.validateCompletion(p)
}

func (v *nativeMatchingWorkValidation) validateCompletion(p *NativeSourceMatchingPass) error {
	state, actor, w, r := v.state, v.actor, v.work, v.runtime
	proof := p.Completion
	if proof == nil || p.Founding != nil || p.Move != nil || p.ClearOnly != nil || p.NoActionTail != nil || p.Human || p.SelectionBounds != nil {
		return ErrNativeSourceFrameUnavailable
	}
	var previous *NativeSourceMatchingPass
	found := false
	for _, candidate := range append(append([]*NativeSourceMatchingPass{}, w.MatchingHistory...), w.Matching) {
		if candidate == p {
			found = true
			break
		}
		previous = candidate
	}
	if !found || previous == nil || previous.Digest != proof.PreviousDigest || !nativeSourceRetainedCycleReferences(previous.Callback, p.Callback) {
		return ErrNativeSourceFrameUnavailable
	}
	// Events.Founding names the latest world transaction and can already
	// belong to another country. Check saved work against its actual kill
	// callback, not the presently selected country's mutable event frontier.
	original := historicalFoundingPass(w, p.Callback, proof.FoundingDigest)
	goalID, remove := v.goalID, v.remove
	reuseFounding := original != nil && original == v.founding
	if !reuseFounding {
		_, id, err := nativeSourceGoalForFoundingPass(context.Background(), state, actor, w, original, r)
		if err != nil {
			return err
		}
		goalID = id
	}
	if proof.FoundingDigest != original.Digest || proof.GoalID != goalID || original.Callback.FrameGeneration >= p.Callback.FrameGeneration {
		return ErrNativeSourceFrameUnavailable
	}
	if !reuseFounding {
		var err error
		remove, err = v.preparation.completionPolicy(context.Background(), state, actor, goalID, original, r, "")
		if err != nil {
			return err
		}
		v.founding, v.goalID, v.remove = original, goalID, remove
	}
	if remove != proof.RemoveWhenComplete {
		return ErrNativeSourceFrameUnavailable
	}
	if v.deaths == nil {
		deaths, err := v.validateAgentDeaths(w)
		if err != nil {
			return err
		}
		v.deaths = deaths
	}
	prior := v.prior
	if prior == nil || previous != v.previous {
		var err error
		prior, err = v.matchingSchedule(context.Background(), previous)
		if err != nil {
			return err
		}
	}
	removed := []string{}
	for id := range prior.SquadIDs {
		if d, known := v.deaths[id]; known && d.Removed != nil && nativeSourceRetainedRemovalReference(*d.Removed, p.Callback) {
			removed = append(removed, id)
		}
	}
	if !slices.Equal(removed, proof.RemovedSquadIDs) {
		return ErrNativeSourceFrameUnavailable
	}
	identity := nativeSourceMatchingIdentity(state, actor, p.Callback)
	if historicalCompletions.matches(previous, p, identity, goalID, removed) {
		return nil
	}
	next, err := retail.ResumeRetainedCycle(context.Background(), prior, identity, removed)
	if err != nil {
		return err
	}
	terminal, tasks, err := drainNativeSourceFoundedCompletion(context.Background(), next, goalID, true)
	if err != nil {
		return err
	}
	raw, digest, err := retail.EncodeSchedule(terminal)
	if err != nil {
		return err
	}
	if !slices.Equal(tasks, proof.TaskIDs) || digest != p.Digest || !slices.Equal(raw, p.Checkpoint.bytes()) {
		return ErrNativeSourceFrameUnavailable
	}
	historicalCompletions.remember(previous, p, identity, goalID, removed)
	return nil
}

// Both callbacks belong to the same actual ProcessMatches event. A death from
// another round/cycle cannot be spliced in merely by copying its event serial.
func nativeSourceRetainedRemovalReference(removal, matching NativeSourceCallbackReference) bool {
	expected := matching
	expected.Callback = NativeSourceCallbackProcessSquadChanges
	expected.CallbackOrdinal = 0
	expected.FrameGeneration = removal.FrameGeneration
	return expected == removal && removal.FrameGeneration < matching.FrameGeneration
}
