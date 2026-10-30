package rules

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// OriginalDiplomaticParticipantPolicy contains ONLY source-closed static own
// follow-through inputs. Receiver fear/strength/arsenals are NOT personality.
// This library value does not authenticate a world's participant assignment;
// the fresh ordinary protocol constructor must bind actual canonical identity.
type OriginalDiplomaticParticipantPolicy struct {
	CatalogHash         string
	PersonalityID       string
	Lawful              bool
	ThreatFollowThrough float64
}

func (p *OriginalAIProgram) CompileDiplomaticParticipantPolicy(personality string) (OriginalDiplomaticParticipantPolicy, error) {
	record, known := p.Record("Personality", personality)
	if !known {
		return OriginalDiplomaticParticipantPolicy{}, fmt.Errorf("actual diplomatic participant personality is unavailable")
	}
	effective, err := p.resolve("Personality", record.Record.ID)
	if err != nil {
		return OriginalDiplomaticParticipantPolicy{}, err
	}
	raw, known := effective.Scalar("ThreatFollowThrough")
	if !known {
		return OriginalDiplomaticParticipantPolicy{}, fmt.Errorf("native follow-through getter unavailable")
	}
	chance, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(chance) || math.IsInf(chance, 0) {
		return OriginalDiplomaticParticipantPolicy{}, fmt.Errorf("invalid native follow-through coefficient")
	}
	result := OriginalDiplomaticParticipantPolicy{CatalogHash: p.ContentHash(), PersonalityID: record.Record.ID, ThreatFollowThrough: chance}
	for _, value := range effective.Values("Trustworthiness") {
		if strings.EqualFold(value, "Lawful") {
			result.Lawful = true
		}
	}
	return result, nil
}
