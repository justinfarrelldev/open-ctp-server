package diplomacy

import (
	"encoding/json"
	"fmt"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// This policy excludes omniscient predicates, not their independent owned
// alternatives. It is a fair-AI deviation, never exact retail global ranking.
const FairMotivationPolicyVersion = rules.NativeFairMotivationsVersion

type DiplomaticMotivationExclusion struct {
	Family    DiplomaticMotivationKind `json:"family"`
	Predicate string                   `json:"predicate"`
	Reason    string                   `json:"reason"`
}

func (e *DiplomaticMotivationExclusion) UnmarshalJSON(raw []byte) error {
	type plain DiplomaticMotivationExclusion
	if err := participantJSONShape(raw, reflect.TypeOf(plain{})); err != nil {
		return err
	}
	var value plain
	if err := json.Unmarshal(raw, &value); err != nil {
		return err
	}
	*e = DiplomaticMotivationExclusion(value)
	return nil
}

// MotivationPolicyExclusions returns owned policy metadata in source predicate
// order. It does not turn excluded raw facts into known-false observations.
func MotivationPolicyExclusions(version string) ([]DiplomaticMotivationExclusion, error) {
	switch version {
	case "":
		return nil, nil
	case FairMotivationPolicyVersion:
		return []DiplomaticMotivationExclusion{
			{Family: MotivationFearScienceRank, Predicate: "global-knowledge-rank", Reason: "AI-001"},
			{Family: MotivationFearMilitaryRank, Predicate: "global-military-rank", Reason: "AI-001"},
			{Family: MotivationFearTradeRank, Predicate: "global-trade-rank", Reason: "AI-001"},
			{Family: MotivationDesireGold, Predicate: "global-gold-rank", Reason: "AI-001"},
		}, nil
	default:
		return nil, fmt.Errorf("unsupported diplomatic motivation policy")
	}
}
