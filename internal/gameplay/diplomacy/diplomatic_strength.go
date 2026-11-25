package diplomacy

import "fmt"

type DiplomaticStrength int

const (
	DiplomaticVeryWeak DiplomaticStrength = iota
	DiplomaticWeak
	DiplomaticAverage
	DiplomaticStrong
	DiplomaticVeryStrong
)

// These are admitted observer-authorized turn statistics/estimates. They are not
// populated by consulting an actual foreign treasury, army or building census.
type DiplomaticStrengthFacts struct {
	Units, Gold, Buildings, Wonders, Production int64
	Estimated                                   bool
}
type DiplomaticStrengthKnowledge struct {
	Category         DiplomaticStrength
	Known, Estimated bool
}

// ObserveDiplomaticStrengthLowerBound classifies only when EVERY nonnegative
// completion of the foreign bound has the same source category. Zero components
// are lower bounds, not invented treasury/building/production histories. The
// observed-current-force proxy remains explicitly estimated, not foreign stats.
func ObserveDiplomaticStrengthLowerBound(own, lower *DiplomaticStrengthFacts) (DiplomaticStrengthKnowledge, error) {
	atBound, err := ObserveDiplomaticStrength(own, lower)
	if err != nil {
		return DiplomaticStrengthKnowledge{}, err
	}
	if atBound.Known && atBound.Category == DiplomaticVeryWeak {
		atBound.Estimated = true
		return atBound, nil
	}
	return DiplomaticStrengthKnowledge{}, nil
}

func ObserveDiplomaticStrength(own, other *DiplomaticStrengthFacts) (DiplomaticStrengthKnowledge, error) {
	total := func(facts *DiplomaticStrengthFacts) (float64, error) {
		if facts == nil {
			return 0, nil
		}
		sum := int64(0)
		const maximumExact = 1<<53 - 1
		for _, value := range []int64{facts.Units, facts.Gold, facts.Buildings, facts.Wonders, facts.Production} {
			if value < 0 || value > maximumExact-sum {
				return 0, fmt.Errorf("invalid/inexact observed diplomatic strength")
			}
			sum += value
		}
		return float64(sum), nil
	}
	ours, err := total(own)
	if err != nil {
		return DiplomaticStrengthKnowledge{}, err
	}
	theirs, err := total(other)
	if err != nil {
		return DiplomaticStrengthKnowledge{}, err
	}
	if own == nil || other == nil {
		return DiplomaticStrengthKnowledge{}, nil
	}
	category := DiplomaticAverage
	switch {
	case 2*ours < theirs:
		category = DiplomaticVeryWeak
	case 1.5*ours < theirs:
		category = DiplomaticWeak
	case ours > 2*theirs:
		category = DiplomaticVeryStrong
	case ours > 1.5*theirs:
		category = DiplomaticStrong
	}
	return DiplomaticStrengthKnowledge{Category: category, Known: true, Estimated: own.Estimated || other.Estimated}, nil
}
