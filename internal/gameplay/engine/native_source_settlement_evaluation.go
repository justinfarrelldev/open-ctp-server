package engine

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/goalpolicy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// NativeSourceSettlementEvaluation retains inputs of the ACTUAL goal-change
// writer. These numeric facts are not a match, task, body or callback admission.
// Unlike the target's generation-time score, Score below belongs to this newer
// observation: later construction/terrain changes cannot reuse an old target
// score as a permanently current SettleMap.
// CTP-MAP-001: a proved absence of eligible foreigners omits the enemy-distance
// term. Missing foreign intelligence does NOT qualify for that correction.
type NativeSourceSettlementEvaluation struct {
	// Unknown is independent of the placeholder Facts.ChokePoint value. Both
	// source truth completions contribute to bounds; neither is asserted exact.
	ChokePointUnknown   bool                             `json:"choke_point_unknown,omitempty"`
	ForeignSquaredBound *float64                         `json:"foreign_squared_bound,omitempty"`
	MapCallback         NativeSourceCallbackReference    `json:"map_callback"`
	Strategy            rules.OriginalAIRetainedStrategy `json:"strategy"`
	Facts               NativeSourcePriorityFacts        `json:"facts"`
	Estimated           bool                             `json:"estimated"`
}

// Use the shared numeric shape but retain the native codec's exact, required
// field names. Missing false/zero values are not silently invented on restart.
type NativeSourcePriorityFacts retail.PriorityFacts

func (p *NativeSourcePriorityFacts) UnmarshalJSON(raw []byte) error {
	type plain NativeSourcePriorityFacts
	var next plain
	value := reflect.ValueOf(&next).Elem()
	fields := make(map[string]any, value.NumField())
	for i := 0; i < value.NumField(); i++ {
		fields[value.Type().Field(i).Name] = value.Field(i).Addr().Interface()
	}
	if err := decodePhysicalOrderObject(raw, fields); err != nil {
		return err
	}
	*p = NativeSourcePriorityFacts(next)
	return nil
}

func (p *NativeSourceSettlementEvaluation) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceSettlementEvaluation
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeSourceSettlementEvaluation(next)
	return nil
}

func cloneNativeSourceSettlementEvaluation(p *NativeSourceSettlementEvaluation) *NativeSourceSettlementEvaluation {
	if p == nil {
		return nil
	}
	next := *p
	next.ForeignSquaredBound = copyMapValue(p.ForeignSquaredBound)
	next.Strategy.Overlays = slices.Clone(p.Strategy.Overlays)
	return &next
}

// This is a positive absence proof over the complete live participant roster,
// not a query for known contacts or visible enemy armies. Neutral player0 is
// deliberately not an empire candidate. A live unobserved opponent refuses it.
func nativeSourceNoEligibleForeigner(state State, actor string) bool {
	own, known := playerByIDValue(state, actor)
	if !known || own.NativeIndex == nil || *own.NativeIndex <= 0 || *own.NativeIndex >= rules.OriginalMaxPlayers || own.Lifecycle != PlayerActive {
		return false
	}
	for _, p := range state.Players {
		if p.ID == actor || p.Lifecycle != PlayerActive {
			continue
		}
		if p.NativeIndex == nil || *p.NativeIndex < 0 || *p.NativeIndex >= rules.OriginalMaxPlayers {
			return false
		}
		if *p.NativeIndex > 0 {
			return false
		}
	}
	return true
}

func nativeSourceSettlementEvaluationValues(ctx context.Context, in NativeSourceSettlementEvaluation, definition goalpolicy.OriginalGoalPolicy, program *rules.OriginalAIProgram) (int64, retail.Strength, error) {
	if in.ForeignSquaredBound != nil || in.ChokePointUnknown {
		return 0, retail.Strength{}, ErrNativeSourceTurnCallbacksUnavailable
	}
	bounds, needed, err := nativeSourceSettlementEvaluationRange(ctx, in, definition, program)
	return bounds.Min, needed, err
}

func nativeSourceSettlementEvaluationRange(ctx context.Context, in NativeSourceSettlementEvaluation, definition goalpolicy.OriginalGoalPolicy, program *rules.OriginalAIProgram) (NativeSourcePriorityBounds, retail.Strength, error) {
	return (*nativeExploreStaticPreparation)(nil).settlementRange(ctx, in, definition, program)
}

func (prep *nativeExploreStaticPreparation) settlementRange(ctx context.Context, in NativeSourceSettlementEvaluation, definition goalpolicy.OriginalGoalPolicy, program *rules.OriginalAIProgram) (NativeSourcePriorityBounds, retail.Strength, error) {
	var zero retail.Strength
	var bounds NativeSourcePriorityBounds
	if (in.ChokePointUnknown && in.Facts.ChokePoint) || !in.Facts.Settlement || (in.ForeignSquaredBound == nil) != in.Facts.NoEligibleForeigner || in.Facts.Complete || in.Facts.ThreatenBonus != 0 || in.Facts.Unexplored || !nativeSourceSettlementGoalKind(definition.Targets) || in.Facts.TargetWater != (definition.Targets == retail.GoalTargetSettleSea) || !in.Facts.TargetWater && !in.Facts.CanUseSea {
		return bounds, zero, fmt.Errorf("unsupported source settlement priority inputs")
	}
	strategy, err := prep.strategy(program, in.Strategy)
	if err != nil {
		return bounds, zero, err
	}
	elements, err := prep.strategyGoals(strategy)
	if err != nil {
		return bounds, zero, err
	}
	for _, e := range elements {
		if e.GoalID != definition.ID {
			continue
		}
		weights := definition.PriorityWeights(retail.Utility(e.Priority))
		if weights.DistanceHome != 0 || in.Facts.HomeSquaredDistance != 0 {
			return bounds, zero, ErrNativeSourceTurnCallbacksUnavailable
		}
		variants := []retail.PriorityFacts{retail.PriorityFacts(in.Facts)}
		if in.ChokePointUnknown {
			other := variants[0]
			other.ChokePoint = true
			variants = append(variants, other)
		}
		var low, high retail.Utility
		for i, facts := range variants {
			var a, b retail.Utility
			if in.ForeignSquaredBound != nil {
				a, b, err = retail.RawPriorityForeignDistanceBounds(weights, facts, *in.ForeignSquaredBound)
			} else {
				a, err = retail.RawPriority(weights, facts)
				b = a
			}
			if err != nil {
				return bounds, zero, err
			}
			if i == 0 {
				low, high = a, b
			} else {
				low = min(low, a)
				high = max(high, b)
			}
		}
		policy, err := definition.StrengthPolicy(strategy)
		if err != nil {
			return bounds, zero, err
		}
		needed, err := retail.ComputeNeededGoalStrength(ctx, policy, retail.GoalStrengthFacts{})
		if err != nil {
			return bounds, zero, err
		}
		if !needed.Known {
			return bounds, zero, ErrNativeSourceTurnCallbacksUnavailable
		}
		return NativeSourcePriorityBounds{Min: int64(low), Max: int64(high)}, needed.Strength, nil
	}
	return bounds, zero, ErrNativeSourceTurnCallbacksUnavailable
}

// Get_Invalid precedes priority evaluation. Use the corrected observer-relative
// city-growth ring (AI-001/020), not a hidden global SettleMap or stale city.
func (s *nativeSourceResolutionSession) evaluateNativeSourceSettlementGoal(boundsRead *goalBoundsRead, ref NativeSourceCallbackReference, goal NativeSourceGoal, definition goalpolicy.OriginalGoalPolicy) (*NativeSourceGoalEvaluation, bool, error) {
	frame, err := nativeSourceSettlementObservation(s.ctx, *s.state, s.actor, s.runtime)
	if err != nil {
		return nil, false, err
	}
	target, known := nativeSourceSettlementPosition(*s.state, goal)
	if !known {
		return nil, false, ErrNativeSourceFrameUnavailable
	}
	sight := frame.sightFor(s.ctx, *s.state, s.actor)
	if !nativeObservedFoundingSite(*s.state, sight, s.actor, target) {
		return nil, true, s.pollContext()
	}
	land, known := nativeSettlementTerrainDomain(effectiveTerrainAtTile(*s.state, target), s.runtime)
	if !known || land != (definition.Targets == retail.GoalTargetSettleLand) {
		return nil, true, s.pollContext()
	}
	if retail.SettlementExcludedByCurrentCity(frame.SettlementObservation, goal.X, goal.Y) {
		return nil, true, s.pollContext()
	}
	evaluation, err := s.observeNativeSourceSettlementEvaluation(boundsRead, ref, goal, definition, frame)
	if errors.Is(err, errNativeSettlementSiteUnscored) {
		return nil, true, s.pollContext()
	}
	return evaluation, false, err
}

// Called only by the source BeginScheduler PRIMARY on an owned trial. Uses
// retained Map output and current authorized settlement/choke facts.
func (s *nativeSourceResolutionSession) observeNativeSourceSettlementEvaluation(boundsRead *goalBoundsRead, ref NativeSourceCallbackReference, goal NativeSourceGoal, definition goalpolicy.OriginalGoalPolicy, frame nativeSettlementCapture) (*NativeSourceGoalEvaluation, error) {
	if err := s.pollContext(); err != nil {
		return nil, err
	}
	if !nativeSourceSettlementGoalKind(definition.Targets) {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	water := definition.Targets == retail.GoalTargetSettleSea
	canUseSea := true
	if water {
		var known bool
		var err error
		canUseSea, known, err = ownNativeCanSettleWater(*s.state, s.actor, s.runtime)
		if err != nil {
			return nil, err
		}
		if !known {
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
	if analysis.Callback.ParticipantInvocation != ref.ParticipantInvocation || analysis.Callback.PlayerRound != ref.PlayerRound || analysis.Callback.EventSerial >= ref.EventSerial || analysis.Maxima.ValueIncomplete {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	tileID := ""
	var cell NativeObservedAnalysisValues
	for _, c := range analysis.Cells {
		if c.X == goal.X && c.Y == goal.Y {
			tileID = c.TileID
			cell = c.Values
			break
		}
	}
	if tileID == "" || cell.ValueIncomplete || !frame.sightFor(s.ctx, *s.state, s.actor)[tileID] {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	cells := []retail.ChokeObservedCell{}
	for _, c := range frame.Cells {
		if c.LandKnown {
			cells = append(cells, retail.ChokeObservedCell{X: c.X, Y: c.Y, Land: c.Land, Current: !c.Stale})
		}
	}
	choke, known, err := retail.ObserveChokePoint(s.ctx, frame.Grid, cells, goal.X, goal.Y)
	if err != nil {
		return nil, err
	}
	chokeUnknown := !known
	bounds, known, err := boundsRead.own(s)
	if err != nil {
		return nil, err
	}
	if !known {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	area, err := retail.RestoreEmpireBounds(bounds)
	if err != nil {
		return nil, err
	}
	area, err = area.Expand(10)
	if err != nil {
		return nil, err
	}
	program, err := s.runtime.NativeController.Program()
	if err != nil {
		return nil, err
	}
	strategy, err := program.Strategy(cursor.CurrentStrategy.Base, cursor.CurrentStrategy.Overlays)
	if err != nil {
		return nil, err
	}
	distance, err := nativeSettlementScalar(strategy, "MinSettleDistance")
	if err != nil {
		return nil, err
	}
	minimumScore, err := nativeSettlementScalar(strategy, "MinSettleScore")
	if err != nil {
		return nil, err
	}
	value, err := nativeObservedSettlementFootprint(s.ctx, frame.SettlementObservation, area, goal.X, goal.Y, distance, water)
	if err != nil {
		return nil, err
	}
	if value <= float64(minimumScore) {
		return nil, errNativeSettlementSiteUnscored
	}
	if cell.Threat > math.MaxInt32 || analysis.Maxima.Threat > math.MaxInt32 {
		return nil, fmt.Errorf("source priority threat exceeds checked width")
	}
	// Current own/visible city penalties are an observer estimate, not the
	// original hidden SettleMap cache populated under prior owner strategies.
	currentCity := slices.ContainsFunc(frame.Cities, func(city retail.SettlementObservedCity) bool { return !city.Stale })
	input := &NativeSourceSettlementEvaluation{ChokePointUnknown: chokeUnknown, MapCallback: analysis.Callback, Strategy: cursor.CurrentStrategy, Estimated: currentCity || analysis.Incomplete || cell.Estimated || analysis.Maxima.Estimated, Facts: NativeSourcePriorityFacts{CanUseSea: canUseSea, TargetWater: water, NoEligibleForeigner: nativeSourceNoEligibleForeigner(*s.state, s.actor), Threat: int32(cell.Threat), MaxThreat: int32(analysis.Maxima.Threat), EnemyValue: float64(cell.EnemyValue), MaxEnemyValue: float64(analysis.Maxima.EnemyValue), AlliedValue: float64(cell.AlliedValue), MaxAlliedValue: float64(analysis.Maxima.AlliedValue), Power: float64(cell.Power), MaxPower: float64(analysis.Maxima.Power), ChokePoint: choke, Settlement: true, SettlementValue: value}}
	if !input.Facts.NoEligibleForeigner {
		bound, err := nativeSourcePublicForeignSquaredBound(*s.state)
		if err != nil {
			return nil, err
		}
		input.ForeignSquaredBound = &bound
	}
	input = cloneNativeSourceSettlementEvaluation(input)
	priority, needed, err := nativeSourceSettlementEvaluationRange(s.ctx, *input, definition, program)
	if err != nil {
		return nil, err
	}
	if input.ForeignSquaredBound != nil || input.ChokePointUnknown {
		return &NativeSourceGoalEvaluation{Callback: ref, PriorityBounds: &priority, Needed: &needed, Settlement: input, Unavailable: nativeSourceSettlementUnavailable(*input)}, nil
	}
	return &NativeSourceGoalEvaluation{Callback: ref, RawPriority: &priority.Min, Needed: &needed, Settlement: input}, nil
}

var errNativeSettlementSiteUnscored = errors.New("no current observed settlement score")

// Use the same authorized footprint as target generation, with no continent
// bonus and no invented value for stale or incomplete cells. A small query
// window scores only the requested site and its immediate candidates.
func nativeObservedSettlementFootprint(ctx context.Context, frame retail.SettlementObservation, area *retail.EmpireBounds, x, y int, minimumDistance int64, water bool) (float64, error) {
	if area == nil || !area.Contains(x, y) {
		return 0, errNativeSettlementSiteUnscored
	}
	observed := false
	for _, cell := range frame.Cells {
		if cell.X == x && cell.Y == y {
			observed = cell.LandKnown && cell.Land != water && !cell.Stale
			break
		}
	}
	if !observed {
		return 0, errNativeSettlementSiteUnscored
	}
	window, err := retail.NewEmpireBounds(frame.Grid, x, y, 1)
	if err != nil {
		return 0, err
	}
	candidates, err := retail.EvaluateSettlementCandidates(ctx, frame, window, minimumDistance)
	if err != nil {
		return 0, err
	}
	for _, c := range candidates {
		if c.X == x && c.Y == y && c.CanSettle && c.Land != water && c.Value != nil && !c.BasedOnMemory {
			return *c.Value, nil
		}
	}
	return 0, errNativeSettlementSiteUnscored
}

func validateNativeSourceSettlementEvaluation(state State, actor string, goal NativeSourceGoal, runtime *rules.RuntimeRules) error {
	return validateNativeSourceSettlementEvaluationWithRefs(goal, nil, newNativeSchedulerReferenceValidator(state, actor, runtime))
}

func validateNativeSourceSettlementEvaluationWithRefs(goal NativeSourceGoal, prep *nativeExploreStaticPreparation, refs *nativeSchedulerReferenceValidator) error {
	state, actor, runtime := refs.state, refs.actor, refs.runtime
	e := goal.Evaluation
	if e == nil || e.Settlement == nil || e.Needed == nil || goal.TargetCityID != "" || e.Callback.PlayerRound < goal.Created.PlayerRound || e.Callback.EventSerial <= goal.Created.EventSerial {
		return fmt.Errorf("unsupported source settlement evaluation")
	}
	if err := refs.validate(e.Callback); err != nil {
		return err
	}
	in := e.Settlement
	m := in.MapCallback
	ordinal, known := nativeSourceCallbackOrdinal(NativeSourceEventBeginTurn, NativeSourceCallbackMapAnalysis)
	if !known || m.Callback != NativeSourceCallbackMapAnalysis || m.EventKind != NativeSourceEventBeginTurn || m.CallbackOrdinal != ordinal || m.SubjectID != "" || m.MatchCycle != 0 || m.Actor != actor || m.EventActor != actor || m.Version != e.Callback.Version || m.RulesHash != e.Callback.RulesHash || m.ProgramHash != e.Callback.ProgramHash || m.NativeIdentityHash != e.Callback.NativeIdentityHash || m.FrameStage != NativeSourceStageCallback || m.ParticipantInvocation != e.Callback.ParticipantInvocation || m.PlayerRound != e.Callback.PlayerRound || m.FrameTurn != e.Callback.FrameTurn || m.EventSerial == 0 || m.EventSerial >= e.Callback.EventSerial || m.FrameGeneration == 0 || m.FrameGeneration >= e.Callback.FrameGeneration {
		return fmt.Errorf("source priority lost actual Map/goal writer clocks")
	}
	f := in.Facts
	if f.Threat < 0 || f.MaxThreat < 0 || f.EnemyValue < 0 || f.MaxEnemyValue < 0 || f.AlliedValue < 0 || f.MaxAlliedValue < 0 || f.Power < 0 || f.MaxPower < 0 {
		return fmt.Errorf("negative source priority map contribution")
	}
	program, err := prep.exploreProgram(runtime)
	if err != nil {
		return err
	}
	policies, err := prep.policies(state.Rules.ContentHash, runtime, program)
	if err != nil {
		return err
	}
	definition, known := policies.Goal(goal.TypeID)
	if !known {
		return ErrNativeSourceFrameUnavailable
	}
	bounds, needed, err := prep.settlementRange(context.Background(), *in, definition, program)
	if err != nil {
		return err
	}
	if *e.Needed != needed {
		return fmt.Errorf("source settlement needed force differs from retained inputs")
	}
	if in.ForeignSquaredBound != nil {
		publicBound, err := nativeSourcePublicForeignSquaredBound(state)
		if err != nil {
			return err
		}
		if *in.ForeignSquaredBound != publicBound {
			return fmt.Errorf("source foreign-center bound differs from public geometry")
		}
	}
	if in.ForeignSquaredBound != nil || in.ChokePointUnknown {
		if e.RawPriority != nil || e.PriorityBounds == nil || *e.PriorityBounds != bounds || e.Unavailable != nativeSourceSettlementUnavailable(*in) {
			return fmt.Errorf("source unknown settlement inputs acquired a guessed point priority")
		}
	} else if e.PriorityBounds != nil || e.RawPriority == nil || *e.RawPriority != bounds.Min || e.Unavailable != "" {
		return fmt.Errorf("source settlement priority differs from retained inputs")
	}
	return nil
}

func nativeSourceSettlementUnavailable(in NativeSourceSettlementEvaluation) string {
	if in.ChokePointUnknown {
		if in.ForeignSquaredBound != nil {
			return "unobserved-foreign-center-and-choke"
		}
		return "unobserved-choke"
	}
	if in.ForeignSquaredBound != nil {
		return "unobserved-foreign-center"
	}
	return ""
}
