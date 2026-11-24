package retail

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"

type DiplomaticDecision = diplomacy.DiplomaticDecision

func diplomaticKnown(v bool) DiplomaticDecision                { return diplomacy.DiplomaticKnown(v) }
func diplomaticNot(v DiplomaticDecision) DiplomaticDecision    { return diplomacy.DiplomaticNot(v) }
func diplomaticAnd(v ...DiplomaticDecision) DiplomaticDecision { return diplomacy.DiplomaticAnd(v...) }
func diplomaticOr(v ...DiplomaticDecision) DiplomaticDecision  { return diplomacy.DiplomaticOr(v...) }
func diplomaticChoice(v *bool, p, n DiplomaticDecision) DiplomaticDecision {
	return diplomacy.DiplomaticChoice(v, p, n)
}
func diplomaticNumber(v *int64, p func(int64) bool, e bool) DiplomaticDecision {
	return diplomacy.DiplomaticNumber(v, p, e)
}
func diplomaticRelative(v DiplomaticStrengthKnowledge, p func(DiplomaticStrength) bool) DiplomaticDecision {
	return diplomacy.DiplomaticRelative(v, p)
}
