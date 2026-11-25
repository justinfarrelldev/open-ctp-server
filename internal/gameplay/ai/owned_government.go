package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type OriginalGovernmentPolicy struct {
	hash  string
	order []string
}

func (p *OriginalGovernmentPolicy) Order() []string {
	if p == nil {
		return nil
	}
	return append([]string{}, p.order...)
}
func (p *OriginalGovernmentPolicy) CatalogHash() string {
	if p == nil {
		return ""
	}
	return p.hash
}
func CompileOriginalGovernmentPolicy(ctx context.Context, program *rules.OriginalAIProgram, strategy *rules.OriginalAIEffectiveRecord) (*OriginalGovernmentPolicy, error) {
	if ctx == nil || program == nil || strategy == nil {
		return nil, fmt.Errorf("government needs context/pinned original program/active strategy")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strategy.CatalogHash() != program.ContentHash() {
		return nil, fmt.Errorf("foreign original government strategy")
	}
	order := strategy.Values("Government")
	if len(order) > MaxGovernorInventoryObjects {
		return nil, fmt.Errorf("government preference count exceeds bound")
	}
	for _, id := range order {
		if !ownObservationID(id) {
			return nil, fmt.Errorf("invalid government preference")
		}
	}
	return &OriginalGovernmentPolicy{hash: program.ContentHash(), order: append([]string{}, order...)}, ctx.Err()
}

type OwnedGovernmentDecision struct {
	Known        bool
	GovernmentID string
	Command      *Candidate
}

// Current source government/city-limit knowledge is independent of advice or
// adoption. It cannot use record zero or a first-record default for old saves.
func ObserveOwnedGovernmentCityLimit(ctx context.Context, input ControllerInput) (int64, bool, error) {
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return 0, false, err
	}
	p := input.Projection
	if p.Contract == nil || p.Contract.Version != 2 || p.Diplomacy == nil || p.Diplomacy.GovernmentID == "" {
		return 0, false, nil
	}
	for _, government := range p.Rules.Governments {
		if err := ctx.Err(); err != nil {
			return 0, false, err
		}
		if government.ID != p.Diplomacy.GovernmentID {
			continue
		}
		if government.Eligibility == nil || government.Eligibility.Version != rules.OriginalGovernmentEligibilityVersion || government.Eligibility.ObsoleteBy == nil {
			return 0, false, nil
		}
		return int64(government.TooManyCitiesThreshold), true, nil
	}
	return 0, false, nil
}

// PlanOwnedGovernment ports ComputeBestGovernment using current OWN advances
// and city count, then bridges only the exact ordinary advertised adoption.
// It is not a persistent early-turn phase, advice callback or current-record
// guess. An unknown current government remains unknown until established.
func PlanOwnedGovernment(ctx context.Context, input ControllerInput, policy *OriginalGovernmentPolicy) (OwnedGovernmentDecision, error) {
	var zero OwnedGovernmentDecision
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return zero, err
	}
	if policy == nil || policy.CatalogHash() != input.CatalogHash {
		return zero, fmt.Errorf("foreign original government policy")
	}
	p := input.Projection
	if p.Contract == nil || p.Contract.Version != 2 {
		return zero, nil
	}
	if len(policy.order) == 0 {
		return OwnedGovernmentDecision{Known: true}, nil
	}
	if p.Diplomacy == nil || p.Diplomacy.GovernmentID == "" {
		return zero, nil
	}
	if len(p.Cities) > MaxGovernorInventoryObjects || len(p.Rules.Governments) > MaxGovernorInventoryObjects {
		return zero, fmt.Errorf("government observation exceeds bound")
	}
	advances := map[string]bool{}
	if p.Research != nil {
		for _, id := range p.Research.Advances {
			advances[id] = true
		}
	}
	cities := int64(0)
	seenCities := map[string]bool{}
	for _, city := range p.Cities {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		if city.OwnerID != p.ViewerPlayerID {
			continue
		}
		if city.Stale || city.Observed != p.Turn {
			return zero, nil
		}
		if !ownObservationID(city.ID) || seenCities[city.ID] {
			return zero, fmt.Errorf("invalid own government city census")
		}
		seenCities[city.ID] = true
		cities++
	}
	definitions := make(map[string]rules.RuntimeGovernmentDefinition, len(p.Rules.Governments))
	for _, government := range p.Rules.Governments {
		key := strings.ToLower(government.ID)
		if !ownObservationID(government.ID) {
			return zero, fmt.Errorf("invalid pinned government")
		}
		if _, duplicate := definitions[key]; duplicate {
			return zero, fmt.Errorf("duplicate pinned government")
		}
		definitions[key] = government
	}
	if _, known := definitions[strings.ToLower(p.Diplomacy.GovernmentID)]; !known {
		return zero, nil
	}
	for _, id := range policy.order {
		if _, known := definitions[strings.ToLower(id)]; !known {
			return zero, fmt.Errorf("source preference references missing government")
		}
	}
	facts := make([]retail.GovernmentFact, 0, len(policy.order))
	evaluated := []string{}
	seen := map[string]bool{}
	for _, id := range policy.order {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		key := strings.ToLower(id)
		if seen[key] {
			continue
		}
		seen[key] = true
		government, known := definitions[key]
		if !known {
			return zero, fmt.Errorf("source preference references missing government")
		}
		if government.EnableAdvanceID != "" && p.Research == nil {
			return zero, nil
		}
		enabled := government.EnableAdvanceID == "" || advances[government.EnableAdvanceID]
		// A known missing enabling advance independently excludes this candidate;
		// no obsolete-list guess is needed in that source short-circuit branch.
		obsolete := false
		if enabled {
			if government.Eligibility == nil || government.Eligibility.Version != rules.OriginalGovernmentEligibilityVersion || government.Eligibility.ObsoleteBy == nil {
				return zero, nil
			}
			if len(government.Eligibility.ObsoleteBy) > 0 && p.Research == nil {
				return zero, nil
			}
			for _, advance := range government.Eligibility.ObsoleteBy {
				obsolete = obsolete || advances[advance]
			}
		}
		facts = append(facts, retail.GovernmentFact{ID: government.ID, Enabled: enabled, Obsolete: obsolete, CityLimit: int64(government.TooManyCitiesThreshold)})
		evaluated = append(evaluated, id)
		if enabled && !obsolete && int64(government.TooManyCitiesThreshold) >= cities {
			break
		}
	}
	choice, err := retail.SelectGovernment(evaluated, facts, cities)
	if err != nil {
		return zero, err
	}
	if choice == "" || strings.EqualFold(choice, p.Diplomacy.GovernmentID) {
		return OwnedGovernmentDecision{Known: true, GovernmentID: choice}, nil
	}
	for _, action := range p.LegalActions {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		if action.Command != engine.CommandSetGovernment || !strings.EqualFold(action.TargetID, choice) {
			continue
		}
		var body struct {
			GovernmentID string `json:"government_id"`
		}
		decoder := json.NewDecoder(bytes.NewReader(action.Payload))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&body); err != nil || !strings.EqualFold(body.GovernmentID, choice) || action.EntityID != p.ViewerPlayerID {
			return zero, fmt.Errorf("ordinary government action lost owner/record binding")
		}
		var trailing any
		if err := decoder.Decode(&trailing); err != io.EOF {
			return zero, fmt.Errorf("trailing ordinary government action body")
		}
		return OwnedGovernmentDecision{Known: true, GovernmentID: choice, Command: &Candidate{Type: engine.CommandSetGovernment, EntityID: action.EntityID, TargetID: choice, Payload: append(json.RawMessage(nil), action.Payload...)}}, nil
	}
	return zero, nil
}
