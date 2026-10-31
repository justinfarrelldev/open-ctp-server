package engine

import (
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"math"
)

const NativeCityInfectionVersion = "ctp2-source-city-infection-v1"

// Retained actual raw source counters/authors are canonical-private; owner DTOs
// expose economic effects, never attacker index or infection timer metadata.
type NativeCityInfection struct {
	Version     string `json:"version"`
	OwnerID     string `json:"owner_id"`
	CityID      string `json:"city_id"`
	RulesHash   string `json:"rules_hash"`
	CreatedTurn int    `json:"created_turn"`
	Turn        int    `json:"turn"`
	BioTurns    int32  `json:"bio_turns"`
	NanoTurns   int32  `json:"nano_turns"`
	BioBy       int32  `json:"bio_by"`
	NanoBy      int32  `json:"nano_by"`
}

func (p *NativeCityInfection) UnmarshalJSON(raw []byte) error {
	type plain NativeCityInfection
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	*p = NativeCityInfection(next)
	return nil
}
func cloneNativeCityInfection(p *NativeCityInfection) *NativeCityInfection {
	if p == nil {
		return nil
	}
	next := *p
	return &next
}
func nativeCityInfectionEnabled(runtime *rules.RuntimeRules) bool {
	return nativePipeline(runtime) && runtime.NativeEconomy.Infection != nil
}
func validateNativeCityInfection(state State, city City, runtime *rules.RuntimeRules) error {
	if city.NativeEconomy == nil || city.NativeEconomy.Infection == nil {
		return nil
	}
	p := city.NativeEconomy.Infection
	if !nativeCityInfectionEnabled(runtime) || p.Version != NativeCityInfectionVersion || p.OwnerID != city.OwnerID || p.CityID != city.ID || p.RulesHash != state.Rules.ContentHash || p.CreatedTurn != city.NativeEconomy.CreatedTurn || p.Turn < p.CreatedTurn || p.Turn > state.Phase.Turn || p.BioBy < -1 || p.BioBy >= rules.OriginalMaxPlayers || p.NanoBy < -1 || p.NanoBy >= rules.OriginalMaxPlayers {
		return fmt.Errorf("invalid native city infection binding/raw source index")
	}
	return nil
}
func initializeNativeCityInfection(state *State, city *City, runtime *rules.RuntimeRules) {
	if !nativeCityInfectionEnabled(runtime) {
		return
	}
	city.NativeEconomy.Infection = &NativeCityInfection{Version: NativeCityInfectionVersion, OwnerID: city.OwnerID, CityID: city.ID, RulesHash: state.Rules.ContentHash, CreatedTurn: state.Phase.Turn, Turn: state.Phase.Turn, BioTurns: -1, NanoTurns: -1, BioBy: -1, NanoBy: -1}
}

// ApplyNativeCityBioInfection is actual canonical CityData::BioInfect3353,
// after the scheduler's accepted chance/payment. It consumes no chance/RNG and
// uses ONLY existing NativeTimer for the source happy change, not a second clock.
func ApplyNativeCityBioInfection(state *State, cityID string, sourceIndex int) error {
	if state == nil || sourceIndex < 0 || sourceIndex >= rules.OriginalMaxPlayers {
		return ErrNativeEconomyUnavailable
	}
	runtime, err := runtimeRulesForState(*state)
	if err != nil {
		return err
	}
	if !nativeCityInfectionEnabled(runtime) {
		return ErrNativeEconomyUnavailable
	}
	city, known := cityByID(*state, cityID)
	if !known || city.NativeEconomy == nil || city.NativeEconomy.Infection == nil {
		return ErrNativeEconomyUnavailable
	}
	if err := validateNativeCityEconomy(*state, *city, runtime); err != nil {
		return err
	}
	attackerKnown := false
	for _, player := range state.Players {
		if player.NativeIndex != nil && *player.NativeIndex == sourceIndex {
			attackerKnown = true
			break
		}
	}
	if !attackerKnown {
		return ErrNativeEconomyUnavailable
	}
	p := city.NativeEconomy.Infection
	profile := runtime.NativeEconomy.Infection
	if int64(profile.BioTurns) < math.MinInt32 || int64(profile.BioTurns) > math.MaxInt32 {
		return ErrNativeEconomyUnavailable
	}
	p.BioTurns = int32(profile.BioTurns)
	p.BioBy = int32(sourceIndex)
	p.Turn = state.Phase.Turn
	city.Effects = append(city.Effects, Effect{ID: "native-bio-infection", Kind: EffectHappiness, Value: profile.BioUnhappiness, NativeTimer: &NativeHappinessTimer{Version: NativeHappinessTimerVersion, Remaining: int32(profile.BioTurns)}})
	return nil
}
