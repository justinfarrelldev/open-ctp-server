package engine

import (
	"context"
	"fmt"
	"math"
)

type SellBuildingPayload struct {
	CityID     string `json:"city_id"`
	BuildingID string `json:"building_id"`
}
type NativeBuildingSaleOption struct {
	BuildingID string `json:"building_id"`
	Gold       int    `json:"gold"`
}
type NativeBuildingSaleQuote struct {
	PlayerID  string                     `json:"player_id"`
	CityID    string                     `json:"city_id"`
	RulesHash string                     `json:"rules_hash"`
	Revision  int64                      `json:"revision"`
	Turn      int                        `json:"turn"`
	Options   []NativeBuildingSaleOption `json:"options"`
}

func (i *Inspector) OwnNativeBuildingSales(ctx context.Context, actor, cityID string) (*NativeBuildingSaleQuote, error) {
	if ctx == nil {
		return nil, fmt.Errorf("sale query requires context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if i == nil || !nativePipeline(i.runtime) {
		return nil, nil
	}
	n, known := i.cities[cityID]
	if !known || i.state.Cities[n].OwnerID != actor {
		return nil, nil
	}
	city := i.state.Cities[n]
	if city.NativeEconomy == nil {
		return nil, nil
	}
	if err := validateNativeCityEconomy(i.state, city, i.runtime); err != nil {
		return nil, err
	}
	out := &NativeBuildingSaleQuote{PlayerID: actor, CityID: cityID, RulesHash: i.state.Rules.ContentHash, Revision: i.state.Revision, Turn: i.state.Phase.Turn, Options: []NativeBuildingSaleOption{}}
	if city.NativeEconomy.ManualSaleTurn != nil && *city.NativeEconomy.ManualSaleTurn == i.state.Phase.Turn {
		return out, nil
	}
	actual := map[string]bool{}
	for _, building := range city.Buildings {
		actual[building.ID] = true
	}
	for _, asset := range i.runtime.NativeEconomy.Buildings {
		if !actual[asset.ID] {
			continue
		}
		gold, err := nativeInt(float64(asset.Cost) * i.runtime.NativeEconomy.PipelineConstants.BuildingProductionToValueModifier)
		if err != nil {
			return nil, err
		}
		out.Options = append(out.Options, NativeBuildingSaleOption{BuildingID: asset.ID, Gold: gold})
	}
	return out, nil
}
func sellNativeBuilding(state *State, actor string, payload SellBuildingPayload) error {
	inspector, err := NewInspector(*state)
	if err != nil {
		return err
	}
	quote, err := inspector.OwnNativeBuildingSales(context.Background(), actor, payload.CityID)
	if err != nil {
		return err
	}
	if quote == nil {
		return fmt.Errorf("native building sale unavailable")
	}
	price := -1
	for _, option := range quote.Options {
		if option.BuildingID == payload.BuildingID {
			price = option.Gold
			break
		}
	}
	if price < 0 {
		return fmt.Errorf("native building sale not eligible")
	}
	nation := nationForID(state, nationForPlayer(*state, actor))
	if nation == nil || int64(nation.Gold)+int64(price) > math.MaxInt32 {
		return fmt.Errorf("native sale treasury invalid")
	}
	city, known := cityByID(*state, payload.CityID)
	if !known {
		return ErrNativeEconomyUnavailable
	}
	if err := recordNativeGaiaBuildingChange(state, city, payload.BuildingID, -1, inspector.runtime); err != nil {
		return err
	}
	kept := city.Buildings[:0]
	for _, building := range city.Buildings {
		if building.ID != payload.BuildingID {
			kept = append(kept, building)
		}
	}
	city.Buildings = kept
	turn := state.Phase.Turn
	city.NativeEconomy = cloneNativeCityEconomy(city.NativeEconomy)
	city.NativeEconomy.ManualSaleTurn = &turn
	if city.NativeEconomy.TurnState != nil {
		city.NativeEconomy.TurnState.AlreadySoldBuilding = true
	}
	nation.Gold += price
	queue := city.Queue[:0]
	for _, item := range city.Queue {
		if requireProductionUnlock(*state, *city, item, inspector.runtime) == nil {
			queue = append(queue, item)
		}
	}
	city.Queue = queue
	return nil
}
