package diplomacy

import (
	"context"
	"fmt"
	"strings"
)

type DiplomaticStateObservation struct {
	ViewerID, OpponentID string
	Initialize, Contact  bool
	Personality          DiplomaticPersonality
	DesireWar            DiplomaticDecision
	Relative             DiplomaticStrengthKnowledge
	EffectiveRegard      *int64
}
type DiplomaticStateSelection struct {
	// DecisionKnown distinguishes a selected policy over legitimate estimated
	// observations from an unresolved candidate. Incomplete retains its existing
	// meaning (unknown OR estimated); neither bit grants callback permission.
	DecisionKnown bool
	State         string
	Priority      int64
	Incomplete    bool
}

// SelectDiplomaticState ports Init/Default/ProvokeWar/MakeFriend and strict
// ConsiderDiplomaticState priority selection. Native Pre callbacks execute in
// reverse registration order; highest MakeFriend80 precedes Provoke75/Default1.
// Missing intelligence is never replaced by hidden foreign canonical state.
func SelectDiplomaticState(ctx context.Context, input DiplomaticStateObservation) (DiplomaticStateSelection, error) {
	if err := validateDiplomaticContext(ctx); err != nil {
		return DiplomaticStateSelection{}, err
	}
	if strings.TrimSpace(input.ViewerID) == "" || strings.TrimSpace(input.OpponentID) == "" || input.ViewerID == input.OpponentID {
		return DiplomaticStateSelection{}, fmt.Errorf("invalid diplomatic state actors")
	}
	if err := ValidateDiplomaticRelative(input.Relative); err != nil {
		return DiplomaticStateSelection{}, err
	}
	if err := ValidateDiplomaticRegard(input.EffectiveRegard); err != nil {
		return DiplomaticStateSelection{}, err
	}
	if input.Initialize {
		return DiplomaticStateSelection{State: "DIPLOMACY_DEFAULT", Priority: 0, DecisionKnown: true}, nil
	}
	if !input.Contact {
		return DiplomaticStateSelection{}, fmt.Errorf("next diplomatic state requires observed contact")
	}
	friend := diplomaticMakeFriend(input.Personality, input.Relative)
	if friend.Known && friend.Value {
		return DiplomaticStateSelection{State: "DIPLOMACY_MAKE_FRIEND", Priority: 80, Incomplete: friend.Estimated, DecisionKnown: true}, nil
	}
	provoke := diplomaticProvoke(input)
	result := DiplomaticStateSelection{DecisionKnown: friend.Known && provoke.Known, State: "DIPLOMACY_DEFAULT", Priority: 1, Incomplete: !friend.Known || friend.Estimated || !provoke.Known || provoke.Estimated}
	if provoke.Known && provoke.Value {
		result.State = "DIPLOMACY_PROVOKE_WAR"
		result.Priority = 75
	}
	return result, nil
}
func diplomaticMakeFriend(p DiplomaticPersonality, relative DiplomaticStrengthKnowledge) DiplomaticDecision {
	if p.Passive && (p.Good && p.Lawful || p.Diplomatic || p.Economic) {
		return DiplomaticKnown(true)
	}
	if p.Chaotic && p.Good {
		return DiplomaticRelative(relative, func(value DiplomaticStrength) bool { return value >= DiplomaticVeryStrong })
	}
	return DiplomaticKnown(false)
}
func diplomaticProvoke(input DiplomaticStateObservation) DiplomaticDecision {
	p := input.Personality
	if !p.Aggressive && (!p.Evil || !p.Military) {
		return DiplomaticKnown(false)
	}
	if p.Chaotic {
		return input.DesireWar
	}
	goodGuard, neutralGuard := DiplomaticKnown(true), DiplomaticKnown(true)
	if p.Good {
		goodGuard = DiplomaticNumber(input.EffectiveRegard, func(value int64) bool { return value < DiplomaticColdwarRegard }, false)
	}
	if p.AlignmentNeutral {
		neutralGuard = DiplomaticNumber(input.EffectiveRegard, func(value int64) bool { return value < DiplomaticNeutralRegard }, false)
	}
	return DiplomaticAnd(input.DesireWar, goodGuard, neutralGuard, DiplomaticRelative(input.Relative, func(value DiplomaticStrength) bool { return value > DiplomaticVeryWeak }))
}
