package goalpolicy

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// ComposeOriginalGarrisonPolicy binds ComputeCityGarrisons to the SAME active
// strategy optional-presence rules as goal forces. Do not fall back to a
// different force block or ignore the ranged minimum count.
func ComposeOriginalGarrisonPolicy(strategy *rules.OriginalAIEffectiveRecord) (retail.CityGarrisonPolicy, error) {
	source := OriginalGoalPolicy{Targets: retail.GoalTargetCity, Owners: retail.GoalOwnerSelf, ForceMatch: []string{"Defensive"}}
	policy, err := source.StrengthPolicy(strategy)
	if err != nil {
		return retail.CityGarrisonPolicy{}, err
	}
	if policy.OffensiveGarrison+policy.DefensiveGarrison+policy.RangedGarrison > math.MaxInt32 || policy.Force.Defense < 0 {
		return retail.CityGarrisonPolicy{}, fmt.Errorf("invalid active city-garrison policy")
	}
	return retail.CityGarrisonPolicy{Offensive: policy.OffensiveGarrison, Defensive: policy.DefensiveGarrison, Ranged: policy.RangedGarrison, DefenseMatch: policy.Force.Defense}, nil
}

// StrengthPolicy projects the ONE selected force block from the active pinned
// strategy; the owner predicate is goal metadata, not a current pool lookup.
// AI-032 excludes absent/compound/null optional blocks and uninitialized getter
// outputs. It must not silently manufacture presence/defaults from overlays.
func (g OriginalGoalPolicy) StrengthPolicy(strategy *rules.OriginalAIEffectiveRecord) (retail.GoalStrengthPolicy, error) {
	if strategy == nil || len(g.ForceMatch) != 1 {
		return retail.GoalStrengthPolicy{}, fmt.Errorf("goal requires one supported active-strategy force mode")
	}
	name := ""
	for _, key := range []string{"Offensive", "Defensive", "StealthAttack", "Bombard", "Special", "Harass"} {
		if strings.EqualFold(g.ForceMatch[0], key) {
			name = key
			break
		}
	}
	if name == "" {
		return retail.GoalStrengthPolicy{}, fmt.Errorf("unsupported goal force mode")
	}
	block, known := strategy.BlockValues(name)
	if !known {
		return retail.GoalStrengthPolicy{}, fmt.Errorf("active strategy lacks available %s force block", name)
	}
	policy := retail.GoalStrengthPolicy{Targets: g.Targets, TargetOwnerSelf: g.Owners&retail.GoalOwnerSelf != 0, NeverSatisfied: g.NeverSatisfied}
	fields := []struct {
		key    string
		target *float64
	}{{"AttackMatch", &policy.Force.Attack}, {"DefenseMatch", &policy.Force.Defense}, {"RangedMatch", &policy.Force.Ranged}, {"BombardMatch", &policy.Force.Bombard}, {"ValueMatch", &policy.Force.Value}}
	for _, field := range fields {
		value, err := strconv.ParseFloat(block.FirstValue(field.key), 64)
		if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
			return retail.GoalStrengthPolicy{}, fmt.Errorf("invalid/missing %s.%s force coefficient", name, field.key)
		}
		*field.target = value
	}
	// The source only reads these optional counts after earlier target returns.
	// Choke/improvement/route/endgame combinations must not require them.
	if policy.RequiresGarrison() {
		counts := []struct {
			key    string
			target *int64
		}{{"OffensiveGarrisonCount", &policy.OffensiveGarrison}, {"DefensiveGarrisonCount", &policy.DefensiveGarrison}, {"RangedGarrisonCount", &policy.RangedGarrison}}
		for _, field := range counts {
			raw, present := strategy.Scalar(field.key)
			value, err := strconv.ParseInt(raw, 10, 32)
			if !present || err != nil || value < 0 {
				return retail.GoalStrengthPolicy{}, fmt.Errorf("missing/invalid active-strategy %s", field.key)
			}
			*field.target = value
		}
		if policy.OffensiveGarrison+policy.DefensiveGarrison > math.MaxInt32 {
			return retail.GoalStrengthPolicy{}, fmt.Errorf("active-strategy total garrison count exceeds checked bound")
		}
	}
	return policy, nil
}
