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
		if err := readNativeCitySaleOptions(ctx, &out, reader, actor, city.ID, p.Rules.ContentHash, p.Revision, p.Turn); err != nil {
			return nil, err
		}
	}
	return out, ctx.Err()
}

// A nil destination retains quote validation and ordered polls without constructing actions.
func readNativeCitySaleOptions(ctx context.Context, out *[]ActionProjection, reader nativeBuildingSaleReader, actor, cityID, rulesHash string, revision int64, turn int) error {
	quote, err := reader.OwnNativeBuildingSales(ctx, actor, cityID)
	if err != nil {
		return err
	}
	if quote == nil {
		return nil
	}
	if quote.PlayerID != actor || quote.CityID != cityID || quote.RulesHash != rulesHash || quote.Revision != revision || quote.Turn != turn || quote.Options == nil || len(quote.Options) > 65536 {
		return fmt.Errorf("unbound/incomplete building sale quote")
	}
	seen := make(map[string]bool, len(quote.Options))
	for _, option := range quote.Options {
		if err := ctx.Err(); err != nil {
			return err
		}
		if option.BuildingID == "" || option.Gold < 0 || seen[option.BuildingID] {
			return fmt.Errorf("invalid/duplicate building sale option")
		}
		seen[option.BuildingID] = true
		if out != nil {
			*out = append(*out, action(engine.CommandSellBuilding, "sell-building", cityID, option.BuildingID, engine.SellBuildingPayload{CityID: cityID, BuildingID: option.BuildingID}, []string{"city_id", "building_id"}))
		}
	}
	return nil
}
