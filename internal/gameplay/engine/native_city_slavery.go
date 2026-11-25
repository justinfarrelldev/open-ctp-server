package engine

import (
	"fmt"
	"math"
)

const NativeCitySlaveryVersion = "ctp2-city-slave-origin-bits-v1"

// Source CityData keeps a CITY bitset of original source player slots, not
// per-population origin counts. Parent native city cache supplies owner/city/pin
// binding. Nil is unknown history, never permission to reconstruct provenance.
type NativeCitySlaveryState struct {
	Version string `json:"version"`
	Origins uint32 `json:"origins"`
}

func (p *NativeCitySlaveryState) UnmarshalJSON(raw []byte) error {
	type plain NativeCitySlaveryState
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	if next.Version != NativeCitySlaveryVersion {
		return fmt.Errorf("unsupported native city slavery version")
	}
	*p = NativeCitySlaveryState(next)
	return nil
}
func cloneNativeCitySlavery(p *NativeCitySlaveryState) *NativeCitySlaveryState {
	if p == nil {
		return nil
	}
	next := *p
	return &next
}
func validateNativeCitySlavery(city City) error {
	if city.NativeEconomy == nil || city.NativeEconomy.Slavery == nil {
		return nil
	}
	p := city.NativeEconomy.Slavery
	slaves := city.Specialists["POP_SLAVE"]
	if p.Version != NativeCitySlaveryVersion || slaves < 0 || slaves > math.MaxInt16 || slaves == 0 && p.Origins != 0 {
		return fmt.Errorf("invalid native city slave-origin history")
	}
	return nil
}
func nativeCitySlaveOrigins(state State, cityID string) (uint32, error) {
	if state.NativeSourcePreflight || state.NativePhysicalOrderError != nil {
		return 0, ErrNativeSourceFrameUnavailable
	}
	city, known := cityByID(state, cityID)
	if !known {
		return 0, ErrNativeEconomyUnavailable
	}
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		return 0, err
	}
	if err := validateNativeCityEconomyIdentity(state, *city, runtime); err != nil {
		return 0, err
	}
	if city.NativeEconomy.Slavery == nil {
		return 0, ErrNativeEconomyUnavailable
	}
	if err := validateNativeCitySlavery(*city); err != nil {
		return 0, err
	}
	return city.NativeEconomy.Slavery.Origins, nil
}

// Mirrors ChangeSpecialists(POP_SLAVE): only removing the LAST slave clears all
// origin bits. Mutators call this at the real change, never a read-time repair.
func clearNativeSlaveOriginsIfEmpty(city *City) {
	if city == nil || city.NativeEconomy == nil || city.NativeEconomy.Slavery == nil || city.Specialists["POP_SLAVE"] > 0 {
		return
	}
	city.NativeEconomy = cloneNativeCityEconomy(city.NativeEconomy)
	city.NativeEconomy.Slavery.Origins = 0
}
