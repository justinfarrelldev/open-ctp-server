package engine

import (
	"context"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/goalpolicy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// NativeSourceMatchingPass is actual source allocation/task DATA. Neither its
// hash nor its pending task admits a physical body. The original engine request,
// locked factory and old-work CAS remain necessary at every command boundary.
type NativeSourceMatchingPass struct {
	Batch           *NativeSourceMoveBatch            `json:"move_batch,omitempty"`
	NoMatch         bool                              `json:"no_match,omitempty"`
	Paired          *NativeSourcePairedMatch          `json:"paired,omitempty"`
	RuinFollowup    *NativeSourceRuinFollowup         `json:"ruin_followup,omitempty"`
	Completion      *NativeSourceMatchingCompletion   `json:"completion,omitempty"`
	NoActionTail    *NativeSourceMatchingNoActionTail `json:"no_action_tail,omitempty"`
	Human           bool                              `json:"human,omitempty"`
	Move            *NativeSourceMatchedMove          `json:"move,omitempty"`
	ClearOnly       *NativeSourceMatchedClear         `json:"clear_only,omitempty"`
	SelectionBounds *NativeSourcePriorityBounds       `json:"selection_bounds,omitempty"`
	Founding        *NativeSourceMatchedFounding      `json:"founding,omitempty"`
	Callback        NativeSourceCallbackReference     `json:"callback"`
	// Exact component bytes, encoded as base64 so PostgreSQL JSONB cannot
	// reorder their keys and invalidate the scheduler's canonical digest.
	Checkpoint passCheckpoint `json:"checkpoint"`
	Digest     string         `json:"digest"`
}

func (p *NativeSourceMatchingPass) UnmarshalJSON(raw []byte) error {
	// Decode with the native []byte field: encoding/json may defer a type
	// error there and still report a later nested decoder's error first.
	type fields NativeSourceMatchingPass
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
	*p = NativeSourceMatchingPass(next)
	return nil
}
func cloneNativeSourceMatchingPass(p *NativeSourceMatchingPass) *NativeSourceMatchingPass {
	if p == nil {
		return nil
	}
	next := *p
	next.Batch = cloneNativeSourceMoveBatch(p.Batch)
	next.Paired = cloneNativeSourcePairedMatch(p.Paired)
	next.RuinFollowup = cloneNativeSourceRuinFollowup(p.RuinFollowup)
	next.Completion = cloneNativeSourceMatchingCompletion(p.Completion)
	next.NoActionTail = cloneNativeSourceMatchingNoActionTail(p.NoActionTail)
	next.Move = cloneNativeSourceMatchedMove(p.Move)
	next.ClearOnly = copyMapValue(p.ClearOnly)
	if next.ClearOnly != nil {
		next.ClearOnly.BeforeCheckpoint = append([]byte(nil), p.ClearOnly.BeforeCheckpoint...)
		next.ClearOnly.ClearCallback = copyMapValue(p.ClearOnly.ClearCallback)
	}
	next.SelectionBounds = copyMapValue(p.SelectionBounds)
	next.Founding = copyMapValue(p.Founding)
	if next.Founding != nil {
		next.Founding.ClearCallback = copyMapValue(p.Founding.ClearCallback)
		next.Founding.OrderCallback = copyMapValue(p.Founding.OrderCallback)
	}
	return &next
}
func nativeSourceMatchingIdentity(state State, actor string, ref NativeSourceCallbackReference) retail.ScheduleIdentity {
	return retail.ScheduleIdentity{GameID: state.AIControl.GameID, PlayerID: actor, Turn: int64(ref.FrameTurn), RulesVersion: state.Rules.Version, RulesHash: state.Rules.ContentHash, AIHash: state.AIControl.CatalogHash, Pass: ref.EventSerial}
}
func validateNativeSourceMatchingReference(state State, actor string, p *NativeSourceMatchingPass, r *rules.RuntimeRules) error {
	return newNativeSchedulerReferenceValidator(state, actor, r).validateMatchingReference(p)
}

func (v *nativeSchedulerReferenceValidator) validateMatchingReference(p *NativeSourceMatchingPass) error {
	state, actor := v.state, v.actor
	if p == nil || state.AIControl == nil || p.Human && p.Paired != nil {
		return ErrNativeSourceFrameUnavailable
	}
	if p.NoActionTail != nil {
		player, known := playerByIDValue(state, actor)
		if p.Human || !known || player.Controller != ControllerAI || (p.Move == nil && p.Founding == nil && p.ClearOnly == nil) {
			return ErrNativeSourceFrameUnavailable
		}
	}
	ref := p.Callback
	ordinal, known := nativeSourceCallbackOrdinal(NativeSourceEventProcessMatches, NativeSourceCallbackMatchResources)
	present, err := v.resolveCursor()
	if err != nil {
		return err
	}
	if !known || ref.Version != rules.NativeSourceEventsVersion || ref.EventKind != NativeSourceEventProcessMatches || ref.Callback != NativeSourceCallbackMatchResources || ref.CallbackOrdinal != ordinal || ref.Actor != actor || ref.EventActor != actor || ref.SubjectID != "" || ref.FrameStage != NativeSourceStageCallback || ref.RulesHash != state.Rules.ContentHash || ref.ProgramHash != state.AIControl.CatalogHash || !present || ref.NativeIdentityHash != v.identity || ref.PlayerRound < 1 || ref.PlayerRound > v.round || ref.FrameTurn < 1 || ref.FrameTurn > state.Phase.Turn || ref.ParticipantInvocation == 0 || ref.ParticipantInvocation > v.invocation || ref.EventSerial == 0 || ref.EventSerial >= state.NativeSourceTurn.Events.NextSerial || ref.FrameGeneration == 0 || ref.FrameGeneration > state.NativeSourceTurn.Generation || ref.MatchCycle < 0 || ref.MatchCycle >= 8 {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}
func nativeSourceMatchingSchedule(ctx context.Context, state State, actor string, p *NativeSourceMatchingPass, r *rules.RuntimeRules) (*retail.Schedule, error) {
	return newNativeSchedulerReferenceValidator(state, actor, r).matchingSchedule(ctx, p)
}

func (v *nativeSchedulerReferenceValidator) matchingSchedule(ctx context.Context, p *NativeSourceMatchingPass) (*retail.Schedule, error) {
	id, err := v.matchingScheduleIdentity(p)
	if err != nil {
		return nil, err
	}
	return retail.OpenSchedule(ctx, p.Checkpoint.raw, p.Digest, id)
}

func (v *nativeSchedulerReferenceValidator) matchingScheduleIdentity(p *NativeSourceMatchingPass) (retail.ScheduleIdentity, error) {
	if err := v.validateMatchingReference(p); err != nil {
		return retail.ScheduleIdentity{}, err
	}
	if p.Human {
		return retail.ScheduleIdentity{}, ErrNativeSourceFrameUnavailable
	}
	return nativeSourceMatchingIdentity(v.state, v.actor, p.Callback), nil
}

func (v *nativeSchedulerReferenceValidator) matchingCheckpoint(ctx context.Context, p *NativeSourceMatchingPass) (retail.ScheduleCheckpoint, error) {
	id, err := v.matchingScheduleIdentity(p)
	if err != nil {
		return retail.ScheduleCheckpoint{}, err
	}
	return retail.DecodeScheduleCheckpoint(ctx, p.Checkpoint.raw, p.Digest, id)
}
func nativeSourceGoalAllocationID(goal NativeSourceGoal) string {
	return "native-goal-" + strconv.FormatUint(goal.Sequence, 10)
}

// Unknown goals are NOT assigned BAD/zero priority. The first positive task may
// precede them only when a conservative bound proves they cannot sort ahead of
// it. In particular unseen exploration cannot silently disappear from a tie.
func nativeSourceUnknownGoalBelow(goal NativeSourceGoal, ceiling retail.Utility, definition goalpolicy.OriginalGoalPolicy, strategy *rules.OriginalAIEffectiveRecord, width, height int) (bool, error) {
	if nativeSourceFieldGoal(goal) {
		return true, nil
	} // field reinforcement uses only resources left after ordinary matching
	if !nativeSourceUnrankedGoal(goal) || definition.Targets != retail.GoalTargetUnexplored {
		return false, nil
	}
	elements, err := strategy.Goals()
	if err != nil {
		return false, err
	}
	for _, e := range elements {
		if e.GoalID != goal.TypeID {
			continue
		}
		w := definition.PriorityWeights(retail.Utility(e.Priority))
		upper := float64(w.Priority)
		for _, bonus := range []retail.Utility{w.Threat, w.EnemyValue, w.AlliedValue, w.Power, w.ChokePoint, w.Unexplored, definition.ThreatenBonus, definition.ObsoleteArmyBonus, definition.TrespassingArmyBonus} {
			if bonus > 0 {
				upper += float64(bonus)
			}
		}
		// This exceeds every native flat/wrapped MapPoint cell distance; using a
		// larger PUBLIC bound is safe, whereas a guessed center would not be.
		maximumDistance := 2 * (float64(width) + float64(height))
		factor, present := strategy.Scalar("DistanceModifierFactor")
		if !present {
			return false, nil
		}
		distanceModifier, err := strconv.ParseInt(factor, 10, 32)
		if err != nil {
			return false, err
		}
		// Source matching adds eta*factor + distance. A nonpositive factor
		// bounds that whole term by public maximumDistance. A positive factor
		// needs a joined current minimum-movement bound, not a guessed ETA.
		if distanceModifier > 0 {
			return false, nil
		}
		upper += maximumDistance
		for _, weight := range []retail.Utility{w.DistanceHome, w.DistanceEnemy} {
			if weight > 0 {
				upper += maximumDistance * float64(weight)
			}
		}
		if math.IsNaN(upper) || math.IsInf(upper, 0) {
			return false, ErrNativeSourceFrameUnavailable
		}
		return upper < float64(ceiling), nil
	}
	return false, ErrNativeSourceFrameUnavailable
}

// Settlement bids use an owned singleton and a currently observed neutral
// site. A distant site needs a complete observed path and an affordable next
// step. The ordinary body still revalidates the task/site under the lock.
func nativeSourceSettlementBid(ctx context.Context, state State, actor string, goal NativeSourceGoal, squad retail.AllocationSquad, definition goalpolicy.OriginalGoalPolicy, strategy *rules.OriginalAIEffectiveRecord, r *rules.RuntimeRules) (retail.AllocationBid, retail.AllocationStrength, error) {
	bid := retail.AllocationBid{GoalID: nativeSourceGoalAllocationID(goal), AgentID: squad.ID, Value: retail.BadUtility}
	var fresh retail.AllocationStrength
	priorityFloor, priorityKnown := nativeSourcePriorityFloor(goal)
	if !priorityKnown || definition.Order.ID != "ORDER_SETTLE" {
		return bid, fresh, ErrNativeSourceTurnCallbacksUnavailable
	}
	if !nativeSourceSettlementAgentCanBid(squad, definition.RequiredClass) {
		return bid, fresh, nil
	}
	army, known := armyByID(&state, squad.ID)
	if !known || len(army.UnitIDs) != 1 || !nativeArmyOrdersKnownEmpty(*army) {
		return bid, fresh, ErrNativeSourceTurnCallbacksUnavailable
	}
	unit, known := unitByID(state, army.UnitIDs[0])
	if !known || unit.OwnerID != actor || !validNativeUnitMovement(unit.NativeMovement) {
		return bid, fresh, ErrNativeSourceTurnCallbacksUnavailable
	}
	d, known := r.Unit(unit.TypeID)
	if !known || d.NativeSettlement == nil || d.OriginalClass == nil || d.TacticalClass == nil {
		return bid, fresh, ErrNativeSourceTurnCallbacksUnavailable
	}
	if unit.NativeMovement.Current <= 0 || !foundingUnitEligiblePrepared(&state, *unit, r, army) || !nativeSourceSettlementCapability(d.NativeSettlement, definition.Targets) || d.MaxFuel != 0 || d.TransportCapacity != 0 {
		return bid, fresh, nil
	}
	origin, originKnown := tileByID(state, unit.TileID)
	target, targetKnown := nativeSourceSettlementPosition(state, goal)
	if !originKnown || !targetKnown || unit.FirstMove == nil {
		return bid, fresh, ErrNativeSourceTurnCallbacksUnavailable
	}
	if origin.ID != target.ID {
		_, ready, err := nativeSourceSettlementApproach(ctx, state, *unit, *army, target, r)
		if err != nil || !ready {
			return bid, fresh, err
		}
	} else if target.OwnerID != "" || !nativeObservedFoundingSite(state, MovementSight(state, actor, true), actor, target) {
		return bid, fresh, nil
	}
	dx, dy := state.TileDelta(origin, target)
	distance := float64(dx)*float64(dx) + float64(dy)*float64(dy)
	// UnitData::CanPerformSpecialAction5803–5818 returns TRUE immediately
	// for FIRST_MOVE. That branch does not consume a missing cost getter or
	// fabricate action flags; later actions need the complete exact predicate.
	if !*unit.FirstMove {
		if err := validateNativeExecutingArmyReadiness(&state, unit, r); err != nil {
			return bid, fresh, err
		}
	}
	// Both actual instance and pinned type have capacity0. Noncarriers have
	// no cargo-list allocation (AI-018); do not require or synthesize a retained
	// carrier roster for a source-null noncarrier list.
	nation := nationForID(&state, nationForPlayer(state, actor))
	if nation == nil {
		return bid, fresh, ErrNativeSourceFrameUnavailable
	}
	obsolete := false
	for _, advance := range d.ObsoleteBy {
		obsolete = obsolete || containsString(nation.Advances, advance)
	}
	raw, present := strategy.Scalar("DistanceModifierFactor")
	if !present {
		return bid, fresh, ErrNativeSourceTurnCallbacksUnavailable
	}
	modifier, err := strconv.ParseInt(raw, 10, 32)
	if err != nil {
		return bid, fresh, err
	}
	value, err := retail.MatchingValue(retail.Utility(priorityFloor), retail.BidWeights{DistanceModifier: retail.Utility(modifier), Obsolete: definition.ObsoleteArmyBonus, Trespassing: definition.TrespassingArmyBonus}, retail.BidFacts{PretestPassed: true, IncursionAllowed: true, TargetOwner: -1, Special: squad.Agents[0].Class&retail.ClassSpecial != 0, Obsolete: obsolete, MinimumMovement: unit.NativeMovement.Current, SquaredDistance: distance})
	if err != nil {
		return bid, fresh, err
	}
	strength, err := nativeSourceArmyRawStrength(ctx, state, actor, army.ID, r)
	if err != nil {
		return bid, fresh, err
	}
	strength.Agents = int64(len(army.UnitIDs)) // CTPAgent248–283, not CTPAgent count.
	bid.Value = value
	fresh = retail.AllocationStrength{AgentID: army.ID, Strength: strength}
	return bid, fresh, nil
}

// Runs in the real current MatchResources handler, after squad processing. No
// constructor/class callback, caller receipt or read-only task grants authority.
func (s *nativeSourceResolutionSession) prepareNativeSourceMatchingPass() (bool, error) {
	trial, unchanged, err := s.ownedCallbackTrial()
	if err != nil {
		return false, err
	}
	positive, err := trial.prepareNativeSourceMatchingPassInTrial(nil, nil)
	if err != nil {
		return false, err
	}
	if err = unchanged(); err != nil {
		return false, err
	}
	*s.state = *trial.state
	s.clearOnlyPrepared = trial.clearOnlyPrepared
	return positive, nil
}

func (s *nativeSourceResolutionSession) prepareNativeSourceMatchingPassInTrial(retained *bool, b *matchingPrefixAdmission) (bool, error) {
	if retained != nil {
		*retained = false
	}
	if err := s.check(); err != nil {
		return false, err
	}
	if !s.processing {
		return false, ErrNativeSourceFrameUnavailable
	}
	player, _ := playerByIDValue(*s.state, s.actor)
	slot := s.state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex]
	// Only explicit read-only returns can transfer a normalized pass. A
	// coastal cancellation or any new producer (including sort) defaults
	// to the ordinary codec.
	noWrite := func() (bool, error) {
		if retained != nil && s.ctx == context.Background() && s.state.AIObservationTrace == nil {
			*retained = true
		}
		return false, nil
	}
	if w := slot.Work; w != nil && w.Coastal != nil {
		m := w.Coastal
		schedule, err := replayNativeSourceCoastalTender(s.ctx, m, nativeSourceMatchingIdentity(*s.state, s.actor, m.Callback))
		if err != nil {
			return false, err
		}
		t := schedule.Checkpoint().Pending
		if !coastalAssignmentLive(*s.state, s.actor, *m, slot.Goals, t.GoalID, t.AgentIDs[1]) {
			w.Coastal = nil
			retained = nil
		}
	}
	ranked := false
	for _, g := range slot.Goals {
		ranked = ranked || g.Evaluation != nil && (g.Evaluation.Settlement != nil || g.Evaluation.City != nil || g.Evaluation.Explore != nil || g.Evaluation.Hut != nil)
	}
	pendingHumanSort := nativeSourceHumanSortPending(slot.Work)
	if (!ranked && !pendingHumanSort) || (nativeSourceMatchingFounded(*s.state, s.actor, slot.Work) && slot.Work.TotalAgents == 0 && slot.Work.CommittedAgents == 0 && len(slot.Work.Squads) == 0 && len(slot.Work.NewSquads) == 0 && len(slot.Work.Matches) == 0) {
		return noWrite()
	}
	ref, err := s.matchCallbackWithAdmission(NativeSourceCallbackMatchResources, b)
	if err != nil {
		return false, err
	}
	if batchOwnsRound(slot.Work, ref) {
		return s.prepareMoveBatch(slot.Work, slot.Goals, ref)
	}
	if pendingHumanSort {
		// The last prior plan can disappear during Get_Invalid. The Sort is
		// still consumed by the exact cycle-zero Match, not skipped as empty.
		return s.prepareNativeSourceHumanSortedMatch(ref, b)
	}
	if nativeSourceHumanMatchingCycles(*s.state, s.actor, slot.Work, ref) {
		return noWrite()
	}
	if nativeSourceSortedWaiting(*s.state, s.actor, slot.Work, ref) {
		return s.prepareNativeSourceSortedMatch(ref, b)
	}
	if nativeSourceRuinPendingAt(slot.Work, ref) || nativeSourcePairedPendingAt(slot.Work, ref) {
		return true, nil
	}
	if nativeSourceMovedCycles(s.actor, slot.Work, ref) {
		if birth := nativeSourceRuinFollowupBirth(slot.Work, slot.Work.Matching); birth != nil {
			return s.prepareNativeSourceRuinFollowup(slot, ref)
		}
		return false, nil // the actual cycle must prove its retained traversal exhausted
	}
	if slot.Work != nil && slot.Work.Matching != nil && slot.Work.Matching.ClearOnly != nil && slot.Work.Matching.ClearOnly.ClearCallback != nil && slot.Work.Matching.Callback.PlayerRound == ref.PlayerRound && slot.Work.Matching.Callback.ParticipantInvocation == ref.ParticipantInvocation && ref.MatchCycle > slot.Work.Matching.Callback.MatchCycle {
		return false, nil // actual completed same-position task; continue real cycles
	}
	if slot.Work != nil && ref.MatchCycle > 0 && nativeSourceMatchingFounded(*s.state, s.actor, slot.Work) {
		return s.prepareNativeSourceRetainedFounding(ref)
	}
	previousEmpty := slot.Work != nil && slot.Work.Matching != nil && slot.Work.Matching.NoMatch
	if previousEmpty && slot.Work.Matching.Callback == ref {
		return false, nil
	}
	if slot.Work == nil || (slot.Work.Matching != nil && !nativeSourceMatchingRetired(slot.Work)) || (!previousEmpty && len(slot.Work.Matches) != 0) || slot.Work.CommittedAgents != 0 || len(slot.Work.NewSquads) != 0 || (ref.MatchCycle != 0 && !previousEmpty) {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	// The outer handler already owns both roots before any borrowed call.
	trial := s
	slot = trial.state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex]
	if previousEmpty {
		// The empty traversal issued no task or external reference. Replace
		// its quota snapshot instead of growing durable history every cycle.
		if err := retireNativeSourceNoMatch(s.ctx, *trial.state, s.actor, slot.Work, s.runtime); err != nil {
			return false, err
		}
		for id := range slot.Work.PrunedCounts {
			slot.Work.PrunedCounts[id] = 0
		}
	} else if slot.Work.Matching != nil {
		if err := archiveNativeSourceMatching(slot.Work, ref); err != nil {
			return false, err
		}
	}
	program, err := trial.runtime.NativeController.Program()
	if err != nil {
		return false, err
	}
	cursor, err := nativeParticipantCursorFor(*trial.state, s.actor, trial.runtime)
	if err != nil {
		return false, err
	}
	_, strategy, err := program.AdvanceRetainedStrategy(cursor.CurrentStrategy, nil)
	if err != nil {
		return false, err
	}
	policies, err := goalpolicy.CompileOriginalGoalPolicies(trial.ctx, program, goalpolicy.OrderPin{ContentHash: trial.state.Rules.ContentHash, OrderSchemaVersion: trial.runtime.OrderSchemaVersion, OrderSourceSHA256: trial.runtime.OrderSourceSHA256, Orders: trial.runtime.Orders})
	if err != nil {
		return false, err
	}
	budgets, err := strategy.Goals()
	if err != nil {
		return false, err
	}
	cityRoster, err := SourceActorCityRoster(*trial.state, s.actor)
	if err != nil {
		return false, err
	}
	input := retail.AllocationInput{Cities: len(cityRoster), Budgets: budgets, Squads: slot.Work.Squads}
	// Preserve whole-completion interval proofs for their supported singleton
	// family. Multiple ambiguous goals/squads use the disclosed observer policy.
	if len(slot.Work.Squads) > 1 || len(slot.Goals) > 1 {
		for i := range slot.Goals {
			g := &slot.Goals[i]
			if g.Evaluation != nil && g.Evaluation.PriorityBounds != nil && g.Evaluation.Settlement != nil {
				definition, known := policies.Goal(g.TypeID)
				if !known {
					return false, ErrNativeSourceFrameUnavailable
				}
				decision, err := nativeSourceSettlementDecision(g.Evaluation.Settlement, definition, program)
				if err != nil {
					return false, err
				}
				g.Evaluation.SettlementDecision = decision
			}
		}
	}
	var selectionBounds *NativeSourcePriorityBounds
	explore := nativeExploreBids{ctx: trial.ctx, state: trial.state, actor: s.actor, runtime: trial.runtime}
	for _, g := range slot.Goals {
		definition, known := policies.Goal(g.TypeID)
		if !known {
			return false, ErrNativeSourceFrameUnavailable
		}
		if nativeSourceUnrankedGoal(g) {
			continue // prove exclusion against the ACTUAL selected plan below
		}
		priorityFloor, priorityKnown := nativeSourcePriorityFloor(g)
		if g.Evaluation == nil || (g.Evaluation.Settlement == nil && g.Evaluation.City == nil && g.Evaluation.Explore == nil && g.Evaluation.Hut == nil) || nativeSourceDecisionNeeded(g) == nil || !priorityKnown || priorityFloor < int64(retail.BadUtility) {
			return false, ErrNativeSourceTurnCallbacksUnavailable
		}
		if g.Evaluation.PriorityBounds != nil && g.Evaluation.SettlementDecision == nil && g.Evaluation.CityDecision == nil {
			selectionBounds = copyMapValue(g.Evaluation.PriorityBounds)
		}
		input.Goals = append(input.Goals, retail.AllocationGoal{ID: nativeSourceGoalAllocationID(g), TypeID: g.TypeID, Sequence: g.Sequence, TypeOrder: uint32(g.TypeIndex), Priority: retail.Utility(priorityFloor), RequiredClass: definition.RequiredClass, Needed: *nativeSourceDecisionNeeded(g), Incremental: definition.Incremental})
		if priorityFloor == int64(retail.BadUtility) {
			continue
		} // real completed goal has no match
		for _, squad := range slot.Work.Squads {
			var bid retail.AllocationBid
			var fresh retail.AllocationStrength
			if g.Evaluation.Explore != nil {
				bid, fresh, err = explore.bid(g, squad, definition, strategy)
			} else if g.Evaluation.Hut != nil {
				bid, fresh, err = nativeSourceHutBid(trial.ctx, *trial.state, s.actor, g, squad, definition, strategy, trial.runtime)
			} else if g.Evaluation.City != nil {
				bid, fresh, err = nativeSourceCityBid(trial.ctx, *trial.state, s.actor, g, squad, definition, strategy, trial.runtime)
			} else {
				bid, fresh, err = nativeSourceSettlementBid(trial.ctx, *trial.state, s.actor, g, squad, definition, strategy, trial.runtime)
			}
			if err != nil {
				return false, err
			}
			input.Bids = append(input.Bids, bid)
			if fresh.AgentID == "" {
				continue
			}
			duplicate := false
			for _, old := range input.FreshStrengths {
				if old.AgentID == fresh.AgentID {
					if old.Strength != fresh.Strength {
						return false, ErrNativeSourceFrameUnavailable
					}
					duplicate = true
				}
			}
			if !duplicate {
				input.FreshStrengths = append(input.FreshStrengths, fresh)
			}
		}
	}
	// Bounded priority is not a fabricated scalar cache. This closed proof
	// requires exactly one known goal/squad and no unknown goal able to sort
	// above its WORST-case selected bid. Every possible center then produces
	// the identical goal, agent, commitment and order; ambiguous cases refuse.
	if selectionBounds != nil && (len(input.Goals) != 1 || len(input.Squads) != 1) {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	if player.Controller == ControllerHuman {
		pass, err := newNativeSourceHumanMatching(trial.ctx, nativeSourceMatchingIdentity(*trial.state, s.actor, ref), input, ref)
		if err != nil {
			return false, err
		}
		cp, err := decodeNativeSourceHumanMatching(trial.ctx, pass, nativeSourceMatchingIdentity(*trial.state, s.actor, ref))
		if err != nil {
			return false, err
		}
		if err := trial.validateNativeSourceHumanAllocationGoals(slot.Goals, cp, policies, strategy); err != nil {
			return false, err
		}
		pass.SelectionBounds = selectionBounds
		// No execution task is created, resolved or published for a HUMAN.
		slot.Work.Matching = pass
		if err := publishNativeSourceAllocation(slot.Work, input, cp.Allocation); err != nil {
			return false, err
		}
		return false, nil
	}
	schedule, err := retail.NewSchedule(trial.ctx, nativeSourceMatchingIdentity(*trial.state, s.actor, ref), input)
	if err != nil {
		return false, err
	}
	schedule, err = trial.preferBatchChild(schedule, slot.Work, slot.Goals, ref)
	if err != nil {
		return false, err
	}
	schedule, task, err := schedule.Next(trial.ctx)
	if err != nil {
		return false, err
	}
	if task == nil && nativeSourceNoMatchResult(schedule.Checkpoint()) {
		raw, digest, err := retail.EncodeSchedule(schedule)
		if err != nil {
			return false, err
		}
		slot.Work.Matching = &NativeSourceMatchingPass{NoMatch: true, Callback: ref, Checkpoint: freezePassCheckpoint(raw), Digest: digest}
		return false, publishNativeSourceAllocation(slot.Work, input, schedule.Checkpoint().Allocation)
	}
	if task == nil || !task.CanExecute || len(task.AgentIDs) != 1 {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	cp := schedule.Checkpoint()
	if err := nativeSourceProveSelectionIntervals(slot.Goals, cp, task); err != nil {
		return false, err
	}
	selectedUtility := retail.BadUtility
	for _, plan := range cp.Allocation.Plans {
		if plan.GoalID == task.GoalID && plan.SquadID == task.SquadID {
			selectedUtility = plan.Utility
			break
		}
	}
	for _, goal := range slot.Goals {
		if !nativeSourceUnrankedGoal(goal) {
			continue
		}
		definition, known := policies.Goal(goal.TypeID)
		if !known {
			return false, ErrNativeSourceFrameUnavailable
		}
		below, err := nativeSourceUnknownGoalBelow(goal, selectedUtility, definition, strategy, trial.state.Topology.Width, trial.state.Topology.Height)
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
	work := trial.state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex].Work
	work.Matching = &NativeSourceMatchingPass{SelectionBounds: selectionBounds, Callback: ref, Checkpoint: freezePassCheckpoint(raw), Digest: digest}
	if err := publishNativeSourceAllocation(work, input, cp.Allocation); err != nil {
		return false, err
	}
	if selectionBounds == nil {
		started, positive, err := s.startMoveBatch(work, slot.Goals, schedule, ref)
		if err != nil || started {
			return positive, err
		}
	}
	for _, g := range slot.Goals {
		if nativeSourceGoalAllocationID(g) == task.GoalID && g.Evaluation != nil && g.Evaluation.City != nil {
			s.clearOnlyPrepared = task.ID
		}
	}
	return true, nil
}

func validateNativeSourceMatchingWork(state State, actor string, work *NativeSourceSchedulerWork, r *rules.RuntimeRules) error {
	return newNativeSchedulerReferenceValidator(state, actor, r).validateMatchingWork(work)
}

func (refs *nativeSchedulerReferenceValidator) validateMatchingWork(work *NativeSourceSchedulerWork) error {
	return refs.validateMatchingWithWindows(work, schedulerMatchingWindows)
}
func (refs *nativeSchedulerReferenceValidator) validateMatchingWithWindows(work *NativeSourceSchedulerWork, windows closedMatchingWindows) error {
	state, actor, r := refs.state, refs.actor, refs.runtime
	if err := validateNativeSourceCoastalMission(state, actor, work, r); err != nil {
		return err
	}
	if work.HumanSort != nil {
		refs.humanReplay = new(slotHumanReplay)
		defer func() { refs.humanReplay = nil }()
	}
	validation := nativeMatchingWorkValidation{nativeSchedulerReferenceValidator: refs, work: work, retiredMoves: windows.retired}
	if err := validation.validateHistory(); err != nil {
		return err
	}
	if p := work.Matching; p != nil {
		count := 0
		if p.Move != nil {
			count++
		}
		if p.Founding != nil {
			count++
		}
		if p.ClearOnly != nil {
			count++
		}
		if count > 1 && !(count == 2 && p.Paired != nil && p.Founding != nil && p.Move != nil) {
			return fmt.Errorf("source matching has competing task writers")
		}
	}
	if work.Matching == nil {
		if work.Sort != nil || work.HumanSort != nil || len(work.Matches) != 0 || work.CommittedAgents != 0 {
			return fmt.Errorf("source matching has no actual writer")
		}
		return nil
	}
	if work.Matching.Human {
		if err := refs.validateMatchingReference(work.Matching); err != nil {
			return err
		}
		player, known := playerByIDValue(state, actor)
		if !known || player.Controller != ControllerHuman || work.Sort != nil {
			return ErrNativeSourceFrameUnavailable
		}
		read, err := refs.readHumanPass(context.Background(), work.Matching, nativeSourceMatchingIdentity(state, actor, work.Matching.Callback))
		if err != nil {
			return err
		}
		cp := read.replay // Bounds and plan comparisons only; never published.
		if b := work.Matching.SelectionBounds; b != nil {
			if b.Min > b.Max || b.Min <= int64(retail.BadUtility) || b.Max > int64(retail.MaxUtility) || len(cp.Input.Goals) != 1 || len(cp.Input.Squads) != 1 || int64(cp.Input.Goals[0].Priority) != b.Min {
				return ErrNativeSourceFrameUnavailable
			}
		}
		if cp.Allocation.ReleasedGoalID != "" || cp.Allocation.HighestUndercommitted != retail.BadUtility {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		if work.HumanSort == nil && !read.emptyPredecessor() {
			return ErrNativeSourceFrameUnavailable
		}
		projection := cp
		link := validation.currentHumanSort
		if link.next != nil {
			if err := windows.human.validate(refs, work, link); err != nil {
				return err
			}
		} else if work.HumanSort != nil {
			sorted, err := refs.humanSortTransition(context.Background(), work, link.sorted, link.previous, nil)
			if err != nil {
				return err
			}
			if nativeSourceHumanSortPending(work) {
				projection = sorted.replay
			}
		}
		if !reflect.DeepEqual(work.Matches, nativeSourceKnownPlans(projection.Allocation.Plans)) || int(work.CommittedAgents) != len(projection.Allocation.Committed) {
			return ErrNativeSourceFrameUnavailable
		}
		return nil
	}
	if work.HumanSort != nil {
		return ErrNativeSourceFrameUnavailable
	}
	cell := windows.current.cell(refs, work.Matching)
	if work.Sort == nil || work.Sort.Callback.FrameGeneration < work.Matching.Callback.FrameGeneration {
		if receipt := readClosedMove(cell, refs, work.Matching); receipt != nil {
			removedGoals, err := refs.goalRemovalSet(work)
			if err != nil {
				return err
			}
			if work.Sort != nil && !receipt.sort.matches(&validation) {
				if _, err := validation.sortSchedule(context.Background()); err != nil {
					return err
				}
			}
			return validateCurrentMatchProjection(work, removedGoals, receipt.plans, receipt.committed)
		}
	}
	cp, err := refs.matchingCheckpoint(context.Background(), work.Matching)
	if err != nil {
		return err
	}
	if bounds := work.Matching.SelectionBounds; bounds != nil {
		if bounds.Min > bounds.Max || bounds.Min <= int64(retail.BadUtility) || bounds.Max > int64(retail.MaxUtility) || len(cp.Input.Goals) != 1 || len(cp.Input.Squads) != 1 || int64(cp.Input.Goals[0].Priority) != bounds.Min {
			return fmt.Errorf("source bounded selection lost its single invariant task proof")
		}
	}
	removedGoals, err := refs.goalRemovalSet(work)
	if err != nil {
		return err
	}
	projection := cp
	if work.Sort != nil {
		sorted, err := validation.sortSchedule(context.Background())
		if err != nil {
			return err
		}
		if work.Sort.Callback.FrameGeneration > work.Matching.Callback.FrameGeneration {
			projection = sorted.Checkpoint()
		}
	}
	if work.Matching.Batch != nil {
		if err := validateNativeSourceMoveBatch(state, work, work.Matching, cp); err != nil {
			return err
		}
	} else if work.Matching.NoMatch {
		if err := validateNativeNoMatch(work.Matching, cp); err != nil {
			return err
		}
	} else if work.Matching.Completion != nil {
		if err := validation.validateCompletion(work.Matching); err != nil {
			return err
		}
	} else if work.Matching.Paired != nil {
		if err := validateNativeSourcePairedMatch(state, actor, work, work.Matching, cp); err != nil {
			return err
		}
	} else if work.Matching.Move != nil {
		if err := validateNativeSourceMatchedMoveRecord(state, actor, work.Matching, cp); err != nil {
			return err
		}
	} else if work.Matching.ClearOnly != nil {
		if err := validateNativeSourceMatchedClearRecord(state, actor, work.Matching, cp); err != nil {
			return err
		}
	} else if work.Matching.RuinFollowup == nil {
		if err := validateNativeSourceMatchedFoundingRecord(state, actor, work.Matching, cp); err != nil {
			return err
		}
	}
	if cp.Pending == nil && work.Matching.Batch == nil && !work.Matching.NoMatch && work.Matching.Completion == nil && work.Matching.Founding == nil && work.Matching.ClearOnly == nil && work.Matching.Move == nil {
		return fmt.Errorf("source match/commit/task data differs from actual pass")
	}
	if err := validateCurrentMatchProjection(work, removedGoals, projection.Allocation.Plans, projection.Allocation.Committed); err != nil {
		return err
	}
	if work.Sort == nil || work.Sort.Callback.FrameGeneration < work.Matching.Callback.FrameGeneration {
		rememberClosedMove(cell, &validation, work.Matching, cp, nil)
	}
	return nil
}
func validateCurrentMatchProjection(work *NativeSourceSchedulerWork, removedGoals map[string]bool, sourcePlans []retail.AllocationPlan, sourceCommitted []retail.Commitment) error {
	removed := map[string]bool{}
	for _, death := range work.AgentDeaths {
		if death.Removed != nil {
			removed[death.ArmyID] = true
		}
	}
	plans := []retail.AllocationPlan{}
	for _, plan := range sourcePlans {
		if !removed[plan.SquadID] && !removedGoals[plan.GoalID] {
			plans = append(plans, plan)
		}
	}
	committed := 0
	for _, entry := range sourceCommitted {
		if !removed[entry.AgentID] && !removedGoals[entry.GoalID] {
			committed++
		}
	}
	if !reflect.DeepEqual(work.Matches, plans) || int(work.CommittedAgents) != committed {
		return fmt.Errorf("source match/commit/task data differs from actual pass")
	}
	return nil
}

// A bounded OWN pending task from the sealed engine request, not an executable
// capability and never a way for a caller to choose another callback or subject.
type NativeSourceMatchingTask struct {
	SupportAction                                                     *NativeStrategicOpportunity
	TaskID, GoalID, GoalTypeID, OrderID, UnitID, CityName, NextTileID string
	ApproachSettlement                                                bool
}

// CTPGoal::Execute_Task enters the ordinary order loop for either sufficient
// strength or an explicitly incremental goal. Completion precedes both tests.
func nativeSourceTaskCanAct(task *retail.ExecutionTask) bool {
	return task != nil && !task.Complete && task.CanExecute && (task.Satisfied || task.Incremental)
}

const nativeMatchingCommandPrefix = "native-task:"

// NativeSourceMatchingCommandID binds the factory's ordinary intent to the
// exact source task, including each task in a single suspended callback.

func NativeSourceMatchingCommandID(taskID string, ref NativeSourceCallbackReference) string {
	return fmt.Sprintf("%s%s:%d:%d", nativeMatchingCommandPrefix, taskID, ref.EventSerial, ref.FrameGeneration)
}

// Only replay the pure prefix. The actual factory/body/CAS path still checks
// the complete selected command, including task, actor, unit and destination.
func isNativeSourceMatchingSubmission(c *Command) bool {
	return c != nil && c.AI != nil && c.IdempotencyKey == c.ID && strings.HasPrefix(c.ID, nativeMatchingCommandPrefix) && (c.Type == CommandMoveUnit || c.Type == CommandFoundCity || c.Type == CommandEmbark || c.Type == CommandDisembark)
}

func (request NativeParticipantProgressRequest) NativeSourceMatchingTask() (*NativeSourceMatchingTask, error) {
	if request.origin == nil || request.SourceCallback == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	original := request.origin.scope
	supplied := cloneNativeProgressRequest(request)
	supplied.origin = nil
	if !reflect.DeepEqual(supplied, original) || request.SourceCallback.Callback != NativeSourceCallbackMatchResources {
		return nil, ErrNativeSourceFrameUnavailable
	}
	return currentNativeSourceMatchingTask(request.origin.state, request.Cursor.PlayerID, request.SourceCallback)
}

// OwnNativeSourceMatchingTask exposes task DATA to the private Driver read.
// It is not an admission: submission still recomputes the sealed engine request.
func OwnNativeSourceMatchingTask(state State, actor string) (*NativeSourceMatchingTask, error) {
	return currentNativeSourceMatchingTask(state, actor, nil)
}

// The live frame, optional sealed tuple comparison, and task reads form one
// synchronous scope. Only task data escapes; no caller can retain admission
// or pass a context/factory between verification and selection.
func currentNativeSourceMatchingTask(state State, actor string, expected *NativeSourceCallbackReference) (*NativeSourceMatchingTask, error) {
	r, err := readOnlyRuntimeForState(state)
	if err != nil {
		return nil, err
	}
	ref, err := CurrentNativeSourceCallbackReference(state, actor, NativeSourceCallbackMatchResources)
	if err != nil {
		return nil, err
	}
	if expected != nil && *expected != ref {
		return nil, ErrNativeSourceFrameUnavailable
	}
	return matchingTaskAtCallback(state, ref, r)
}

func matchingTaskAtCallback(state State, ref NativeSourceCallbackReference, r *rules.RuntimeRules) (*NativeSourceMatchingTask, error) {
	actor := ref.Actor
	player, known := playerByIDValue(state, actor)
	registry := state.NativeSourceTurn.Scheduler
	if registry == nil || !known || player.NativeIndex == nil || *player.NativeIndex < 0 || *player.NativeIndex >= len(registry.Slots) {
		return nil, ErrNativeSourceFrameUnavailable
	}
	work := registry.Slots[*player.NativeIndex].Work
	if work != nil && (work.Coastal != nil || work.Matching != nil && work.Matching.NoMatch) {
		if t, _, err := nativeSourceCoastalOffer(context.Background(), state, actor, work, ref, r); err != nil || t != nil {
			return t, err
		}
	}
	if t, err := nativeSourceRallyOffer(context.Background(), state, actor, work, ref, r); err != nil || t != nil {
		return t, err
	}
	if work == nil || work.Matching == nil || work.Matching.Callback != ref {
		return nil, ErrNativeSourceFrameUnavailable
	}
	cp, err := newNativeSchedulerReferenceValidator(state, actor, r).matchingCheckpoint(context.Background(), work.Matching)
	if err != nil {
		return nil, err
	}
	task := cp.Pending
	if work.Matching.Batch != nil {
		agent, _, _, err := nativeSourceBatchAgent(cp, work.Matching.Batch.Offers)
		if err != nil {
			return nil, err
		}
		_, result, err := nativeSourceBatchTask(context.Background(), state, actor, state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex].Goals, agent, r)
		return result, err
	}
	if !nativeSourceTaskCanAct(task) || len(task.AgentIDs) != 1 {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	army, known := armyByID(&state, task.AgentIDs[0])
	if !known || army.OwnerID != actor || len(army.UnitIDs) != 1 {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	for _, goal := range state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex].Goals {
		if nativeSourceGoalAllocationID(goal) == task.GoalID && goal.Evaluation != nil {
			if goal.Evaluation.Explore != nil || goal.Evaluation.Hut != nil {
				stepFor := nativeSourceExploreStep
				if goal.Evaluation.Hut != nil {
					stepFor = nativeSourceHutStep
				}
				step, known, err := stepFor(context.Background(), state, actor, goal, army.ID, r)
				if err != nil {
					return nil, err
				}
				if !known {
					return nil, ErrNativeSourceTurnCallbacksUnavailable
				}
				return &NativeSourceMatchingTask{TaskID: task.ID, GoalID: task.GoalID, GoalTypeID: goal.TypeID, OrderID: "ORDER_MOVE", UnitID: army.UnitIDs[0], NextTileID: step.ID}, nil
			}
			if goal.Evaluation.City != nil {
				unit, alive := unitByID(state, army.UnitIDs[0])
				city, known := cityByID(state, goal.TargetCityID)
				if !alive || !known || city.OwnerID != actor {
					return nil, ErrNativeSourceFrameUnavailable
				}
				target, known := tileByID(state, city.TileID)
				if !known {
					return nil, ErrNativeSourceFrameUnavailable
				}
				step, ready, err := nativeSourceObservedArmyApproach(context.Background(), state, *army, *unit, target, r)
				if err != nil {
					return nil, err
				}
				if !ready {
					return nil, ErrNativeSourceTurnCallbacksUnavailable
				}
				return &NativeSourceMatchingTask{TaskID: task.ID, GoalID: task.GoalID, GoalTypeID: goal.TypeID, OrderID: "ORDER_MOVE", UnitID: unit.ID, NextTileID: step.ID}, nil
			}
			if goal.Evaluation.Settlement != nil {
				return nativeSourceSettlementTask(context.Background(), state, actor, goal, *army, task.ID, r)
			}
		}
	}
	return nil, ErrNativeSourceTurnCallbacksUnavailable
}
