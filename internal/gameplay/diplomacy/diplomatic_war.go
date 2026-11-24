package diplomacy

import (
	"context"
	"fmt"
	"math"
)

// Predicates remain independent source personality bits, including the original
// Agressive spelling in the catalog adapter. No foreign controller-type input
// or privileged actual foreign statistics are present here.
type DiplomaticPersonality struct {
	Aggressive, ConquestNeutral, Passive bool
	Good, AlignmentNeutral, Evil         bool
	Chaotic, Lawful                      bool
	Military, Diplomatic, Economic       bool
}
type DiplomaticWarFacts struct {
	BestHotwarEnemy          *bool
	BestEnemyEstimated       bool
	Relative                 DiplomaticStrengthKnowledge
	TurnsAtPeace, TurnsAtWar *int64 // -1 is the source inactive/never-war sentinel
	CitiesAtRisk             *int64
	RiskEstimated            bool
	LastHotwarAttackAge      *int64 // elapsed age; known never-attacked is source9999
	EffectiveRegard, Trust   *int64
}

func ValidateDiplomaticRelative(relative DiplomaticStrengthKnowledge) error {
	if relative.Known && (relative.Category < DiplomaticVeryWeak || relative.Category > DiplomaticVeryStrong) {
		return fmt.Errorf("invalid observed relative strength")
	}
	return nil
}
func ValidateDiplomaticRegard(values ...*int64) error {
	for _, value := range values {
		if value != nil && (*value < DiplomaticMinRegard || *value > DiplomaticMaxRegard) {
			return fmt.Errorf("invalid own diplomatic regard/trust")
		}
	}
	return nil
}

// ComputeDiplomaticWarDesire ports ComputeDesireWarWith for a non-barbarian
// opponent, using only admitted best-enemy/risk/strength/history observations.
// Unknown gates are three-valued, never silently actual zero or a hidden read.
func ComputeDiplomaticWarDesire(ctx context.Context, p DiplomaticPersonality, facts DiplomaticWarFacts) (DiplomaticDecision, error) {
	if err := validateDiplomaticContext(ctx); err != nil {
		return DiplomaticDecision{}, err
	}
	if err := ValidateDiplomaticRelative(facts.Relative); err != nil {
		return DiplomaticDecision{}, err
	}
	if err := ValidateDiplomaticRegard(facts.EffectiveRegard, facts.Trust); err != nil {
		return DiplomaticDecision{}, err
	}
	for _, duration := range []*int64{facts.TurnsAtPeace, facts.TurnsAtWar} {
		if duration != nil && (*duration < -1 || *duration > math.MaxInt32) {
			return DiplomaticDecision{}, fmt.Errorf("invalid own war/peace duration")
		}
	}
	if facts.LastHotwarAttackAge != nil && (*facts.LastHotwarAttackAge < 0 || *facts.LastHotwarAttackAge > math.MaxInt32) {
		return DiplomaticDecision{}, fmt.Errorf("invalid own hotwar attack age")
	}
	if facts.CitiesAtRisk != nil && (*facts.CitiesAtRisk < 0 || *facts.CitiesAtRisk > 100) {
		return DiplomaticDecision{}, fmt.Errorf("invalid observed own-city risk percent")
	}
	best := DiplomaticDecision{}
	if facts.BestHotwarEnemy != nil {
		best = DiplomaticDecision{Value: *facts.BestHotwarEnemy, Known: true, Estimated: facts.BestEnemyEstimated}
	}
	riskThreshold := int64(30)
	strengthThreshold := DiplomaticAverage
	peaceThreshold := int64(0)
	switch {
	case p.Passive:
		riskThreshold = 20
		strengthThreshold = DiplomaticVeryStrong
		peaceThreshold = 14
	case p.ConquestNeutral:
		riskThreshold = 25
		strengthThreshold = DiplomaticStrong
		peaceThreshold = 29
	}
	weak := DiplomaticRelative(facts.Relative, func(value DiplomaticStrength) bool { return value < strengthThreshold })
	if p.Passive || p.ConquestNeutral {
		weak = DiplomaticAnd(weak, DiplomaticNumber(facts.TurnsAtPeace, func(value int64) bool { return value == -1 || value > peaceThreshold }, false))
	}
	endangered := DiplomaticNumber(facts.CitiesAtRisk, func(value int64) bool { return value >= riskThreshold }, facts.RiskEstimated)
	wantFriend := DiplomaticOr(weak, endangered)
	restraint := DiplomaticKnown(false)
	if p.Diplomatic || p.Economic {
		attackAge := DiplomaticNumber(facts.LastHotwarAttackAge, func(value int64) bool { return value > 10 }, false)
		regard := DiplomaticNumber(facts.EffectiveRegard, func(value int64) bool { return value > DiplomaticHotwarRegard }, false)
		trust := DiplomaticNumber(facts.Trust, func(value int64) bool { return value > DiplomaticColdwarRegard }, false)
		restraint = DiplomaticAnd(attackAge, regard, trust)
	}
	idealLength := int64(30)
	if p.Aggressive {
		idealLength = 90
	} else if p.ConquestNeutral {
		idealLength = 45
	}
	shortWar := DiplomaticNumber(facts.TurnsAtWar, func(value int64) bool { return value < idealLength }, false)
	return DiplomaticAnd(best, DiplomaticNot(wantFriend), DiplomaticNot(restraint), shortWar), nil
}
