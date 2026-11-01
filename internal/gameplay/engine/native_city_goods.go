package engine

import (
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const NativeCityGoodsVersion = "ctp2-source-city-goods-v1"

// Resources::m_supply counters in source DB order. Display City.Goods is not
// authority: it discards multiplicity, partial-ring and callback chronology.
type NativeCityGoodSupply struct {
	ID         string `json:"id"`
	Collecting int32  `json:"collecting"`
	Buying     int32  `json:"buying"`
	Selling    int32  `json:"selling"`
}
type NativeCityGoods struct {
	Version   string                 `json:"version"`
	Resources []NativeCityGoodSupply `json:"resources"`
}

func (p *NativeCityGoodSupply) UnmarshalJSON(raw []byte) error {
	type plain NativeCityGoodSupply
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	*p = NativeCityGoodSupply(next)
	return nil
}
func (p *NativeCityGoods) UnmarshalJSON(raw []byte) error {
	if len(raw) > 8<<20 {
		return fmt.Errorf("city resource counters exceed bound")
	}
	type plain NativeCityGoods
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	*p = NativeCityGoods(next)
	return nil
}
func cloneNativeCityGoods(p *NativeCityGoods) *NativeCityGoods {
	if p == nil {
		return nil
	}
	next := *p
	next.Resources = append([]NativeCityGoodSupply{}, p.Resources...)
	return &next
}
func validateNativeCityGoods(p *NativeCityGoods, runtime *rules.RuntimeRules) error {
	if p == nil {
		return nil
	}
	if runtime == nil || runtime.NativeGoods == nil || p.Version != NativeCityGoodsVersion || p.Resources == nil || len(p.Resources) != len(runtime.NativeGoods.Records) {
		return ErrNativeEconomyUnavailable
	}
	for n, row := range p.Resources {
		if row.ID != runtime.NativeGoods.Records[n].ID || row.Collecting < 0 || row.Buying < 0 || row.Selling < 0 {
			return fmt.Errorf("invalid source city resource count")
		}
	}
	return nil
}
func freshNativeCityGoods(state State, city City, runtime *rules.RuntimeRules) (*NativeCityGoods, error) {
	if runtime.NativeGoods == nil {
		return nil, nil
	}
	if state.NativeSourcePreflight {
		return nil, fmt.Errorf("probe cannot construct city resources")
	}
	tile, known := tileByID(state, city.TileID)
	if !known {
		return nil, ErrNativeEconomyUnavailable
	}
	p := &NativeCityGoods{Version: NativeCityGoodsVersion, Resources: make([]NativeCityGoodSupply, len(runtime.NativeGoods.Records))}
	found := tile.GoodID == ""
	for n, row := range runtime.NativeGoods.Records {
		p.Resources[n].ID = row.ID
		if tile.GoodID == row.ID {
			p.Resources[n].Collecting = 1
			found = true
		}
	}
	if !found {
		return nil, fmt.Errorf("city center good has no source record")
	}
	return p, nil
}

// OwnNativeCityGoods returns retained actual supply, never a forecast/new-map
// reconstruction. It is not a source-event or historical permission token.
func OwnNativeCityGoods(state State, cityID, actor string) ([]NativeCityGoodSupply, error) {
	city, known := cityByID(state, cityID)
	if !known || city.OwnerID != actor {
		return nil, nil
	}
	if city.NativeEconomy == nil || city.NativeEconomy.Goods == nil {
		return nil, ErrNativeEconomyUnavailable
	}
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		return nil, err
	}
	if err := validateNativeCityEconomy(state, *city, runtime); err != nil {
		return nil, err
	}
	return append([]NativeCityGoodSupply{}, city.NativeEconomy.Goods.Resources...), nil
}
