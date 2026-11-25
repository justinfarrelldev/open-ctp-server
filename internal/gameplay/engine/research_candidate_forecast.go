package engine

import (
	"errors"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const ResearchCandidateForecastVersion = "ctp2-research-candidate-forecast-v1"

// ResearchCandidateForecast is a detached own-player hint, not a command token.
// Its identity is meaningful only in its surrounding game snapshot.
type ResearchCandidateForecast struct {
	Version        string `json:"version"`
	PlayerID       string `json:"player_id"`
	CandidateID    string `json:"candidate_id"`
	Turn           int    `json:"turn"`
	RulesHash      string `json:"rules_hash"`
	Cost           *int   `json:"cost,omitempty"`
	Progress       *int   `json:"progress,omitempty"`
	ProgressPolicy string `json:"progress_policy"`
	Forecast
}

type researchRateResult struct {
	rate int
	err  error
}

// One immutable snapshot evaluates the actor's economy once, not for each
// highlighted advance. Scalar reuse never selects research or spends science.
func (i *Inspector) currentResearchRate(actor string) (int, error) {
	nation := nationForID(&i.state, nationForPlayer(i.state, actor))
	if nation == nil || i.runtime == nil {
		return 0, errors.New("research economy unavailable")
	}
	i.researchRatesMu.Lock()
	defer i.researchRatesMu.Unlock()
	if cached, known := i.researchRates[actor]; known {
		return cached.rate, cached.err
	}
	rate, err := i.evaluateResearchRate(*nation)
	if i.researchRates == nil {
		i.researchRates = map[string]researchRateResult{}
	}
	i.researchRates[actor] = researchRateResult{rate: rate, err: err}
	return rate, err
}

func (i *Inspector) evaluateResearchRate(nation Nation) (int, error) {
	evaluated := i.state
	evaluated.Cities = append([]City(nil), i.state.Cities...)
	for n, city := range evaluated.Cities {
		if nationForPlayer(evaluated, city.OwnerID) != nation.ID {
			continue
		}
		yield, err := i.currentCityYield(city.ID, city.OwnerID)
		if err != nil {
			return 0, err
		}
		evaluated.Cities[n].Yields = yield
	}
	return effectiveResearchRate(evaluated, nation), nil
}

// ResearchCandidate previews only an available choice for this snapshot's actor.
// A different target follows the REAL setResearch progress rule of the pin. The
// current target is a no-op preview, not a command to select it again.
func (i *Inspector) ResearchCandidate(actor, candidate string) *ResearchCandidateForecast {
	if i == nil || i.runtime == nil {
		return nil
	}
	nation := nationForID(&i.state, nationForPlayer(i.state, actor))
	if nation == nil {
		return nil
	}
	// A nation alias is not permission to inspect another actor's economy.
	for _, player := range i.state.Players {
		if player.ID != actor && player.NationID == nation.ID {
			return nil
		}
	}
	advance, known := i.runtime.Advance(candidate)
	if !known || !canResearchAdvance(*nation, *i.runtime, candidate) {
		return nil
	}
	result := &ResearchCandidateForecast{Version: ResearchCandidateForecastVersion, PlayerID: actor, CandidateID: candidate, Turn: i.state.Phase.Turn, RulesHash: i.state.Rules.ContentHash, Forecast: *newForecast(i.state.Revision)}
	progress := nation.ResearchProgress
	switch {
	case candidate == nation.ResearchTargetID:
		result.ProgressPolicy = "retain-current-target"
	case i.runtime.ResearchCommandsVersion == rules.OriginalResearchCommandsVersion:
		result.ProgressPolicy = "preserve-on-switch"
	default:
		progress = 0
		result.ProgressPolicy = "reset-on-switch"
	}
	result.Progress = &progress
	// Legacy AI technology adjustments can depend on private foreign strength.
	// Do not widen that legacy mechanic into a candidate-by-candidate read.
	difficulty := i.runtime.DifficultyEffects()
	if difficulty != nil && difficulty.ControllerPolicy != rules.ControllerNeutralDifficultyV1 &&
		len(difficulty.Technology) != 0 && nationIsAI(i.state, nation.ID) {
		return result
	}
	cost := researchCost(i.state, *nation, advance, i.runtime)
	result.Cost = &cost
	rate, err := i.currentResearchRate(actor)
	if err != nil {
		return result
	}
	finishForecast(&result.Forecast, cost-progress, rate)
	return result
}
