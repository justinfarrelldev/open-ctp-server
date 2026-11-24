package retail

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"

type DiplomaticStrength = diplomacy.DiplomaticStrength
type DiplomaticStrengthFacts = diplomacy.DiplomaticStrengthFacts
type DiplomaticStrengthKnowledge = diplomacy.DiplomaticStrengthKnowledge

const DiplomaticVeryWeak = diplomacy.DiplomaticVeryWeak
const DiplomaticWeak = diplomacy.DiplomaticWeak
const DiplomaticAverage = diplomacy.DiplomaticAverage
const DiplomaticStrong = diplomacy.DiplomaticStrong
const DiplomaticVeryStrong = diplomacy.DiplomaticVeryStrong

func ObserveDiplomaticStrength(own, other *DiplomaticStrengthFacts) (DiplomaticStrengthKnowledge, error) {
	return diplomacy.ObserveDiplomaticStrength(own, other)
}
