package retail

import (
	"context"
	"fmt"
)

// EffectiveRegardFacts are actor-owned regard/treaty state and the source cached
// DesireWarWith result. Unknown legacy history/cache is explicit; this function
// never recalculates foreign statistics or reads another actor's actual regard.
type EffectiveRegardFacts struct {
	Regard                *int64
	War, Ceasefire, Peace *bool
	DesireWar             DiplomaticDecision
}

func diplomaticBoolean(value *bool) DiplomaticDecision {
	if value == nil {
		return DiplomaticDecision{}
	}
	return diplomaticKnown(*value)
}

// TestEffectiveRegard ports Diplomat::ComputeEffectiveRegard. Caching at the
// source round/strategy boundary is a separate persistent-controller obligation.
// Native thresholds classify ranges; Test(MAX) deliberately shares the >=ALLIED
// test. Actual own active war overrides every other supplied treaty/regard gate.
func TestEffectiveRegard(ctx context.Context, threshold int64, facts EffectiveRegardFacts) (DiplomaticDecision, error) {
	if err := scheduleContext(ctx); err != nil {
		return DiplomaticDecision{}, err
	}
	if threshold < DiplomaticMinRegard || threshold > DiplomaticMaxRegard || facts.Regard != nil && (*facts.Regard < DiplomaticMinRegard || *facts.Regard > DiplomaticMaxRegard) || !facts.DesireWar.Known && (facts.DesireWar.Value || facts.DesireWar.Estimated) {
		return DiplomaticDecision{}, fmt.Errorf("invalid effective regard threshold/actor knowledge")
	}
	warValue := threshold < DiplomaticNeutralRegard
	if facts.War != nil && *facts.War {
		return diplomaticKnown(warValue), nil
	}
	var normal DiplomaticDecision
	switch {
	case threshold <= DiplomaticHotwarRegard:
		category := diplomaticNumber(facts.Regard, func(value int64) bool { return value <= DiplomaticHotwarRegard }, false)
		unrestrained := diplomaticAnd(diplomaticNot(diplomaticBoolean(facts.Ceasefire)), diplomaticNot(diplomaticBoolean(facts.Peace)))
		normal = diplomaticAnd(category, diplomaticOr(facts.DesireWar, unrestrained))
	case threshold <= DiplomaticColdwarRegard:
		category := diplomaticNumber(facts.Regard, func(value int64) bool { return value <= DiplomaticColdwarRegard }, false)
		normal = diplomaticAnd(category, diplomaticOr(facts.DesireWar, diplomaticNot(diplomaticBoolean(facts.Peace))))
	case threshold < DiplomaticFriendRegard:
		normal = diplomaticNumber(facts.Regard, func(value int64) bool { return value > DiplomaticColdwarRegard }, false)
	case threshold >= DiplomaticAlliedRegard:
		normal = diplomaticNumber(facts.Regard, func(value int64) bool { return value >= DiplomaticAlliedRegard }, false)
	default:
		normal = diplomaticNumber(facts.Regard, func(value int64) bool { return value >= DiplomaticFriendRegard }, false)
	}
	if facts.War != nil || normal.Known && normal.Value == warValue {
		return normal, nil
	}
	return DiplomaticDecision{}, nil
}
