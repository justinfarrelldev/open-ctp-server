package engine

import "fmt"

const NativeOwnedCityOrderVersion = "ctp2-source-physical-city-order-v1"

// Physical all-controller player city array. This is not AI event memory and
// cannot be initialized from a nonempty snapshot with unknown birth chronology.
type NativeOwnedCityOrder struct {
	Version   string   `json:"version"`
	OwnerID   string   `json:"owner_id"`
	RulesHash string   `json:"rules_hash"`
	IDs       []string `json:"ids"`
}

func (p *NativeOwnedCityOrder) UnmarshalJSON(raw []byte) error {
	type plain NativeOwnedCityOrder
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	*p = NativeOwnedCityOrder(next)
	return nil
}
func validateNativeOwnedCityOrder(state State, p *NativeOwnedCityOrder, owner string) error {
	if p == nil {
		return nil
	}
	if p.Version != NativeOwnedCityOrderVersion || p.OwnerID != owner || p.RulesHash != state.Rules.ContentHash || p.IDs == nil {
		return fmt.Errorf("invalid native physical city order")
	}
	seen := map[string]bool{}
	for _, id := range p.IDs {
		if id == "" || seen[id] {
			return fmt.Errorf("invalid native physical city identity")
		}
		seen[id] = true
	}
	return nil
}
func appendNativeOwnedCity(state *State, owner, id string) {
	nation := nationForID(state, nationForPlayer(*state, owner))
	if nation == nil || nation.NativeEconomy == nil || nation.NativeEconomy.CityOrder == nil {
		return
	}
	order := nation.NativeEconomy.CityOrder
	for _, old := range order.IDs {
		if old == id {
			return
		}
	}
	order.IDs = append(order.IDs, id)
	runtime, err := runtimeRulesForState(*state)
	if err != nil {
		noteNativePhysicalMutation(state, err)
		return
	}
	if nativeMaterialEnabled(runtime) {
		nation.MaxCityCount = max(nation.MaxCityCount, len(order.IDs))
	}
	if err := registerNativeCapitalCityInsertion(state, owner, id, runtime); err != nil {
		noteNativePhysicalMutation(state, err)
	}
}
func removeNativeOwnedCity(state *State, owner, id, killer string) {
	nation := nationForID(state, nationForPlayer(*state, owner))
	if nation == nil || nation.NativeEconomy == nil || nation.NativeEconomy.CityOrder == nil {
		return
	}
	order := nation.NativeEconomy.CityOrder
	for n, old := range order.IDs {
		if old == id {
			order.IDs = append(order.IDs[:n], order.IDs[n+1:]...)
			clearNativeCapitalForRemovedCity(state, owner, id)
			if len(order.IDs) == 0 {
				runtime, err := runtimeRulesForState(*state)
				if err != nil {
					noteNativePhysicalMutation(state, err)
					return
				}
				recordNativePlayerAssetLoss(state, runtime, owner, killer, id, true)
			}
			return
		}
	}
}
func nativePipelineCityOrder(state State, actors ...string) ([]string, error) {
	actor := ""
	if len(actors) > 0 {
		actor = actors[0]
	}
	actual := map[string]string{}
	for _, city := range state.Cities {
		if actor != "" && city.OwnerID != actor {
			continue
		}
		actual[city.ID] = city.OwnerID
	}
	out := []string{}
	seen := map[string]bool{}
	for _, player := range state.Players {
		if actor != "" && player.ID != actor {
			continue
		}
		nation := nationForID(&state, player.NationID)
		if nation == nil || nation.NativeEconomy == nil || nation.NativeEconomy.CityOrder == nil {
			return nil, ErrNativeEconomyUnavailable
		}
		order := nation.NativeEconomy.CityOrder
		if err := validateNativeOwnedCityOrder(state, order, player.ID); err != nil {
			return nil, err
		}
		for _, id := range order.IDs {
			if seen[id] || actual[id] != player.ID {
				return nil, fmt.Errorf("native ordered physical city cohort mismatch")
			}
			seen[id] = true
			out = append(out, id)
		}
	}
	if len(seen) != len(actual) {
		return nil, ErrNativeEconomyUnavailable
	}
	return out, nil
}
