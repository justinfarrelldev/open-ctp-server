package engine

import (
	"context"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/goalpolicy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Actual BeginScheduler Prioritize/Prune/Sort_Matches DATA, not a callback or a
// new task permission. In this bounded branch all retained agents need orders:
// Plan::Commited_Agents_Need_Orders689 and Sort_Matches572 genuinely rollback
// them before the next MatchResources. Do not merely zero a positive scalar.
type NativeSourceMatchSort struct {
	Callback       NativeSourceCallbackReference `json:"callback"`
	PreviousDigest string                        `json:"previous_digest"`
	Checkpoint     sortCheckpoint                `json:"checkpoint"`
	Digest         string                        `json:"digest"`
}

// CheckpointBytes returns a detached copy of the binary receipt, preserving nil and empty.
func (p *NativeSourceMatchSort) CheckpointBytes() []byte { return p.Checkpoint.value().bytes() }

// ReplaceCheckpoint detaches b and starts a new checkpoint identity. It does not
// change or validate the surrounding receipt header.
func (p *NativeSourceMatchSort) ReplaceCheckpoint(b []byte) { p.Checkpoint = freezeSortCheckpoint(b) }

func (p *NativeSourceMatchSort) UnmarshalJSON(raw []byte) error {
	type fields NativeSourceMatchSort
	var next fields
	type plain struct {
		*fields
		Checkpoint []byte `json:"checkpoint"`
	}
	wire := plain{fields: &next}
	if err := decodeNativeGenesisShape(raw, &wire, nativeGenesisShapeFor(reflect.TypeFor[fields]())); err != nil {
		return err
	}
	next.Checkpoint = freezeSortCheckpoint(wire.Checkpoint)
	*p = NativeSourceMatchSort(next)
	return nil
}
func cloneNativeSourceMatchSort(p *NativeSourceMatchSort) *NativeSourceMatchSort {
	if p == nil {
		return nil
	}
	next := *p
	// The storage writer historically materializes empty []byte as null;
	// the separate owned JSON copy retains a present empty checkpoint.
	if len(p.Checkpoint.value().raw) == 0 {
		next.Checkpoint = sortCheckpoint{}
	}
	return &next
}

// Factual singleton commitment reader below independently validated scheduler
// history. It cannot admit BeginScheduler, reset execution or perform an order.
func nativeSourceRetainedCityCommitment(ctx context.Context, state State, actor string, w *NativeSourceSchedulerWork, r *rules.RuntimeRules) (*NativeSourceMatchingPass, retail.ScheduleCheckpoint, error) {
	var zero retail.ScheduleCheckpoint
	if w != nil && w.Matching != nil && w.Matching.Completion != nil {
		writer := completedArmyWriter(w, w.Matching)
		if writer == nil || len(w.Squads) != 1 || len(w.Squads[0].Agents) != 1 || w.Squads[0].Agents[0].ID != writer.Move.ArmyID || w.Squads[0].Agents[0].Dead {
			return nil, zero, ErrNativeSourceTurnCallbacksUnavailable
		}
		unit, ok := unitByID(state, writer.Move.UnitID)
		if !ok || unit.OwnerID != actor || unit.ArmyID != writer.Move.ArmyID || unit.TileID != writer.Move.ToTileID {
			return nil, zero, ErrNativeSourceTurnCallbacksUnavailable
		}
		if err := validateNativeSourceMatchingCompletion(state, actor, w, w.Matching, r); err != nil {
			return nil, zero, err
		}
		last, err := nativeSourceMatchingSchedule(ctx, state, actor, w.Matching, r)
		if err != nil {
			return nil, zero, err
		}
		return w.Matching, last.Checkpoint(), nil
	}
	if w != nil && w.Matching != nil && w.Matching.Move != nil {
		return nativeSourceRetainedMoveCommitment(ctx, state, actor, w, r)
	}
	if w == nil || w.Matching == nil || w.Matching.ClearOnly == nil || w.Matching.ClearOnly.ClearCallback == nil || w.Matching.Founding != nil || w.TotalAgents != 1 || w.CommittedAgents != 1 || len(w.Squads) != 1 || len(w.Squads[0].Agents) != 1 || len(w.NewSquads) != 0 || len(w.Matches) == 0 {
		return nil, zero, ErrNativeSourceTurnCallbacksUnavailable
	}
	p := w.Matching.ClearOnly
	a := w.Squads[0].Agents[0]
	if a.Dead || a.ID != p.ArmyID || w.Squads[0].ID != a.ID {
		return nil, zero, ErrNativeSourceFrameUnavailable
	}
	for _, plan := range w.Matches {
		if plan.SquadID != a.ID {
			return nil, zero, ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	schedule, err := nativeSourceMatchingSchedule(ctx, state, actor, w.Matching, r)
	if err != nil {
		return nil, zero, err
	}
	cp := schedule.Checkpoint()
	if !cp.Done || cp.Pending != nil || len(cp.Allocation.Committed) != 1 || cp.Allocation.Committed[0].AgentID != a.ID || cp.Allocation.Committed[0].GoalID != p.GoalID {
		return nil, zero, ErrNativeSourceTurnCallbacksUnavailable
	}
	player, known := playerByIDValue(state, actor)
	if !known || player.NativeIndex == nil {
		return nil, zero, ErrNativeSourceFrameUnavailable
	}
	found := false
	for _, goal := range state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex].Goals {
		if nativeSourceGoalAllocationID(goal) != p.GoalID {
			continue
		}
		if found || goal.TypeID != "GOAL_DEFEND" || goal.TargetCityID != p.CityID || goal.Evaluation == nil || goal.Evaluation.City == nil || goal.Evaluation.Needed == nil {
			return nil, zero, ErrNativeSourceTurnCallbacksUnavailable
		}
		found = true
	}
	city, exists := cityByID(state, p.CityID)
	army, alive := armyByID(&state, a.ID)
	if !found || !exists || city.OwnerID != actor || !alive || army.OwnerID != actor || !nativeArmyOrdersKnownEmpty(*army) {
		return nil, zero, ErrNativeSourceTurnCallbacksUnavailable
	}
	return w.Matching, cp, nil
}
func nativeSourceRetainedCityBegin(ctx context.Context, state State, actor string, w *NativeSourceSchedulerWork, ref NativeSourceCallbackReference, r *rules.RuntimeRules) error {
	if ref.Callback != NativeSourceCallbackBeginScheduler || ref.EventKind != NativeSourceEventBeginScheduler || ref.Actor != actor || ref.EventActor != actor {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if _, _, err := nativeSourceRetainedCityCommitment(ctx, state, actor, w, r); err != nil {
		return err
	}
	old := w.Matching.Callback
	if ref.FrameGeneration <= old.FrameGeneration || ref.PlayerRound <= old.PlayerRound || ref.ParticipantInvocation <= old.ParticipantInvocation || ref.NativeIdentityHash != old.NativeIdentityHash || ref.RulesHash != old.RulesHash || ref.ProgramHash != old.ProgramHash {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	return nil
}

// Called only within the actual private BeginScheduler handler after actual
// Reset_Squad_Execution and current own-city goal evaluation. NewSchedule sorts
// and rolls back initial empty-order commitments, but Next is NOT called here:
// no new commit/strength write/task can happen before actual MatchResources.
func (s *nativeSourceResolutionSession) sortNativeSourceRetainedCity(ref NativeSourceCallbackReference, policies *goalpolicy.OriginalGoalPolicies, strategy *rules.OriginalAIEffectiveRecord) error {
	if !s.processing {
		return ErrNativeSourceFrameUnavailable
	}
	if err := ValidateNativeSourceCallbackReference(*s.state, ref, NativeSourceCallbackBeginScheduler, s.actor); err != nil {
		return err
	}
	player, _ := playerByIDValue(*s.state, s.actor)
	slot := &s.state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex]
	w := slot.Work
	_, prior, err := nativeSourceRetainedCityCommitment(s.ctx, *s.state, s.actor, w, s.runtime)
	if err != nil {
		return err
	}
	cities, err := SourceActorCityRoster(*s.state, s.actor)
	if err != nil {
		return err
	}
	if w.Matching.Move == nil && len(cities) != 1 {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	budgets, err := strategy.Goals()
	if err != nil {
		return err
	}
	input := retail.AllocationInput{Cities: len(cities), Budgets: budgets, Squads: w.Squads, Initial: nativeSourceLiveGoalCommitments(slot.Goals, prior.Allocation.Committed), Previous: w.Matches}
	explore := nativeExploreBids{ctx: s.ctx, state: s.state, actor: s.actor, runtime: s.runtime}
	for _, g := range slot.Goals {
		if nativeSourceUnrankedGoal(g) {
			continue
		} // still unavailable, prove nonselection at the actual Next below
		d, known := policies.Goal(g.TypeID)
		priority, priorityKnown := nativeSourcePriorityFloor(g)
		if !known || g.Evaluation == nil || nativeSourceDecisionNeeded(g) == nil || !priorityKnown {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		input.Goals = append(input.Goals, retail.AllocationGoal{ID: nativeSourceGoalAllocationID(g), TypeID: g.TypeID, Sequence: g.Sequence, TypeOrder: d.Ordinal, Priority: retail.Utility(priority), RequiredClass: d.RequiredClass, Needed: *nativeSourceDecisionNeeded(g), Incremental: d.Incremental})
		if priority == int64(retail.BadUtility) {
			continue
		}
		for _, squad := range w.Squads {
			var bid retail.AllocationBid
			var fresh retail.AllocationStrength
			var err error
			if g.Evaluation.Explore != nil {
				bid, fresh, err = explore.bid(g, squad, d, strategy)
			} else if g.Evaluation.Hut != nil {
				bid, fresh, err = nativeSourceHutBid(s.ctx, *s.state, s.actor, g, squad, d, strategy, s.runtime)
			} else if g.Evaluation.Settlement != nil {
				bid, fresh, err = nativeSourceSettlementBid(s.ctx, *s.state, s.actor, g, squad, d, strategy, s.runtime)
			} else {
				bid, fresh, err = nativeSourceCityBid(s.ctx, *s.state, s.actor, g, squad, d, strategy, s.runtime)
			}
			if err != nil {
				return err
			}
			input.Bids = append(input.Bids, bid)
			if fresh.AgentID != "" && len(input.FreshStrengths) == 0 {
				input.FreshStrengths = append(input.FreshStrengths, fresh)
			}
		}
	}
	// The source queues ProcessMatches immediately after this same handler.
	// Its serial is known, not a caller-selected future callback capability.
	identity := nativeSourceMatchingIdentity(*s.state, s.actor, ref)
	identity.Pass = s.state.NativeSourceTurn.Events.NextSerial
	schedule, err := retail.NewSchedule(s.ctx, identity, input)
	if err != nil {
		return err
	}
	cp := schedule.Checkpoint()
	if len(cp.Input.Initial) > 1 || len(cp.Allocation.Committed) != 0 || len(cp.Allocation.StrengthWrites) != 0 || cp.Pending != nil || cp.Serial != 0 || cp.Done {
		return ErrNativeSourceFrameUnavailable
	}
	raw, digest, err := retail.EncodeSchedule(schedule)
	if err != nil {
		return err
	}
	w.Sort = &NativeSourceMatchSort{Callback: ref, PreviousDigest: w.Matching.Digest, Checkpoint: freezeSortCheckpoint(raw), Digest: digest}
	w.Matches = nativeSourceKnownPlans(cp.Allocation.Plans)
	w.CommittedAgents = 0 // actual Sort_Matches rollback, not constructor0
	for id := range w.PrunedCounts {
		w.PrunedCounts[id] = 0
	}
	for _, id := range cp.Allocation.PrunedGoalIDs {
		for _, g := range input.Goals {
			if g.ID == id {
				w.PrunedCounts[g.TypeID]++
			}
		}
	}
	return nil
}

func nativeSourceSortSchedule(ctx context.Context, state State, actor string, w *NativeSourceSchedulerWork, r *rules.RuntimeRules) (*retail.Schedule, error) {
	v := nativeMatchingWorkValidation{nativeSchedulerReferenceValidator: newNativeSchedulerReferenceValidator(state, actor, r), work: w}
	return v.sortSchedule(ctx)
}

func (v *nativeMatchingWorkValidation) sortSchedule(ctx context.Context) (*retail.Schedule, error) {
	w, state, actor, r := v.work, v.state, v.actor, v.runtime
	p := w.Sort
	if p == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	if w.Matching != nil && p.Callback.FrameGeneration > w.Matching.Callback.FrameGeneration && p.PreviousDigest != w.Matching.Digest {
		return nil, ErrNativeSourceFrameUnavailable
	}
	if err := v.validate(p.Callback); err != nil {
		return nil, err
	}
	pass, err := retail.ReadSchedulePass(p.Checkpoint.value().raw, p.Digest)
	if err != nil {
		return nil, err
	}
	identity := nativeSourceMatchingIdentity(state, actor, p.Callback)
	identity.Pass = pass
	if identity.Pass <= p.Callback.EventSerial || identity.Pass >= state.NativeSourceTurn.Events.NextSerial {
		return nil, ErrNativeSourceFrameUnavailable
	}
	schedule, err := retail.OpenSchedule(ctx, p.Checkpoint.value().raw, p.Digest, identity)
	if err != nil {
		return nil, err
	}
	start := schedule.SortStart()
	if !start.Fresh {
		return nil, ErrNativeSourceFrameUnavailable
	}
	var previous *NativeSourceMatchingPass
	if w.Matching != nil && w.Matching.Digest == p.PreviousDigest {
		previous = w.Matching
	}
	for _, old := range w.MatchingHistory {
		if old != nil && old.Digest == p.PreviousDigest {
			if previous != nil {
				return nil, ErrNativeSourceFrameUnavailable
			}
			previous = old
		}
	}
	previousArmy, completedGeneration, completed := nativeSourceCompletedTaskArmy(completedArmyWriter(w, previous))
	if !completed || p.Callback.FrameGeneration <= completedGeneration {
		return nil, ErrNativeSourceFrameUnavailable
	}
	// OpenSchedule above calls ctx.Err. A borrowed context can mutate the
	// original state there; only the background slot scan can reuse history.
	var old *retail.Schedule
	if ctx != context.Background() {
		old, err = nativeSourceMatchingSchedule(ctx, state, actor, previous, r)
	} else if v.prior != nil && v.previous == previous {
		old = v.prior
	} else {
		old, err = v.matchingSchedule(ctx, previous)
	}
	if err != nil {
		return nil, err
	}
	if (previous.Move == nil && start.Cities != 1) || !start.Singleton || !nativeSourceSortedGoalRemovalProjection(w, p, previous, schedule, old) || p.Callback.PlayerRound <= previous.Callback.PlayerRound || p.Callback.ParticipantInvocation <= previous.Callback.ParticipantInvocation {
		return nil, ErrNativeSourceFrameUnavailable
	}
	a := start.Agent
	if start.SquadID != previousArmy || a.ID != previousArmy || a.Dead || !a.Executable || !a.NeedsOrders {
		return nil, ErrNativeSourceFrameUnavailable
	}
	written := false
	for _, write := range old.StrengthWrites() {
		if write.AgentID == a.ID {
			if a.Strength != write.After {
				return nil, ErrNativeSourceFrameUnavailable
			}
			written = true
		}
	}
	if !written {
		return nil, ErrNativeSourceFrameUnavailable
	}
	if w.Matching != nil && w.Matching.Callback.FrameGeneration > p.Callback.FrameGeneration && (identity.Pass != w.Matching.Callback.EventSerial || p.Callback.PlayerRound != w.Matching.Callback.PlayerRound || p.Callback.ParticipantInvocation != w.Matching.Callback.ParticipantInvocation) {
		return nil, ErrNativeSourceFrameUnavailable
	}
	return schedule, nil
}

// A waiting sorted pass is still DATA. Both callers separately require genuine
// processing and the actual current ProcessMatches callback.
func nativeSourceSortedWaiting(state State, actor string, w *NativeSourceSchedulerWork, ref NativeSourceCallbackReference) bool {
	if w == nil || w.Sort == nil || w.Matching == nil || w.Sort.PreviousDigest != w.Matching.Digest || w.Sort.Callback.FrameGeneration <= w.Matching.Callback.FrameGeneration || w.CommittedAgents != 0 {
		return false
	}
	if !((ref.Callback == NativeSourceCallbackProcessSquadChanges && ref.CallbackOrdinal == 0) || (ref.Callback == NativeSourceCallbackMatchResources && ref.CallbackOrdinal == 1)) {
		return false
	}
	base := w.Sort.Callback
	return ref.EventKind == NativeSourceEventProcessMatches && ref.MatchCycle == 0 && ref.Actor == actor && ref.EventActor == actor && ref.PlayerRound == base.PlayerRound && ref.ParticipantInvocation == base.ParticipantInvocation && ref.FrameGeneration > base.FrameGeneration && ref.RulesHash == base.RulesHash && ref.ProgramHash == base.ProgramHash && ref.NativeIdentityHash == base.NativeIdentityHash
}

func (s *nativeSourceResolutionSession) prepareNativeSourceSortedMatch(ref NativeSourceCallbackReference, b *matchingPrefixAdmission) (bool, error) {
	if !s.processing {
		return false, ErrNativeSourceFrameUnavailable
	}
	if err := b.checkMatchResources(s, ref); err != nil {
		return false, err
	}
	player, _ := playerByIDValue(*s.state, s.actor)
	w := s.state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex].Work
	if !nativeSourceSortedWaiting(*s.state, s.actor, w, ref) {
		return false, ErrNativeSourceFrameUnavailable
	}
	schedule, err := nativeSourceSortSchedule(s.ctx, *s.state, s.actor, w, s.runtime)
	if err != nil {
		return false, err
	}
	before := schedule.Checkpoint()
	if before.Identity != nativeSourceMatchingIdentity(*s.state, s.actor, ref) || !reflect.DeepEqual(before.Input.Squads, w.Squads) || !reflect.DeepEqual(nativeSourceKnownPlans(before.Allocation.Plans), w.Matches) {
		return false, ErrNativeSourceFrameUnavailable
	}
	schedule, task, err := schedule.Next(s.ctx)
	if err != nil {
		return false, err
	}
	if task == nil && nativeSourceNoMatchResult(schedule.Checkpoint()) {
		result := matchingResultWire{schedule: schedule}
		if err := result.encode(); err != nil {
			return false, err
		}
		// Sort already published its pruned counts and its (empty) plan list.
		if err := installNativeSourceSortedPass(w, &NativeSourceMatchingPass{NoMatch: true, Callback: ref, Checkpoint: result.checkpoint, Digest: result.digest}); err != nil {
			return false, err
		}
		return false, result.installNoActionResult(w, before, nil)
	}
	if task == nil || !task.CanExecute || len(task.AgentIDs) != 1 {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	cp := schedule.Checkpoint()
	if err := nativeSourceProveSelectionIntervals(s.state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex].Goals, cp, task); err != nil {
		return false, err
	}
	// As in the first positive pass, unavailable exploration ranks stay
	// unavailable. They may be omitted only if EVERY completion lies strictly
	// below the actual selected goal/agent/order; no endpoint becomes a rank.
	program, err := s.runtime.NativeController.Program()
	if err != nil {
		return false, err
	}
	cursor, err := nativeParticipantCursorFor(*s.state, s.actor, s.runtime)
	if err != nil {
		return false, err
	}
	_, strategy, err := program.AdvanceRetainedStrategy(cursor.CurrentStrategy, nil)
	if err != nil {
		return false, err
	}
	policies, err := goalpolicy.CompileOriginalGoalPolicies(s.ctx, program, goalpolicy.OrderPin{ContentHash: s.state.Rules.ContentHash, OrderSchemaVersion: s.runtime.OrderSchemaVersion, OrderSourceSHA256: s.runtime.OrderSourceSHA256, Orders: s.runtime.Orders})
	if err != nil {
		return false, err
	}
	utility := retail.BadUtility
	for _, plan := range cp.Allocation.Plans {
		if plan.GoalID == task.GoalID && plan.SquadID == task.SquadID {
			utility = plan.Utility
			break
		}
	}
	for _, goal := range s.state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex].Goals {
		if !nativeSourceUnrankedGoal(goal) {
			continue
		}
		d, known := policies.Goal(goal.TypeID)
		if !known {
			return false, ErrNativeSourceFrameUnavailable
		}
		below, err := nativeSourceUnknownGoalBelow(goal, utility, d, strategy, s.state.Topology.Width, s.state.Topology.Height)
		if err != nil {
			return false, err
		}
		if !below {
			return false, ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	raw, digest, err := retail.EncodeSchedule(schedule)
	if err != nil {
		return false, err
	}
	if err := installNativeSourceSortedPass(w, &NativeSourceMatchingPass{Callback: ref, Checkpoint: freezePassCheckpoint(raw), Digest: digest}); err != nil {
		return false, err
	}
	w.Matches = nativeSourceKnownPlans(cp.Allocation.Plans)
	w.CommittedAgents = int32(len(cp.Allocation.Committed))
	for _, write := range cp.Allocation.StrengthWrites {
		for i := range w.Squads {
			for j := range w.Squads[i].Agents {
				a := &w.Squads[i].Agents[j]
				if a.ID == write.AgentID {
					if a.Strength != write.Before {
						return false, ErrNativeSourceFrameUnavailable
					}
					a.Strength = write.After
				}
			}
		}
	}
	goals := s.state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex].Goals
	if started, positive, err := s.startMoveBatch(w, goals, schedule, ref); started || err != nil {
		return positive, err
	}
	s.clearOnlyPrepared = task.ID
	return true, nil
}

// Sort consumed the prior order commitments; retain the actual physical writer
// even if the new traversal ends without an offer.
func installNativeSourceSortedPass(w *NativeSourceSchedulerWork, p *NativeSourceMatchingPass) error {
	_, _, completed := nativeSourceCompletedTaskArmy(completedArmyWriter(w, w.Matching))
	if !completed || p.Callback.FrameGeneration <= w.Matching.Callback.FrameGeneration || len(w.MatchingHistory) >= maxNativeSourceGoals {
		return ErrNativeSourceFrameUnavailable
	}
	w.MatchingHistory = append(w.MatchingHistory, cloneNativeSourceMatchingPass(w.Matching))
	w.Matching = p
	return nil
}
