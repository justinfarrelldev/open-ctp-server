package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"io"
)

// This explicit profile contracts the source DEFAULT CanPlayerHaveAdvance=true
// path, not arbitrary SLIC callbacks. Merely importing a minimum-choice constant
// does not establish that callback contract or activate/migrate existing pins.
const OriginalResearchOfferVersion = "ctp2-source-default-research-offers-v1"
const OriginalResearchCommandsVersion = "ctp2-source-research-commands-v1"
const OriginalResearchStopsVersion = "ctp2-source-research-stop-agreements-v1"

type RuntimeResearchOfferPolicy struct {
	Version        string `json:"version"`
	MinimumChoices int    `json:"minimum_choices"`
}

func (p *RuntimeResearchOfferPolicy) UnmarshalJSON(raw []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return fmt.Errorf("research offer policy must be an object")
	}
	seen := map[string]bool{}
	var next RuntimeResearchOfferPolicy
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		key, ok := token.(string)
		if !ok || seen[key] {
			return fmt.Errorf("invalid/duplicate research offer policy field")
		}
		seen[key] = true
		switch key {
		case "version":
			err = decoder.Decode(&next.Version)
		case "minimum_choices":
			var minimum *int
			err = decoder.Decode(&minimum)
			if err == nil {
				if minimum == nil {
					return fmt.Errorf("null research offer minimum")
				}
				next.MinimumChoices = *minimum
			}
		default:
			return fmt.Errorf("unknown research offer policy field %q", key)
		}
		if err != nil {
			return err
		}
	}
	if _, err := decoder.Token(); err != nil {
		return err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return fmt.Errorf("trailing research offer policy")
	}
	if !seen["version"] || !seen["minimum_choices"] || next.Version != OriginalResearchOfferVersion || next.MinimumChoices < 0 || next.MinimumChoices > MaxResearchOfferAdvances {
		return fmt.Errorf("unsupported/incomplete research offer policy")
	}
	*p = next
	return nil
}
func ValidateRuntimeResearchOfferPolicy(runtime RuntimeRules) error {
	if err := validateResearchGoalAliases(runtime); err != nil {
		return err
	}
	if runtime.ResearchStopsVersion != "" && runtime.ResearchStopsVersion != OriginalResearchStopsVersion {
		return fmt.Errorf("unsupported research-stop agreement version")
	}
	if runtime.ResearchCommandsVersion != "" && (runtime.ResearchCommandsVersion != OriginalResearchCommandsVersion || runtime.ResearchOffers == nil) {
		return fmt.Errorf("unsupported/unbound native research command version")
	}
	policy := runtime.ResearchOffers
	if policy == nil {
		return nil
	}
	if runtime.RandomPolicy != ctp2rng.Version || policy.Version != OriginalResearchOfferVersion || policy.MinimumChoices < 0 || policy.MinimumChoices > MaxResearchOfferAdvances || runtime.Constants.AdvanceChoicesMin == nil || *runtime.Constants.AdvanceChoicesMin != policy.MinimumChoices {
		return fmt.Errorf("unsupported/unbound research offering policy")
	}
	n := len(runtime.Advances)
	if n == 0 || n > MaxResearchOfferAdvances {
		return fmt.Errorf("research offering needs bounded original advance DB")
	}
	seen := make([]bool, n)
	for _, advance := range runtime.Advances {
		if advance.SourceIndex < 1 || advance.SourceIndex > n || seen[advance.SourceIndex-1] {
			return fmt.Errorf("research offering needs complete unique original advance ordinals")
		}
		seen[advance.SourceIndex-1] = true
	}
	return nil
}

// OriginalResearchAdvanceOrder is independent of canonical ID sorting. Its
// definition/prerequisite slices are owned by the returned value, not a cache.
func OriginalResearchAdvanceOrder(runtime RuntimeRules) ([]RuntimeAdvanceDefinition, error) {
	if runtime.ResearchOffers == nil {
		return nil, fmt.Errorf("native research offering profile unavailable")
	}
	if err := ValidateRuntimeResearchOfferPolicy(runtime); err != nil {
		return nil, err
	}
	order := make([]RuntimeAdvanceDefinition, len(runtime.Advances))
	for _, advance := range runtime.Advances {
		copy := advance
		copy.Prerequisites = append([]string(nil), advance.Prerequisites...)
		order[advance.SourceIndex-1] = copy
	}
	return order, nil
}
func copyResearchChoiceMinimum(minimum *int) *int {
	if minimum == nil {
		return nil
	}
	value := *minimum
	return &value
}
