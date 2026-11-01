package engine

import (
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const NativeCityGoodDistancesVersion = "ctp2-source-city-good-distances-v1"

// Physical city-lifetime child: the enclosing native city cache binds city,
// original creation turn and rules. Capture does not reinitialize this array.
type NativeCityGoodDistances struct {
	Version   string               `json:"version"`
	Distances []NativeGoodDistance `json:"distances"`
}

func (p *NativeGoodDistance) UnmarshalJSON(raw []byte) error {
	type plain NativeGoodDistance
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	*p = NativeGoodDistance(next)
	return nil
}
func (p *NativeCityGoodDistances) UnmarshalJSON(raw []byte) error {
	if len(raw) > 8<<20 {
		return fmt.Errorf("city good distances exceed bound")
	}
	type plain NativeCityGoodDistances
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	*p = NativeCityGoodDistances(next)
	return nil
}
func cloneNativeCityGoodDistances(p *NativeCityGoodDistances) *NativeCityGoodDistances {
	if p == nil {
		return nil
	}
	next := *p
	next.Distances = append([]NativeGoodDistance{}, p.Distances...)
	return &next
}
func validateNativeCityGoodDistances(p *NativeCityGoodDistances, runtime *rules.RuntimeRules) error {
	if p == nil {
		return nil
	}
	if runtime == nil || runtime.NativeGoods == nil || runtime.NativeCellObjectsVersion != rules.NativeCellObjectsVersion || p.Version != NativeCityGoodDistancesVersion || p.Distances == nil || len(p.Distances) != len(runtime.NativeGoods.Records) {
		return ErrNativeEconomyUnavailable
	}
	for n, row := range p.Distances {
		if row.ID != runtime.NativeGoods.Records[n].ID || row.Cost < 0 {
			return fmt.Errorf("invalid source city good distance")
		}
	}
	return nil
}

// SourceResourceTradeValue is TradeRouteData::GetValue's RESOURCE branch.
// It consumes the destination's constructor-retained distance, never today's
// geometric/path/visible distance or the source city's working-good list.
func SourceResourceTradeValue(state State, destinationID, goodID string) (int32, error) {
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		return 0, err
	}
	city, ok := cityByID(state, destinationID)
	if !ok || city.NativeEconomy == nil || city.NativeEconomy.GoodDistances == nil {
		return 0, ErrNativeEconomyUnavailable
	}
	if err := validateNativeCityEconomy(state, *city, runtime); err != nil {
		return 0, err
	}
	base, err := SourceGoodValue(state, goodID)
	if err != nil {
		return 0, err
	}
	for _, row := range city.NativeEconomy.GoodDistances.Distances {
		if row.ID != goodID {
			continue
		}
		value := math.Trunc(base * float64(row.Cost))
		if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 || value > math.MaxInt32 {
			return 0, fmt.Errorf("source resource trade value overflow")
		}
		return int32(value), nil // Source truncates once after the double product.
	}
	return 0, ErrNativeEconomyUnavailable
}
