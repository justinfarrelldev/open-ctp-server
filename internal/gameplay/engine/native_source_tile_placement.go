package engine

import (
	"context"
	"math"
	"strconv"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Governor::PlaceTileImprovements1049 clears its shared scratch queue before
// generating candidates, and again before returning. The intermediate ranks,
// ordering and candidate list have no canonical consumer except queued
// CreateImprovement events. Under AI-051's checked nonnegative price policy
// (missing/negative/overflowed prices are not purchasable), available PW <= 0
// its STRICT spent+price < available condition cannot succeed for ANY candidate
// ordering. Preserve unknown ranks rather than evaluating them as invented0.
// ComputeRoadPriorities is also bounded to no nonself neighbor here.
func nativeSourceTilePlacementCannotEmit(ctx context.Context, state State, actor string, r *rules.RuntimeRules) (bool, error) {
	if ctx == nil {
		return false, ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	cities, err := SourceActorCityRoster(state, actor)
	if err != nil {
		return false, err
	}
	if len(cities) == 0 {
		// Both source candidate loops are empty. AI-051: use a safe empty
		// range, not the original out-of-bounds &s_tiQueue[0] expression.
		return true, nil
	}
	if len(cities) > 1 || r == nil {
		return false, nil
	}
	if r.NativePublicWorks == nil {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	if err := rules.ValidateNativePublicWorks(r.NativePublicWorks); err != nil {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	for _, record := range r.NativePublicWorks.Records {
		if record.Default != nil && (record.Default.Cost < 0 || record.Default.Cost > math.MaxInt32) {
			return false, ErrNativeSourceTurnCallbacksUnavailable
		}
		for _, effect := range record.Effects {
			if effect.Cost < 0 || effect.Cost > math.MaxInt32 {
				return false, ErrNativeSourceTurnCallbacksUnavailable
			}
		}
	}
	n := nationForID(&state, nationForPlayer(state, actor))
	if n == nil || n.NativeEconomy == nil || n.NativeEconomy.RulesHash != state.Rules.ContentHash || n.PublicWorks < 0 || n.PublicWorks > math.MaxInt32 {
		return false, ErrNativeEconomyUnavailable
	}
	cursor, err := nativeParticipantCursorFor(state, actor, r)
	if err != nil || cursor == nil {
		return false, ErrNativeSourceFrameUnavailable
	}
	program, err := r.NativeController.Program()
	if err != nil {
		return false, err
	}
	_, strategy, err := program.AdvanceRetainedStrategy(cursor.CurrentStrategy, nil)
	if err != nil {
		return false, err
	}
	// Reserve is explicitly initialized to0 in the source, unlike max_eval.
	reserve := int64(0)
	if raw, present := strategy.Scalar("PublicWorksReserve"); present {
		reserve, err = strconv.ParseInt(raw, 10, 32)
		if err != nil || reserve < 0 {
			return false, ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	// AI-051: do not reproduce an uninitialized/negative partial-sort bound.
	raw, present := strategy.Scalar("MaxEvalTileImprovements")
	maximum, err := strconv.ParseInt(raw, 10, 32)
	if !present || err != nil || maximum < 0 {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	available := int64(n.PublicWorks) - reserve
	if available <= 0 {
		return true, ctx.Err()
	}
	// A positive balance is not necessarily spendable. Bound every possible
	// ordinary yield candidate's price without choosing its unknown utility.
	// Terraforming has a different price reader and stays closed here.
	minimum := nativeSourceTilePlacementPriceFloor(state, actor, cities[0], r)
	return minimum != nil && available <= *minimum, ctx.Err()
}

// The floor deliberately includes even unreachable/obsolete ordinary records:
// that can only LOWER it and make the proof more conservative. No particular
// improvement, target or source rank is selected. Only own influenced terrain
// is inspected to exclude FindBestTileImprovement's direct terraform branches.
func nativeSourceTilePlacementPriceFloor(state State, actor, cityID string, r *rules.RuntimeRules) *int64 {
	city, known := cityByID(state, cityID)
	if !known || city.OwnerID != actor || city.NativeEconomy == nil || city.NativeEconomy.Size == nil || r == nil || r.NativePublicWorks == nil {
		return nil
	}
	center, known := tileByID(state, city.TileID)
	if !known || center.InfluenceCityID != city.ID || center.OwnerID != actor {
		return nil
	}
	for _, tile := range state.Tiles {
		if tile.InfluenceCityID != city.ID {
			continue
		}
		terrain := effectiveTerrainAtTile(state, tile)
		if _, known := r.Movement.Terrain(terrain); !known {
			return nil
		}
		switch terrain {
		case "TERRAIN_DEAD", "TERRAIN_GLACIER", "TERRAIN_SWAMP", "TERRAIN_TUNDRA", "TERRAIN_DESERT":
			return nil // source may directly choose a transform, not an effect price
		}
	}
	var minimum *int64
	for _, record := range r.NativePublicWorks.Records {
		consider := func(effect rules.NativePublicWorksEffect) bool {
			if effect.Food <= 0 && effect.Production <= 0 && effect.Gold <= 0 {
				return true // GetBestFoodProdGoldImprovement cannot select it
			}
			if record.TerraformTerrain != "" || effect.Cost < 0 || effect.Cost > math.MaxInt32 {
				return false
			}
			price := int64(effect.Cost)
			if minimum == nil || price < *minimum {
				minimum = &price
			}
			return true
		}
		for _, effect := range record.Effects {
			if !consider(effect) {
				return nil
			}
		}
		if record.Default != nil && !consider(*record.Default) {
			return nil
		}
	}
	return minimum
}
