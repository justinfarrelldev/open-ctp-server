package engine

import (
	"context"
	"fmt"
	"math"
	"slices"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/goalpolicy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Inputs retained by the actual goal-change writer, not allocation/body
// authority. Own city flags are current; map values retain their earlier real
// callback (including any explicitly estimated observer-relative maxima).
type NativeSourceCityEvaluation struct {
	Center *nativeSourceCityCenter `json:"center,omitempty"`
	// Independent of Facts.ChokePoint: both source truth completions remain
	// possible until authorized observation proves one, even for a complete goal.
	ChokePointUnknown bool                             `json:"choke_point_unknown,omitempty"`
	MapCallback       NativeSourceCallbackReference    `json:"map_callback"`
	Strategy          rules.OriginalAIRetainedStrategy `json:"strategy"`
	Facts             NativeSourcePriorityFacts        `json:"facts"`
	Gold              int64                            `json:"gold"`
	Converted         bool                             `json:"converted"`
	Franchised        bool                             `json:"franchised"`
	Estimated         bool                             `json:"estimated"`
}

func (p *NativeSourceCityEvaluation) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceCityEvaluation
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeSourceCityEvaluation(next)
	return nil
}

func cloneNativeSourceCityEvaluation(p *NativeSourceCityEvaluation) *NativeSourceCityEvaluation {
	if p == nil {
		return nil
	}
	out := *p
	out.Center = copyMapValue(p.Center)
	out.Strategy.Overlays = slices.Clone(p.Strategy.Overlays)
	return &out
}

func nativeSourceCityGoalComplete(ctx context.Context, in NativeSourceCityEvaluation, d goalpolicy.OriginalGoalPolicy) (bool, error) {
	policy := d.CompletionPolicy(false)
	if d.Owners&retail.GoalOwnerSelf == 0 || d.TargetProtectionWonderID != "" || policy.AvoidWatchfulCity || policy.OrderTarget & ^(retail.GoalOrderNone|retail.GoalOrderOwnCity|retail.GoalOrderMovePosition) != 0 || policy.Actions & ^(retail.GoalActionReformCity|retail.GoalActionSueFranchise) != 0 || in.Gold < 0 || in.Gold > math.MaxInt32 {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	yes := true
	gold := in.Gold
	facts := retail.GoalCompletionObservation{Invalid: retail.GoalDecision{Known: true}, Diplomacy: retail.DiplomaticDecision{Known: true}, EntryAllowed: &yes, Gold: &gold, TargetConverted: &in.Converted, TargetFranchised: &in.Franchised}
	switch d.Order.ID {
	case "ORDER_MOVE":
		facts.TargetLegal = &yes // actual valid own land city, same-tile scope below
	case "ORDER_REFORM", "ORDER_SUE_FRANCHISE":
		// Unconverted/unfranchised own flags independently prove COMPLETE.
		// Positive cases still need their actual target-admission readers.
	default:
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	complete, err := retail.AssessGoalCompletion(ctx, policy, facts)
	if err != nil {
		return false, err
	}
	if !complete.Known {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	return complete.Value, nil
}

func nativeSourceCityEvaluationValues(ctx context.Context, in NativeSourceCityEvaluation, d goalpolicy.OriginalGoalPolicy, program *rules.OriginalAIProgram) (int64, retail.Strength, error) {
	if in.ChokePointUnknown {
		return 0, retail.Strength{}, ErrNativeSourceTurnCallbacksUnavailable
	}
	bounds, needed, err := nativeSourceCityEvaluationRange(ctx, in, d, program)
	return bounds.Min, needed, err
}

// Preserve source arithmetic for both truth completions; an interval endpoint
// is not an exact source cache or an observer planning policy.
func nativeSourceCityPriorityRange(weights retail.PriorityWeights, facts NativeSourcePriorityFacts, unknown bool) (NativeSourcePriorityBounds, error) {
	if unknown && facts.ChokePoint {
		return NativeSourcePriorityBounds{}, ErrNativeSourceFrameUnavailable
	}
	a, err := retail.RawPriority(weights, retail.PriorityFacts(facts))
	if err != nil {
		return NativeSourcePriorityBounds{}, err
	}
	b := a
	if unknown {
		facts.ChokePoint = true
		b, err = retail.RawPriority(weights, retail.PriorityFacts(facts))
		if err != nil {
			return NativeSourcePriorityBounds{}, err
		}
	}
	return NativeSourcePriorityBounds{Min: int64(min(a, b)), Max: int64(max(a, b))}, nil
}

func nativeSourceCityEvaluationRange(ctx context.Context, in NativeSourceCityEvaluation, d goalpolicy.OriginalGoalPolicy, program *rules.OriginalAIProgram) (NativeSourcePriorityBounds, retail.Strength, error) {
	var zero retail.Strength
	var bounds NativeSourcePriorityBounds
	if in.Facts.Settlement || in.Facts.SettlementValue != 0 || in.Facts.Unexplored || in.Facts.TargetWater || !in.Facts.CanUseSea || in.Facts.HomeSquaredDistance != in.Facts.EnemySquaredDistance || (in.Facts.HomeSquaredDistance != 0 && (in.Center == nil || !in.Estimated)) || in.Facts.NoEligibleForeigner || in.Facts.ThreatenBonus != 0 || d.Targets & ^(retail.GoalTargetCity|retail.GoalTargetImprovement|retail.GoalTargetBorder) != 0 {
		return bounds, zero, ErrNativeSourceTurnCallbacksUnavailable
	}
	for _, kind := range d.ThreatenTypes {
		// GetThreatenBonus2633 implements only DestroyCity; SpecialAttackCity
		// is literally compiled out, not an invented active threat response.
		if kind != "None" && kind != "SpecialAttackCity" {
			return bounds, zero, ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	complete, err := nativeSourceCityGoalComplete(ctx, in, d)
	if err != nil {
		return bounds, zero, err
	}
	if complete != in.Facts.Complete {
		return bounds, zero, ErrNativeSourceFrameUnavailable
	}
	_, strategy, err := program.AdvanceRetainedStrategy(in.Strategy, nil)
	if err != nil {
		return bounds, zero, err
	}
	elements, err := strategy.Goals()
	if err != nil {
		return bounds, zero, err
	}
	for _, element := range elements {
		if element.GoalID != d.ID {
			continue
		}
		weights := d.PriorityWeights(retail.Utility(element.Priority))
		bounds, err := nativeSourceCityPriorityRange(weights, in.Facts, in.ChokePointUnknown)
		if err != nil {
			return bounds, zero, err
		}
		force, err := d.StrengthPolicy(strategy)
		if err != nil {
			return bounds, zero, err
		}
		threat := in.Facts.Threat
		needed, err := retail.ComputeNeededGoalStrength(ctx, force, retail.GoalStrengthFacts{Threat: &threat, ThreatEstimated: in.Estimated})
		if err != nil {
			return bounds, zero, err
		}
		if !needed.Known {
			return bounds, zero, ErrNativeSourceTurnCallbacksUnavailable
		}
		return bounds, needed.Strength, nil
	}
	return bounds, zero, ErrNativeSourceTurnCallbacksUnavailable
}

// Price owned cities relative to the retained SELF empire center. CTPGoal::Compute_Raw_Priority
// uses that same center for home and SELF enemy distance, regardless of current
// unit positions; no current-roster envelope can repair absent historical bounds.
func (s *nativeSourceResolutionSession) observeNativeSourceCityEvaluation(ref NativeSourceCallbackReference, goal NativeSourceGoal, d goalpolicy.OriginalGoalPolicy) (*NativeSourceGoalEvaluation, error) {
	// Source0 SELF uses GetNearestForeigner, not the home empire center.
	player, known := playerByIDValue(*s.state, s.actor)
	if !known || player.NativeIndex == nil || *player.NativeIndex <= 0 || *player.NativeIndex >= rules.OriginalMaxPlayers {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	ids, err := SourceActorCityRoster(*s.state, s.actor)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(ids, goal.TargetCityID) {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	city, exists := cityByID(*s.state, goal.TargetCityID)
	if !exists || city.OwnerID != s.actor || city.NativeEconomy == nil || city.NativeEconomy.TurnState == nil {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	target, known := tileByID(*s.state, city.TileID)
	if !known || target.OwnerID != s.actor || target.InfluenceCityID != city.ID || target.X != goal.X || target.Y != goal.Y {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	// The retained source bounds, NOT a rebuilt current-roster envelope,
	// must independently establish the same exact SELF empire center.
	empireBounds, known, err := OwnNativeSourceEmpireBounds(*s.state, s.actor)
	if err != nil {
		return nil, err
	}
	if !known {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	area, err := retail.RestoreEmpireBounds(empireBounds)
	if err != nil {
		return nil, err
	}
	x, y, known := area.Center()
	if !known {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	center := nativeSourceCityCenter{X: x, Y: y}
	distance, err := nativeSourceCityCenterDistance(*s.state, goal, center)
	if err != nil {
		return nil, err
	}
	units, err := SourceActorUnitRoster(*s.state, s.actor)
	if err != nil {
		return nil, err
	}
	if s.state.Topology == nil {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	if err := s.state.Topology.Validate(); err != nil {
		return nil, err
	}
	for _, id := range units {
		u, known := unitByID(*s.state, id)
		if !known || u.OwnerID != s.actor {
			return nil, ErrNativeSourceTurnCallbacksUnavailable
		}
		origin, err := sourceUnitPosition(*s.state, *u)
		if err != nil || origin.X < 0 || origin.Y < 0 || origin.X >= s.state.Topology.Width || origin.Y >= s.state.Topology.Height {
			return nil, ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	cursor, err := nativeParticipantCursorFor(*s.state, s.actor, s.runtime)
	if err != nil {
		return nil, err
	}
	if cursor == nil || cursor.MapAnalysis == nil {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	analysis := cursor.MapAnalysis
	_, mapped := nativeSourceProductionRanks(cursor, city.ID)
	if !mapped || analysis.Callback.PlayerRound != ref.PlayerRound || analysis.Callback.ParticipantInvocation != ref.ParticipantInvocation || analysis.Callback.FrameGeneration >= ref.FrameGeneration || analysis.Maxima.ValueIncomplete {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	var cell *NativeObservedAnalysisCell
	for n := range analysis.Cells {
		if analysis.Cells[n].TileID == city.TileID {
			cell = &analysis.Cells[n]
			break
		}
	}
	if cell == nil || cell.Values.ValueIncomplete || cell.Values.Threat < math.MinInt32 || cell.Values.Threat > math.MaxInt32 || analysis.Maxima.Threat > math.MaxInt32 {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	frame, err := nativeSourceSettlementObservation(s.ctx, *s.state, s.actor, s.runtime)
	if err != nil {
		return nil, err
	}
	observed := []retail.ChokeObservedCell{}
	land := false
	for _, c := range frame.Cells {
		if c.LandKnown {
			observed = append(observed, retail.ChokeObservedCell{X: c.X, Y: c.Y, Land: c.Land, Current: !c.Stale})
		}
		if c.X == goal.X && c.Y == goal.Y && c.LandKnown && c.Land && !c.Stale {
			land = true
		}
	}
	if !land {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	choke, known, err := retail.ObserveChokePoint(s.ctx, frame.Grid, observed, goal.X, goal.Y)
	if err != nil {
		return nil, err
	}
	// Missing observer terrain knowledge remains independent UNKNOWN; the
	// numeric source range and disclosed planning policy below retain it.
	chokeUnknown := !known
	n := nationForID(s.state, nationForPlayer(*s.state, s.actor))
	if n == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	v, m := cell.Values, analysis.Maxima
	in := &NativeSourceCityEvaluation{ChokePointUnknown: chokeUnknown, MapCallback: analysis.Callback, Strategy: cursor.CurrentStrategy, Gold: int64(n.Gold), Converted: city.ConvertedToPlayerID != "", Franchised: cityFranchiseOwnerID(*city) != "", Estimated: analysis.Incomplete || v.Estimated || m.Estimated, Facts: NativeSourcePriorityFacts{CanUseSea: true, Threat: int32(v.Threat), MaxThreat: int32(m.Threat), EnemyValue: float64(v.EnemyValue), MaxEnemyValue: float64(m.EnemyValue), AlliedValue: float64(v.AlliedValue), MaxAlliedValue: float64(m.AlliedValue), Power: float64(v.Power), MaxPower: float64(m.Power), ChokePoint: choke}}
	if distance != 0 {
		in.Center = &center
		in.Facts.HomeSquaredDistance = distance
		in.Facts.EnemySquaredDistance = distance
		in.Estimated = true
	}
	in.Facts.Complete, err = nativeSourceCityGoalComplete(s.ctx, *in, d)
	if err != nil {
		return nil, err
	}
	in = cloneNativeSourceCityEvaluation(in)
	program, err := s.runtime.NativeController.Program()
	if err != nil {
		return nil, err
	}
	bounds, needed, err := nativeSourceCityEvaluationRange(s.ctx, *in, d, program)
	if err != nil {
		return nil, err
	}
	if in.ChokePointUnknown {
		decision, err := nativeSourceCityDecision(in, d, program)
		if err != nil {
			return nil, err
		}
		return &NativeSourceGoalEvaluation{Callback: ref, PriorityBounds: &bounds, Needed: &needed, City: in, CityDecision: decision, Unavailable: nativeSourceCityChokeUnavailable}, nil
	}
	return &NativeSourceGoalEvaluation{Callback: ref, RawPriority: &bounds.Min, Needed: &needed, City: in}, nil
}

func validateNativeSourceCityEvaluation(state State, actor string, goal NativeSourceGoal, r *rules.RuntimeRules) error {
	return validateNativeSourceCityEvaluationWithRefs(goal, newNativeSchedulerReferenceValidator(state, actor, r))
}

func validateNativeSourceCityEvaluationWithRefs(goal NativeSourceGoal, refs *nativeSchedulerReferenceValidator) error {
	state, actor, r := refs.state, refs.actor, refs.runtime
	player, known := playerByIDValue(state, actor)
	if !known || player.NativeIndex == nil || *player.NativeIndex <= 0 || *player.NativeIndex >= rules.OriginalMaxPlayers {
		return ErrNativeSourceFrameUnavailable
	}
	e := goal.Evaluation
	if e == nil || e.City == nil || e.Settlement != nil || e.SettlementDecision != nil || e.Explore != nil || e.Needed == nil || goal.TargetCityID == "" || e.Callback.PlayerRound < goal.Created.PlayerRound || e.Callback.FrameGeneration <= goal.Created.FrameGeneration {
		return ErrNativeSourceFrameUnavailable
	}
	if err := refs.validate(e.Callback); err != nil {
		return err
	}
	if center := e.City.Center; center != nil {
		d, err := nativeSourceCityCenterDistance(state, goal, *center)
		if err != nil || d == 0 || d != e.City.Facts.HomeSquaredDistance {
			return ErrNativeSourceFrameUnavailable
		}
	}
	m := e.City.MapCallback
	if m.Version != rules.NativeSourceEventsVersion || m.EventKind != NativeSourceEventBeginTurn || m.CallbackOrdinal != 5 || m.FrameStage != NativeSourceStageCallback || m.FrameTurn != e.Callback.FrameTurn || m.FrameGeneration == 0 || m.MatchCycle != 0 || m.SubjectID != "" || m.Callback != NativeSourceCallbackMapAnalysis || m.Actor != actor || m.EventActor != actor || m.RulesHash != state.Rules.ContentHash || m.NativeIdentityHash != e.Callback.NativeIdentityHash || m.ProgramHash != e.Callback.ProgramHash || m.PlayerRound != e.Callback.PlayerRound || m.ParticipantInvocation != e.Callback.ParticipantInvocation || m.FrameGeneration >= e.Callback.FrameGeneration || m.EventSerial == 0 || m.EventSerial >= e.Callback.EventSerial {
		return ErrNativeSourceFrameUnavailable
	}
	program, err := r.NativeController.Program()
	if err != nil {
		return err
	}
	policies, err := goalpolicy.CompileOriginalGoalPolicies(context.Background(), program, goalpolicy.OrderPin{ContentHash: state.Rules.ContentHash, OrderSchemaVersion: r.OrderSchemaVersion, OrderSourceSHA256: r.OrderSourceSHA256, Orders: r.Orders})
	if err != nil {
		return err
	}
	d, known := policies.Goal(goal.TypeID)
	if !known {
		return ErrNativeSourceFrameUnavailable
	}
	if e.City.ChokePointUnknown {
		return validateNativeSourceCityDecision(e, d, program)
	}
	priority, needed, err := nativeSourceCityEvaluationValues(context.Background(), *e.City, d, program)
	if err != nil {
		return err
	}
	if e.CityDecision != nil || e.PriorityBounds != nil || e.RawPriority == nil || e.Unavailable != "" || priority != *e.RawPriority || needed != *e.Needed {
		return fmt.Errorf("source city priority/needed force differs from retained inputs")
	}
	return nil
}
