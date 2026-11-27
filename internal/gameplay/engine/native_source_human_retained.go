package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/goalpolicy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/replaycache"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Human Sort is allocation DATA only, never an executable Schedule checkpoint.
// The predecessor is retained independently and replayed before accepting it.
type NativeSourceHumanSort struct {
	Provenance     *NativeSourceHumanSortProvenance `json:"provenance,omitempty"`
	Callback       NativeSourceCallbackReference    `json:"callback"`
	PreviousDigest string                           `json:"previous_digest"`
	Checkpoint     passCheckpoint                   `json:"checkpoint"`
	Digest         string                           `json:"digest"`
}

func (p *NativeSourceHumanSort) UnmarshalJSON(raw []byte) error {
	// Decode with the native []byte field: encoding/json may defer a type
	// error there and still report a later nested decoder's error first.
	type fields NativeSourceHumanSort
	type plain struct {
		*fields
		Checkpoint []byte `json:"checkpoint"`
	}
	var next fields
	wire := plain{fields: &next}
	if err := decodeNativeGenesisShape(raw, &wire, nativeGenesisShapeFor(reflect.TypeFor[fields]())); err != nil {
		return err
	}
	next.Checkpoint = freezePassCheckpoint(wire.Checkpoint)
	*p = NativeSourceHumanSort(next)
	return nil
}
func cloneNativeSourceHumanSort(p *NativeSourceHumanSort) *NativeSourceHumanSort {
	if p == nil {
		return nil
	}
	next := *p
	next.Provenance = cloneNativeSourceHumanSortProvenance(p.Provenance)
	return &next
}
func newNativeSourceHumanSort(ctx context.Context, identity retail.ScheduleIdentity, input retail.AllocationInput, ref NativeSourceCallbackReference, previous string) (*NativeSourceHumanSort, error) {
	allocation, err := retail.SortAllocation(ctx, input)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(nativeSourceHumanAllocation{Identity: identity, Input: input, Allocation: allocation})
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	return &NativeSourceHumanSort{Callback: ref, PreviousDigest: previous, Checkpoint: freezePassCheckpoint(raw), Digest: hex.EncodeToString(sum[:])}, nil
}
func decodeNativeSourceHumanSort(ctx context.Context, p *NativeSourceHumanSort, identity retail.ScheduleIdentity) (nativeSourceHumanAllocation, error) {
	return decodeHumanSortInWindow(ctx, p, identity, nil)
}

// Archived BeginScheduler binds a later ProcessMatches pass, strictly between
// its own serial and the live FIFO frontier. Other callers bind an exact pass.
type humanSortPassWindow struct{ after, before uint64 }

func decodeHumanSortInWindow(ctx context.Context, p *NativeSourceHumanSort, identity retail.ScheduleIdentity, window *humanSortPassWindow) (nativeSourceHumanAllocation, error) {
	read, err := readHumanSortInWindow(ctx, p, identity, window)
	return read.owned(), err
}

func (w *humanSortPassWindow) matches(actual, expected retail.ScheduleIdentity) bool {
	if w != nil {
		expected.Pass = actual.Pass
		if expected.Pass <= w.after || expected.Pass >= w.before {
			return false
		}
	}
	return actual == expected
}

func readHumanSortInWindow(ctx context.Context, p *NativeSourceHumanSort, identity retail.ScheduleIdentity, window *humanSortPassWindow) (humanAllocationRead, error) {
	if p == nil {
		return humanAllocationRead{}, ErrNativeSourceFrameUnavailable
	}
	if ctx == context.Background() {
		if cp, hit := replaycache.LookupTiered(&humanSortReplays, p.Checkpoint.raw, p.Digest); hit {
			read := humanAllocationRead{replay: cp, cached: true}
			if !window.matches(cp.Identity, identity) {
				return read, ErrNativeSourceFrameUnavailable
			}
			return read, nil
		}
	}
	var cp nativeSourceHumanAllocation
	if err := decodeNativeGenesisObject(p.Checkpoint.bytes(), &cp); err != nil {
		return humanAllocationRead{replay: cp}, err
	}
	// Preserve the pass-window check before canonical encoding on misses.
	if window != nil {
		identity.Pass = cp.Identity.Pass
		if identity.Pass <= window.after || identity.Pass >= window.before {
			return humanAllocationRead{replay: cp}, ErrNativeSourceFrameUnavailable
		}
	}
	raw, err := json.Marshal(cp)
	if err != nil {
		return humanAllocationRead{replay: cp}, err
	}
	sum := sha256.Sum256(raw)
	if cp.Identity != identity || string(raw) != p.Checkpoint.raw || hex.EncodeToString(sum[:]) != p.Digest {
		return humanAllocationRead{replay: cp}, ErrNativeSourceFrameUnavailable
	}
	allocation, err := retail.SortAllocation(ctx, cp.Input)
	if err != nil {
		return humanAllocationRead{replay: cp}, err
	}
	if !reflect.DeepEqual(allocation, cp.Allocation) {
		return humanAllocationRead{replay: cp}, ErrNativeSourceFrameUnavailable
	}
	if ctx == context.Background() && humanSortReplays.Eligible(p.Checkpoint.bytes(), p.Digest) {
		humanSortReplays.Put(p.Checkpoint.bytes(), p.Digest, cp)
		return humanAllocationRead{replay: cp, cached: true}, nil
	}
	return humanAllocationRead{replay: cp}, nil
}

func nativeSourceRetainedHumanBegin(ctx context.Context, state State, actor string, w *NativeSourceSchedulerWork, ref NativeSourceCallbackReference, r *rules.RuntimeRules) (nativeSourceHumanAllocation, error) {
	return newNativeSchedulerReferenceValidator(state, actor, r).retainedHumanBegin(ctx, w, ref)
}

func (v *nativeSchedulerReferenceValidator) retainedHumanBegin(ctx context.Context, w *NativeSourceSchedulerWork, ref NativeSourceCallbackReference) (nativeSourceHumanAllocation, error) {
	read, err := v.readRetainedHumanBegin(ctx, w, ref)
	return read.owned(), err
}

func (v *nativeSchedulerReferenceValidator) readRetainedHumanBegin(ctx context.Context, w *NativeSourceSchedulerWork, ref NativeSourceCallbackReference) (humanAllocationRead, error) {
	state, actor := v.state, v.actor
	var zero humanAllocationRead
	player, known := playerByIDValue(state, actor)
	if !known || player.Controller != ControllerHuman || w == nil || w.Matching == nil || !w.Matching.Human || ref.Callback != NativeSourceCallbackBeginScheduler || ref.EventKind != NativeSourceEventBeginScheduler || ref.Actor != actor || ref.EventActor != actor || ref.SubjectID != "" || ref.MatchCycle != 0 || ref.FrameStage != NativeSourceStageCallback {
		return zero, ErrNativeSourceTurnCallbacksUnavailable
	}
	if err := v.validateMatchingReference(w.Matching); err != nil {
		return zero, err
	}
	old := w.Matching.Callback
	if ref.PlayerRound != old.PlayerRound+1 || ref.ParticipantInvocation != old.ParticipantInvocation+1 || ref.FrameTurn < old.FrameTurn || ref.FrameGeneration <= old.FrameGeneration || ref.EventSerial <= old.EventSerial || ref.NativeIdentityHash != old.NativeIdentityHash || ref.RulesHash != old.RulesHash || ref.ProgramHash != old.ProgramHash {
		return zero, ErrNativeSourceFrameUnavailable
	}
	return v.readHumanPass(ctx, w.Matching, nativeSourceMatchingIdentity(state, actor, old))
}

// Source Sort retains cached strength and plan agent order from the actual old
// allocation. Only ProcessSquadChanges/ResetSquadExecution may update flags.
func nativeSourceHumanSortPreservesPredecessor(prior, sorted nativeSourceHumanAllocation) bool {
	if sorted.Input.ResetPrior || sorted.Input.PriorDemand != nil || !reflect.DeepEqual(sorted.Input.Initial, prior.Allocation.Committed) || !reflect.DeepEqual(sorted.Input.Previous, prior.Allocation.Plans) || len(sorted.Allocation.Committed) != 0 || len(sorted.Allocation.StrengthWrites) != 0 {
		return false
	}
	squads := slices.Clone(prior.Input.Squads)
	for i := range squads {
		squads[i].Agents = slices.Clone(prior.Input.Squads[i].Agents)
	}
	for i := range squads {
		for j := range squads[i].Agents {
			a := &squads[i].Agents[j]
			for _, write := range prior.Allocation.StrengthWrites {
				if write.AgentID == a.ID {
					if a.Strength != write.Before {
						return false
					}
					a.Strength = write.After
				}
			}
			a.Executable = true
			a.NeedsOrders = true
		}
	}
	return reflect.DeepEqual(squads, sorted.Input.Squads)
}

// Project exactly the prior commitments released by this Begin's goal
// removal; archived plans remain immutable and foreign/later receipts do not
// authorize dropping any predecessor plan.
func nativeSourceHumanPriorAfterGoalRemovals(prior nativeSourceHumanAllocation, w *NativeSourceSchedulerWork, digest string, ref NativeSourceCallbackReference, retained []NativeSourceGoal) (nativeSourceHumanAllocation, error) {
	if len(w.GoalRemovals) > maxNativeSourceGoals {
		return prior, ErrNativeSourceFrameUnavailable
	}
	removed := map[string]bool{}
	for _, entry := range w.GoalRemovals {
		if entry.PreviousDigest != digest {
			continue
		}
		if entry.Callback != ref || removed[entry.GoalID] || !slices.ContainsFunc(prior.Allocation.Plans, func(p retail.AllocationPlan) bool { return p.GoalID == entry.GoalID }) {
			return prior, ErrNativeSourceFrameUnavailable
		}
		removed[entry.GoalID] = true
	}
	if len(removed) > 0 {
		for _, goal := range retained {
			if removed[nativeSourceGoalAllocationID(goal)] {
				return prior, ErrNativeSourceFrameUnavailable
			}
		}
		prior.Allocation.Plans = slices.DeleteFunc(slices.Clone(prior.Allocation.Plans), func(p retail.AllocationPlan) bool { return removed[p.GoalID] })
		prior.Allocation.Committed = slices.DeleteFunc(slices.Clone(prior.Allocation.Committed), func(c retail.Commitment) bool { return removed[c.GoalID] })
	}
	return prior, nil
}

func (s *nativeSourceResolutionSession) sortNativeSourceRetainedHuman(ref NativeSourceCallbackReference, policies *goalpolicy.OriginalGoalPolicies, strategy *rules.OriginalAIEffectiveRecord) error {
	if !s.processing {
		return ErrNativeSourceFrameUnavailable
	}
	if err := ValidateNativeSourceCallbackReference(*s.state, ref, NativeSourceCallbackBeginScheduler, s.actor); err != nil {
		return err
	}
	player, _ := playerByIDValue(*s.state, s.actor)
	slot := &s.state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex]
	w := slot.Work
	prior, err := nativeSourceRetainedHumanBegin(s.ctx, *s.state, s.actor, w, ref, s.runtime)
	if err != nil {
		return err
	}
	prior, err = nativeSourceHumanPriorAfterGoalRemovals(prior, w, w.Matching.Digest, ref, slot.Goals)
	if err != nil {
		return err
	}
	input, err := s.nativeSourceHumanSortInput(slot, policies, strategy)
	if err != nil {
		return err
	}
	input.Initial = prior.Allocation.Committed
	input.Previous = prior.Allocation.Plans
	identity := nativeSourceMatchingIdentity(*s.state, s.actor, ref)
	// Private ephemeral Sort precedes queue insertion. Its identity is finalized
	// from the actual inserted event, never permission from a guessed serial.
	identity.Pass = ref.EventSerial
	sorted, err := newNativeSourceHumanSort(s.ctx, identity, input, ref, w.Matching.Digest)
	if err != nil {
		return err
	}
	cp, err := decodeNativeSourceHumanSort(s.ctx, sorted, identity)
	if err != nil {
		return err
	}
	if !nativeSourceHumanSortPreservesPredecessor(prior, cp) {
		return ErrNativeSourceFrameUnavailable
	}
	provenance, err := s.observeNativeSourceHumanSort(ref, slot)
	if err != nil {
		return err
	}
	if err := validateNativeSourceHumanSortProvenance(s.ctx, *s.state, s.actor, provenance, ref, input, s.runtime); err != nil {
		return fmt.Errorf("human Sort Begin producer replay: %w", err)
	}
	sorted.Provenance = provenance
	if w.HumanSort != nil {
		if len(w.HumanSortHistory) >= maxNativeSourceGoals {
			return ErrNativeSourceFrameUnavailable
		}
		archived, err := ArchiveNativeSourceHumanSort(cloneNativeSourceHumanSort(w.HumanSort))
		if err != nil {
			return err
		}
		w.HumanSortHistory = append(w.HumanSortHistory, archived)
	}
	w.HumanSort = sorted
	w.Matches = nativeSourceKnownPlans(cp.Allocation.Plans)
	w.CommittedAgents = int32(len(cp.Allocation.Committed))
	for id := range w.PrunedCounts {
		w.PrunedCounts[id] = 0
	}
	for _, id := range cp.Allocation.PrunedGoalIDs {
		for _, g := range input.Goals {
			if id == g.ID {
				w.PrunedCounts[g.TypeID]++
			}
		}
	}
	return nil
}

func (s *nativeSourceResolutionSession) nativeSourceHumanSortInput(slot *NativeSourceSchedulerSlot, policies *goalpolicy.OriginalGoalPolicies, strategy *rules.OriginalAIEffectiveRecord) (retail.AllocationInput, error) {
	cities, err := SourceActorCityRoster(*s.state, s.actor)
	if err != nil {
		return retail.AllocationInput{}, err
	}
	budgets, err := strategy.Goals()
	if err != nil {
		return retail.AllocationInput{}, err
	}
	input := retail.AllocationInput{Cities: len(cities), Budgets: budgets, Squads: slot.Work.Squads}
	if len(slot.Work.Squads) > 1 || len(slot.Goals) > 1 {
		program, err := s.runtime.NativeController.Program()
		if err != nil {
			return input, err
		}
		for i := range slot.Goals {
			g := &slot.Goals[i]
			if g.Evaluation != nil && g.Evaluation.PriorityBounds != nil && g.Evaluation.Settlement != nil {
				d, known := policies.Goal(g.TypeID)
				if !known {
					return input, ErrNativeSourceFrameUnavailable
				}
				decision, err := nativeSourceSettlementDecision(g.Evaluation.Settlement, d, program)
				if err != nil {
					return input, err
				}
				g.Evaluation.SettlementDecision = decision
			}
		}
	}

	explore := nativeExploreBids{ctx: s.ctx, state: s.state, actor: s.actor, runtime: s.runtime}
	for _, g := range slot.Goals {
		if nativeSourceUnrankedGoal(g) {
			continue
		}
		d, known := policies.Goal(g.TypeID)
		priority, ok := nativeSourcePriorityFloor(g)
		if !known || !ok || nativeSourceDecisionNeeded(g) == nil {
			return input, ErrNativeSourceTurnCallbacksUnavailable
		}
		input.Goals = append(input.Goals, retail.AllocationGoal{ID: nativeSourceGoalAllocationID(g), TypeID: g.TypeID, Sequence: g.Sequence, TypeOrder: uint32(g.TypeIndex), Priority: retail.Utility(priority), RequiredClass: d.RequiredClass, Needed: *nativeSourceDecisionNeeded(g), Incremental: d.Incremental})
		if priority == int64(retail.BadUtility) {
			continue
		}
		for _, squad := range input.Squads {
			var bid retail.AllocationBid
			var fresh retail.AllocationStrength
			if g.Evaluation.Explore != nil {
				bid, fresh, err = explore.bid(g, squad, d, strategy)
			} else if g.Evaluation.Settlement != nil {
				bid, fresh, err = nativeSourceSettlementBid(s.ctx, *s.state, s.actor, g, squad, d, strategy, s.runtime)
			} else {
				bid, fresh, err = nativeSourceCityBid(s.ctx, *s.state, s.actor, g, squad, d, strategy, s.runtime)
			}
			if err != nil {
				return input, err
			}
			input.Bids = append(input.Bids, bid)
			if fresh.AgentID != "" {
				seen := false
				for _, old := range input.FreshStrengths {
					if old.AgentID == fresh.AgentID {
						if old.Strength != fresh.Strength {
							return input, ErrNativeSourceFrameUnavailable
						}
						seen = true
					}
				}
				if !seen {
					input.FreshStrengths = append(input.FreshStrengths, fresh)
				}
			}
		}
	}
	return input, nil
}

func nativeSourceHumanSortPending(w *NativeSourceSchedulerWork) bool {
	return w != nil && w.HumanSort != nil && w.Matching != nil && w.Matching.Human && w.HumanSort.Callback.FrameGeneration > w.Matching.Callback.FrameGeneration
}

func nativeSourceHumanSortedWaiting(state State, actor string, w *NativeSourceSchedulerWork, ref NativeSourceCallbackReference) bool {
	player, known := playerByIDValue(state, actor)
	if !known || player.Controller != ControllerHuman || w == nil || w.HumanSort == nil || w.Matching == nil || !w.Matching.Human || w.HumanSort.PreviousDigest != w.Matching.Digest || w.CommittedAgents != 0 {
		return false
	}
	base := w.HumanSort.Callback
	return base.Actor == actor && base.EventActor == actor && base.EventKind == NativeSourceEventBeginScheduler && base.Callback == NativeSourceCallbackBeginScheduler && ref.Version == base.Version && ref.Actor == actor && ref.EventActor == actor && ref.EventKind == NativeSourceEventProcessMatches && ref.FrameStage == NativeSourceStageCallback && ref.SubjectID == "" && ref.MatchCycle == 0 && ref.EventSerial > base.EventSerial && ref.FrameGeneration > base.FrameGeneration && ref.PlayerRound == base.PlayerRound && ref.ParticipantInvocation == base.ParticipantInvocation && ref.FrameTurn == base.FrameTurn && ref.NativeIdentityHash == base.NativeIdentityHash && ref.RulesHash == base.RulesHash && ref.ProgramHash == base.ProgramHash && ((ref.Callback == NativeSourceCallbackProcessSquadChanges && ref.CallbackOrdinal == 0) || (ref.Callback == NativeSourceCallbackMatchResources && ref.CallbackOrdinal == 1))
}

func validateNativeSourceHumanSort(ctx context.Context, state State, actor string, w *NativeSourceSchedulerWork, r *rules.RuntimeRules) (nativeSourceHumanAllocation, error) {
	read, err := newNativeSchedulerReferenceValidator(state, actor, r).humanSort(ctx, w)
	return read.owned(), err
}
func (refs *nativeSchedulerReferenceValidator) humanSort(ctx context.Context, w *NativeSourceSchedulerWork) (humanAllocationRead, error) {
	var zero humanAllocationRead
	p := w.HumanSort
	if p == nil || w.Sort != nil {
		return zero, ErrNativeSourceFrameUnavailable
	}
	links, err := nativeSourceHumanSortHistoryLinks(w)
	if err != nil || len(links) == 0 {
		return zero, ErrNativeSourceFrameUnavailable
	}
	link := links[len(links)-1]
	return refs.humanSortTransition(ctx, w, p, link.previous, link.next)
}

// Explicit predecessor/successor DATA avoids rebinding archived Sort to today's
// Matching. Only a nil successor may consult the actual current waiting event.
func (refs *nativeSchedulerReferenceValidator) humanSortTransition(ctx context.Context, w *NativeSourceSchedulerWork, p *NativeSourceHumanSort, previous, next *NativeSourceMatchingPass) (humanAllocationRead, error) {
	state, actor, r := refs.state, refs.actor, refs.runtime
	var zero humanAllocationRead
	if p == nil || previous == nil || p.PreviousDigest != previous.Digest {
		return zero, ErrNativeSourceFrameUnavailable
	}
	if err := refs.validate(p.Callback); err != nil {
		return zero, err
	}
	shadow := NativeSourceSchedulerWork{Matching: previous}
	predecessor, err := refs.readRetainedHumanBegin(ctx, &shadow, p.Callback)
	if err != nil {
		return zero, err
	}
	if p.Provenance == nil {
		return zero, ErrNativeSourceFrameUnavailable
	}
	// Historical comparisons are read-only. The removal projection copies
	// any slices it filters; neither the caller nor the successor owns this replay.
	prior, err := nativeSourceHumanPriorAfterGoalRemovals(predecessor.replay, w, previous.Digest, p.Callback, p.Provenance.Goals)
	if err != nil {
		return zero, err
	}
	identity := nativeSourceMatchingIdentity(state, actor, p.Callback)
	read, err := readHumanSortInWindow(ctx, p, identity, &humanSortPassWindow{p.Callback.EventSerial, state.NativeSourceTurn.Events.NextSerial})
	if err != nil {
		return zero, err
	}
	cp := read.replay
	identity = cp.Identity
	if !nativeSourceHumanSortPreservesPredecessor(prior, cp) {
		return zero, ErrNativeSourceFrameUnavailable
	}
	if err := refs.humanSortProvenance(ctx, p.Provenance, p.Callback, cp.Input); err != nil {
		return zero, err
	}
	if next == nil {
		// Events carry actor/round, while invocation belongs to the selected
		// participant cursor. Waiting DATA must bind both actual namespaces.
		cursor, err := nativeParticipantCursorFor(state, actor, r)
		if err != nil || cursor == nil || cursor.SourceRound == nil || *cursor.SourceRound != p.Callback.PlayerRound || cursor.Invocation != p.Callback.ParticipantInvocation {
			return zero, ErrNativeSourceFrameUnavailable
		}
		pass, err := nativeSourceHumanSortWaitingPass(state, p.Callback)
		if err != nil || pass != cp.Identity.Pass {
			return zero, ErrNativeSourceFrameUnavailable
		}
	} else {
		if !next.Human || next.Callback.FrameGeneration <= p.Callback.FrameGeneration || next.Callback.PlayerRound != p.Callback.PlayerRound || next.Callback.ParticipantInvocation != p.Callback.ParticipantInvocation || next.Callback.FrameTurn != p.Callback.FrameTurn || next.Callback.MatchCycle != 0 || next.Callback.EventSerial != identity.Pass {
			return zero, ErrNativeSourceFrameUnavailable
		}
		// Provenance replay polls its context. A caller-provided Err may have
		// changed the actor since admission of the predecessor.
		if ctx != context.Background() {
			refs = newNativeSchedulerReferenceValidator(state, actor, r)
		}
		if err := refs.validateMatchingReference(next); err != nil {
			return zero, err
		}
		matched, err := refs.readHumanPass(ctx, next, identity)
		if err != nil {
			return zero, err
		}
		if !matched.sameInput(cp.Input) {
			return zero, ErrNativeSourceFrameUnavailable
		}
	}
	return read, nil
}

func (s *nativeSourceResolutionSession) prepareNativeSourceHumanSortedMatch(ref NativeSourceCallbackReference, b *matchingPrefixAdmission) (bool, error) {
	if !s.processing {
		return false, ErrNativeSourceFrameUnavailable
	}
	if err := b.checkMatchResources(s, ref); err != nil {
		return false, err
	}
	player, _ := playerByIDValue(*s.state, s.actor)
	slot := &s.state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex]
	w := slot.Work
	if !nativeSourceHumanSortedWaiting(*s.state, s.actor, w, ref) {
		return false, ErrNativeSourceFrameUnavailable
	}
	cp, err := validateNativeSourceHumanSort(s.ctx, *s.state, s.actor, w, s.runtime)
	if err != nil {
		return false, err
	}
	if cp.Identity != nativeSourceMatchingIdentity(*s.state, s.actor, ref) || !reflect.DeepEqual(cp.Input.Squads, w.Squads) || !reflect.DeepEqual(nativeSourceKnownPlans(cp.Allocation.Plans), w.Matches) {
		return false, ErrNativeSourceFrameUnavailable
	}
	pass, err := newNativeSourceHumanMatching(s.ctx, cp.Identity, cp.Input, ref)
	if err != nil {
		return false, err
	}
	matched, err := decodeNativeSourceHumanMatching(s.ctx, pass, cp.Identity)
	if err != nil {
		return false, err
	}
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
	// Only the genuine current callback may consume the retained inputs. This
	// fresh comparison is independent of historical observation replay.
	live, err := s.nativeSourceHumanSortInput(slot, policies, strategy)
	if err != nil {
		return false, err
	}
	live.Initial, live.Previous = cp.Input.Initial, cp.Input.Previous
	if !equalSortAllocationInput(live, cp.Input) {
		return false, ErrNativeSourceFrameUnavailable
	}
	if err := s.validateNativeSourceHumanAllocationGoals(slot.Goals, matched, policies, strategy); err != nil {
		return false, err
	}
	if len(w.MatchingHistory) >= maxNativeSourceGoals {
		return false, ErrNativeSourceFrameUnavailable
	}
	w.MatchingHistory = append(w.MatchingHistory, cloneNativeSourceMatchingPass(w.Matching))
	w.Matching = pass
	// Prune counters already belong to this Begin's Sort, not a second pass.
	w.Matches = nativeSourceKnownPlans(matched.Allocation.Plans)
	w.CommittedAgents = int32(len(matched.Allocation.Committed))
	for _, write := range matched.Allocation.StrengthWrites {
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
	return false, nil
}

func (s *nativeSourceResolutionSession) validateNativeSourceHumanAllocationGoals(goals []NativeSourceGoal, cp nativeSourceHumanAllocation, policies *goalpolicy.OriginalGoalPolicies, strategy *rules.OriginalAIEffectiveRecord) error {
	for _, goal := range goals {
		if !nativeSourceUnrankedGoal(goal) {
			continue
		}
		if len(cp.Allocation.Committed) != len(cp.Input.Squads) {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		ceiling := retail.MaxUtility
		for _, plan := range cp.Allocation.Plans {
			for _, c := range cp.Allocation.Committed {
				if c.GoalID == plan.GoalID && c.AgentID == plan.SquadID {
					ceiling = min(ceiling, plan.Utility)
				}
			}
		}
		d, known := policies.Goal(goal.TypeID)
		if !known {
			return ErrNativeSourceFrameUnavailable
		}
		below, err := nativeSourceUnknownGoalBelow(goal, ceiling, d, strategy, s.state.Topology.Width, s.state.Topology.Height)
		if err != nil {
			return err
		}
		if !below {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	if cp.Allocation.ReleasedGoalID != "" || cp.Allocation.HighestUndercommitted != retail.BadUtility {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	return nil
}
