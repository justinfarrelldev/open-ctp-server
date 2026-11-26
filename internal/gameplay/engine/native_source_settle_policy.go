package engine

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// SettleMap195/HandleCityGrowth149 explicitly initialize these scalars to zero
// before optional getters. Unknown or malformed geometry is still not zero.
func nativeSettlementScalar(strategy *rules.OriginalAIEffectiveRecord, key string) (int64, error) {
	raw, present := strategy.Scalar(key)
	if !present {
		return 0, nil
	}
	value, err := strconv.ParseInt(raw, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("invalid source settlement scalar %s", key)
	}
	return value, nil
}

// Source positive GetSettleTargets/GoalElement consumer under the explicitly
// selected canonical scheduler. AI001 uses only authorized observed scores and
// AI020/021 corrected scoring/selection/public geometry; unknown observations
// are skipped as unknown, NEVER certified absent in the actual hidden world.
// This is target creation, NOT authoritative founding or matching/body admission.
func (s *nativeSourceResolutionSession) observedSettleTargets(checkpoint retail.EmpireBoundsCheckpoint, cursor *NativeParticipantCursor) ([]NativeSourcePositionGoal, bool, error) {
	if s.runtime.NativeSourceSchedulerVersion != rules.NativeSourceSchedulerVersion || s.state.NativeSourceTurn.Scheduler == nil {
		return nil, false, nil
	}
	if err := validateNativeSourceSchedulerState(*s.state, s.runtime); err != nil {
		return nil, false, err
	}
	program, err := s.runtime.NativeController.Program()
	if err != nil {
		return nil, false, err
	}
	strategy, err := program.Strategy(cursor.CurrentStrategy.Base, cursor.CurrentStrategy.Overlays)
	if err != nil {
		return nil, false, err
	}
	elements, err := strategy.Goals()
	if err != nil {
		return nil, false, err
	}
	type budget struct {
		id        string
		land, sea bool
		room      int64
	}
	budgets := []budget{}
	for _, element := range elements {
		if err := s.ctx.Err(); err != nil {
			return nil, false, err
		}
		definition, known := program.Record("Goal", element.GoalID)
		if !known {
			return nil, false, ErrNativeSourceFrameUnavailable
		}
		types := definition.Record.Values("TargetType")
		land, sea := slices.Contains(types, "SettleLand"), slices.Contains(types, "SettleSea")
		if !land && !sea {
			continue
		}
		room := math.Trunc(element.MaxEval)
		if math.IsNaN(room) || math.IsInf(room, 0) || room < math.MinInt32 || room > math.MaxInt32 {
			return nil, false, fmt.Errorf("source settlement goal budget exceeds safe sint32 range")
		}
		if room > 0 {
			budgets = append(budgets, budget{definition.Record.ID, land, sea, int64(room)})
		}
	}
	inputs := []NativeSourcePositionGoal{}
	// Pure scoring/ranking has no RNG, ID or gameplay side effects. With no
	// desired goal it cannot contribute anything: do not prepare a whole world
	// or query irrelevant unknown coefficients/settler flags just to discard it.
	if len(budgets) == 0 {
		return inputs, true, s.ctx.Err()
	}
	if s.state.NativePhysicalOrder == nil || s.runtime.Movement.SettlementScoreVersion != rules.CellSettlementScoreVersion || !s.runtime.Movement.Configured {
		return nil, false, nil
	}
	water, known, err := ownNativeCanSettleWater(*s.state, s.actor, s.runtime)
	if err != nil || !known {
		return nil, false, err
	}
	frame, err := nativeSourceSettlementObservation(s.ctx, *s.state, s.actor, s.runtime)
	if err != nil {
		return nil, false, err
	}
	candidates, policy, err := nativeSettlementScoredSites(s.ctx, *s.state, s.actor, frame, checkpoint, strategy)
	if err != nil {
		return nil, false, err
	}
	policy.Water = water
	player, ok := playerByIDValue(*s.state, s.actor)
	if !ok || player.NativeIndex == nil || *player.NativeIndex < 0 || *player.NativeIndex >= len(s.state.NativeSourceTurn.Scheduler.Slots) {
		return nil, false, ErrNativeSourceFrameUnavailable
	}
	occupied := nativeSettlementRetainedSites(s.state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex], candidates, policy.MinimumScore)
	selected, err := retail.SelectSettlementTargets(s.ctx, frame.Grid, candidates, policy)
	if err != nil {
		return nil, false, err
	}
	for _, budget := range budgets {
		sites := occupied[budget.id]
		room := budget.room
		for _, land := range sites {
			if land && budget.land || !land && budget.sea {
				room--
			}
		}
		for _, target := range selected.Targets {
			if err := s.ctx.Err(); err != nil {
				return nil, false, err
			}
			if room <= 0 {
				break
			}
			if _, exists := sites[[2]int{target.X, target.Y}]; exists || target.Land && !budget.land || !target.Land && !budget.sea {
				continue
			}
			if len(inputs) == maxNativeSourceGoals {
				return nil, false, fmt.Errorf("source settlement goal cohort exceeds safe bound")
			}
			value := target.Value
			inputs = append(inputs, NativeSourcePositionGoal{TypeID: budget.id, X: target.X, Y: target.Y, SettlementValue: &value, SettlementEstimated: target.BasedOnMemory})
			room--
		}
	}
	return inputs, true, s.ctx.Err()
}

// An old goal can survive until BeginScheduler, after today's target callback.
// Values are the current terrain domain (true for land); absence is ineligible.
func nativeSettlementRetainedSites(slot NativeSourceSchedulerSlot, candidates []retail.SettlementCandidate, minScore int64) map[string]map[[2]int]bool {
	eligible := make(map[[2]int]bool, len(candidates))
	for _, c := range candidates {
		if c.CanSettle && c.Value != nil && *c.Value > float64(minScore) {
			eligible[[2]int{c.X, c.Y}] = c.Land
		}
	}
	retained := map[string]map[[2]int]bool{}
	for _, goals := range [][]NativeSourceGoal{slot.Goals, slot.NewGoals} {
		for _, g := range goals {
			pos := [2]int{g.X, g.Y}
			land, known := eligible[pos]
			if !known || g.SettlementValue == nil {
				continue
			}
			if retained[g.TypeID] == nil {
				retained[g.TypeID] = map[[2]int]bool{}
			}
			retained[g.TypeID][pos] = land
		}
	}
	return retained
}

// Both the governor and target producer must rank the same current footprint,
// including the active strategy's city penalty and the historical envelope.
func nativeSettlementScoredSites(ctx context.Context, state State, actor string, frame nativeSettlementCapture, bounds retail.EmpireBoundsCheckpoint, strategy *rules.OriginalAIEffectiveRecord) ([]retail.SettlementCandidate, retail.SettlementPolicy, error) {
	var p retail.SettlementPolicy
	var err error
	p.MinimumScore, err = nativeSettlementScalar(strategy, "MinSettleScore")
	if err != nil {
		return nil, p, err
	}
	p.MinimumDistance, err = nativeSettlementScalar(strategy, "MinSettleDistance")
	if err != nil {
		return nil, p, err
	}
	area, err := retail.RestoreEmpireBounds(bounds)
	if err != nil || area == nil {
		return nil, p, err
	}
	area, err = area.Expand(10)
	if err != nil {
		return nil, p, err
	}
	cs, err := retail.EvaluateSettlementCandidates(ctx, frame.SettlementObservation, area, p.MinimumDistance)
	if err != nil {
		return nil, p, err
	}
	open, err := nativeSettlementOpenSites(ctx, state, actor, frame)
	if err != nil {
		return nil, p, err
	}
	for i := range cs {
		c := &cs[i]
		c.CanSettle = c.CanSettle && !c.BasedOnMemory && open[c.ID]
	}
	return cs, p, ctx.Err()
}
