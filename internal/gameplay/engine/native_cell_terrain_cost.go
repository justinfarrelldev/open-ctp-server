package engine

import (
	"context"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Cell::CalcTerrainMoveCost is an ACTUAL callback. The cache may legitimately
// differ from a freshly calculated minimum after an InsertDB duplicate return.
func sourceCellTerrainMoveCost(runtime *rules.RuntimeRules, tile Tile, objects []NativeCellObject, hasCity bool) (int, error) {
	terrain, known := runtime.Movement.Terrain(tile.Terrain)
	if !known {
		return 0, ErrNativeEconomyUnavailable
	}
	cost := terrain.Cost
	if hasCity && terrain.CityCost > 0 {
		cost = min(cost, terrain.CityCost)
	}
	if tile.River && terrain.RiverCost > 0 {
		cost = min(cost, terrain.RiverCost)
	}
	for n := len(objects) - 1; n >= 0; n-- {
		object := objects[n]
		if object.Kind != NativeCellObjectDBImprovement {
			continue
		}
		effect, applicable, err := currentNativeImprovementEffect(runtime, object.ID, tile.Terrain)
		if err != nil {
			return 0, err
		}
		if applicable && effect.MovementCost != nil {
			cost = min(cost, *effect.MovementCost)
		}
	}
	// Never reproduce the source's unchecked sint16 wrap/assertion-only invalid
	// divisor. Raw definitions (including explicit0) are retained, not repaired.
	if cost <= 0 || cost > math.MaxInt16 {
		return 0, fmt.Errorf("native cell movement cost outside positive source range")
	}
	return cost, nil
}
func (p *nativeCellObjectsContext) setEnvTerrainMoveCost(tile Tile, objects *NativeCellObjects, env *NativeCellEnvironment) error {
	cost, err := sourceCellTerrainMoveCost(p.runtime, tile, objects.Objects, p.cityTiles[tile.ID])
	if err != nil {
		return err
	}
	env.TerrainMoveCost = &cost
	return nil
}
func (p *nativeCellObjectsContext) recalculateTerrainMoveCost(ctx context.Context, tileID string) error {
	if err := nativeCellMutationContext(ctx, p.state); err != nil {
		return err
	}
	index, err := p.cell(tileID)
	if err != nil {
		return err
	}
	tile := p.state.Tiles[index]
	env := cloneNativeCellEnvironment(tile.NativeEnvironment)
	if err := p.setEnvTerrainMoveCost(tile, tile.NativeCellObjects, env); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	p.state.Tiles[index].NativeEnvironment = env
	return nil
}

// RecalculateNativeCellTerrainMoveCost is the shared actual PW Complete/SetEnv
// callback in an owned trial, not a query, constructor repair, or purchase API.
func RecalculateNativeCellTerrainMoveCost(ctx context.Context, state *State, runtime *rules.RuntimeRules, tileID string) error {
	if err := nativeCellMutationContext(ctx, state); err != nil {
		return err
	}
	p, err := prepareNativeCellObjects(state, runtime)
	if err != nil {
		return err
	}
	return p.recalculateTerrainMoveCost(ctx, tileID)
}
