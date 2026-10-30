package engine

import (
	"fmt"
	"math"
)

const NativePlayerIncomeVersion = "ctp2-source-actual-city-income-v1"

// Actual CollectOtherTrade receipts, including cities that subsequently die.
// Missing history is not evidence that a loaded year's income was paid.
type NativePlayerIncome struct {
	Version   string   `json:"version"`
	OwnerID   string   `json:"owner_id"`
	RulesHash string   `json:"rules_hash"`
	Turn      int      `json:"turn"`
	CityIDs   []string `json:"city_ids"`
	OwnGold   int64    `json:"own_gold"`
	Settled   bool     `json:"settled"`
}

func (p *NativePlayerIncome) UnmarshalJSON(raw []byte) error {
	type plain NativePlayerIncome
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	*p = NativePlayerIncome(next)
	return nil
}
func validateNativePlayerIncome(state State, p *NativePlayerIncome, owner string) error {
	if p == nil {
		return nil
	}
	if p.Version != NativePlayerIncomeVersion || p.OwnerID != owner || p.RulesHash != state.Rules.ContentHash || p.Turn < 0 || p.Turn > state.Phase.Turn || p.CityIDs == nil || p.OwnGold < 0 || p.OwnGold > math.MaxInt32 {
		return fmt.Errorf("invalid native actual income binding")
	}
	seen := map[string]bool{}
	for _, id := range p.CityIDs {
		if id == "" || seen[id] {
			return fmt.Errorf("invalid native actual income identity")
		}
		seen[id] = true
	}
	return nil
}
func beginNativePlayerIncome(state *State, owner string) (*NativePlayerIncome, error) {
	nation := nationForID(state, nationForPlayer(*state, owner))
	if nation == nil || nation.NativeEconomy == nil {
		return nil, ErrNativeEconomyUnavailable
	}
	old := nation.NativeEconomy.Income
	if old == nil || old.Turn < state.Phase.Turn {
		nation.NativeEconomy.Income = &NativePlayerIncome{Version: NativePlayerIncomeVersion, OwnerID: owner, RulesHash: state.Rules.ContentHash, Turn: state.Phase.Turn, CityIDs: []string{}}
	}
	p := nation.NativeEconomy.Income
	if p.Turn != state.Phase.Turn || p.Settled {
		return nil, fmt.Errorf("native actual income callback year already settled")
	}
	if err := validateNativePlayerIncome(*state, p, owner); err != nil {
		return nil, err
	}
	return p, nil
}
func creditNativeCityIncome(state *State, city *City, result *NativeCityEconomicResult) error {
	p, err := beginNativePlayerIncome(state, city.OwnerID)
	if err != nil {
		return err
	}
	for _, id := range p.CityIDs {
		if id == city.ID {
			return fmt.Errorf("native city income callback repeated")
		}
	}
	if result.NetGold < 0 {
		return fmt.Errorf("native negative actual city income unsupported")
	}
	owner := nationForPlayer(*state, city.OwnerID)
	delta := map[string]int64{owner: int64(result.NetGold)}
	if result.ConvertedGold > 0 {
		recipient := nationForPlayer(*state, city.NativeEconomy.ConvertedToPlayerID)
		if recipient == "" {
			return ErrNativeEconomyUnavailable
		}
		delta[recipient] += int64(result.ConvertedGold)
	}
	for id, amount := range delta {
		nation := nationForID(state, id)
		if nation == nil || int64(nation.Gold)+amount > math.MaxInt32 {
			return fmt.Errorf("native immediate city income overflow")
		}
	}
	if p.OwnGold+int64(result.NetGold) > math.MaxInt32 {
		return fmt.Errorf("native annual city income overflow")
	}
	for id, amount := range delta {
		nation := nationForID(state, id)
		nation.Gold += int(amount)
	}
	p.OwnGold += int64(result.NetGold)
	p.CityIDs = append(p.CityIDs, city.ID)
	return nil
}
func nativeActualIncomeYear(state State) int {
	if state.RecalculatedTurn > 0 {
		return state.RecalculatedTurn
	}
	return state.Phase.Turn
}
func preflightNativeCityIncomeReceipts(state State) error {
	year := nativeActualIncomeYear(state)
	for _, player := range state.Players {
		nation := nationForID(&state, player.NationID)
		if nation == nil || nation.NativeEconomy == nil || nation.NativeEconomy.Income == nil {
			return ErrNativeEconomyUnavailable
		}
		p := nation.NativeEconomy.Income
		if err := validateNativePlayerIncome(state, p, player.ID); err != nil {
			return err
		}
		if p.Turn != year || p.Settled {
			return ErrNativeEconomyUnavailable
		}
		paid := map[string]bool{}
		for _, id := range p.CityIDs {
			paid[id] = true
		}
		for _, city := range state.Cities {
			if city.OwnerID == player.ID && !paid[city.ID] {
				return ErrNativeEconomyUnavailable
			}
		}
	}
	return nil
}
