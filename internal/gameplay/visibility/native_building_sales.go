package visibility

import (
	"context"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

type nativeBuildingSaleReader interface {
	OwnNativeBuildingSales(context.Context, string, string) (*engine.NativeBuildingSaleQuote, error)
}

// The production caller passes the SAME prepared canonical Inspector used by
// ProjectContext. This adapter owns transport validation, not source prices or
// permission: normal ordinary execution independently checks the actual state.
func nativeBuildingSaleActions(ctx context.Context, p Projection, actor string, reader nativeBuildingSaleReader) ([]ActionProjection, error) {
	if ctx == nil {
		return nil, fmt.Errorf("building sale projection requires context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if actor != p.ViewerPlayerID {
		return nil, fmt.Errorf("building sale viewer mismatch")
	}
	out := []ActionProjection{}
	if reader == nil || p.Rules == nil {
		return out, nil
	}
	for _, city := range p.Cities {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if city.OwnerID != actor || city.Stale || city.Observed != p.Turn {
			continue
		}
		quote, err := reader.OwnNativeBuildingSales(ctx, actor, city.ID)
		if err != nil {
			return nil, err
		}
		if quote == nil {
			continue
		}
		if quote.PlayerID != actor || quote.CityID != city.ID || quote.RulesHash != p.Rules.ContentHash || quote.Revision != p.Revision || quote.Turn != p.Turn || quote.Options == nil || len(quote.Options) > 65536 {
			return nil, fmt.Errorf("unbound/incomplete building sale quote")
		}
		seen := make(map[string]bool, len(quote.Options))
		for _, option := range quote.Options {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if option.BuildingID == "" || option.Gold < 0 || seen[option.BuildingID] {
				return nil, fmt.Errorf("invalid/duplicate building sale option")
			}
			seen[option.BuildingID] = true
			out = append(out, action(engine.CommandSellBuilding, "sell-building", city.ID, option.BuildingID, engine.SellBuildingPayload{CityID: city.ID, BuildingID: option.BuildingID}, []string{"city_id", "building_id"}))
		}
	}
	return out, ctx.Err()
}
