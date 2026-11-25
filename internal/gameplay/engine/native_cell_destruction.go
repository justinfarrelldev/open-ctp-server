package engine

import (
	"context"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// KillNativeTile is the atomic quiescent entry to CityEvent::KillTileEvent.
// Source event dispatchers use the private kernel in their existing owning
// trial; this is not a source callback/reference or permission to skip a queue.
func KillNativeTile(ctx context.Context, state *State, tileID string) error {
	if err := nativeCellMutationContext(ctx, state); err != nil {
		return err
	}
	rt, err := runtimeRulesForState(*state)
	if err != nil {
		return err
	}
	next, err := cloneOwnedState(*state)
	if err != nil {
		return err
	}
	copyAIObservationTrace(&next, *state)
	if err := killNativeTileInTrial(ctx, &next, rt, tileID); err != nil {
		return err
	}
	if err := ValidateState(next); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	*state = next
	return nil
}

func killNativeTileInTrial(ctx context.Context, state *State, rt *rules.RuntimeRules, tileID string) error {
	if err := nativeCellMutationContext(ctx, state); err != nil {
		return err
	}
	p, err := prepareNativeCellObjects(state, rt)
	if err != nil {
		return err
	}
	index, err := p.cell(tileID)
	if err != nil {
		return err
	}
	// Cell::GetCanDie is the current LAND bit, NOT TerrainRecord::CanDie.
	if state.Tiles[index].NativeEnvironment.Movement&rules.NativeMoveLand == 0 {
		return nil
	}
	if _, known := rt.Movement.Terrain("TERRAIN_DEAD"); !known {
		return ErrNativeEconomyUnavailable
	}
	if _, known := p.terrainMovement["TERRAIN_DEAD"]; !known {
		return ErrNativeEconomyUnavailable
	}
	return p.cutImprovements(ctx, tileID, "TERRAIN_DEAD")
}

// World::CutImprovements. newTerrain is the Cell::Kill prefix (which changes
// ONLY terrain); empty means no terrain mutation. Actual installation-tree and
// border ownership producers are still required, never guessed from overlays.
func (p *nativeCellObjectsContext) cutImprovements(ctx context.Context, tileID, newTerrain string) error {
	if err := nativeCellMutationContext(ctx, p.state); err != nil {
		return err
	}
	index, err := p.cell(tileID)
	if err != nil {
		return err
	}
	tile := p.state.Tiles[index]
	if tile.NativeEnvironment.Categories.Installation {
		return fmt.Errorf("native CutImprovements requires actual installation tree/pool destruction")
	}
	objects := append([]NativeCellObject(nil), tile.NativeCellObjects.Objects...)
	pending := map[string]bool{}
	for _, object := range objects {
		switch object.Kind {
		case NativeCellObjectDBImprovement:
			record := p.runtime.NativePublicWorks.Records[p.records[object.ID]]
			if record.IntBorderRadius != 0 || record.SquaredBorderRadius != 0 {
				return fmt.Errorf("native CutImprovements requires real border ownership teardown")
			}
		case NativeCellObjectTerrainImprovement:
			pending[object.ID] = true
		}
	}
	// A pool-only object cannot be silently adopted as a missing cell callback.
	for _, overlay := range p.state.Overlays {
		if overlay.TileID != tileID {
			continue
		}
		// A cleared raw category cannot hide an independently retained legacy
		// completed installation. Its real installation pool/tree is required;
		// an UNDER-CONSTRUCTION object has not created that installation yet.
		completedInstallation := overlay.Remaining == 0 && (overlay.Airport || overlay.Radar || overlay.ListeningPost || overlay.CanUpgrade || overlay.Endgame || overlay.Freight != 0 || overlay.IntBorderRadius != 0 || overlay.SquaredBorderRadius != 0)
		if completedInstallation {
			return fmt.Errorf("native destruction requires actual completed installation teardown")
		}
		if overlay.Kind == "terraform" || overlay.Kind == "improvement" && !pending[overlay.ID] {
			return fmt.Errorf("native destruction lacks actual improvement membership")
		}
	}
	env := cloneNativeCellEnvironment(tile.NativeEnvironment)
	if newTerrain != "" {
		tile.Terrain = newTerrain
		env.TerrainID = newTerrain
	}
	env.Categories.RoadLevel, env.Categories.IrrigationLevel, env.Categories.MineLevel = 0, 0, 0
	env.Categories.Installation, env.Categories.CanalTunnel = false, false
	env.CanalTunnelCleared = true
	// SetEnv calls CalcTerrainMoveCost BEFORE pool/DB removal. Do not erase the
	// old mixed array early or use a freshly reconstructed improvement census.
	if err := p.setEnvTerrainMoveCost(tile, tile.NativeCellObjects, env); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	tile.NativeEnvironment = env
	p.state.Tiles[index] = tile
	// Actual pending TerrainImprovement::Kill removes its cell reference and
	// pool object, not completed DB records and not a material refund.
	for n := len(objects) - 1; n >= 0; n-- {
		object := objects[n]
		if object.Kind != NativeCellObjectTerrainImprovement {
			continue
		}
		if err := p.mutatePoolObject(ctx, tileID, object.Kind, object.ID, false); err != nil {
			return err
		}
		found := false
		for j, overlay := range p.state.Overlays {
			if overlay.ID == object.ID {
				p.state.Overlays = append(p.state.Overlays[:j], p.state.Overlays[j+1:]...)
				found = true
				break
			}
		}
		if !found {
			return ErrNativeEconomyUnavailable
		}
		delete(p.improvements, object.ID)
	}
	// AI-103: remove exactly EACH source record. The original ignored-type
	// deletion loses later border consequences; positive borders remain denied.
	for n := len(objects) - 1; n >= 0; n-- {
		if objects[n].Kind == NativeCellObjectDBImprovement {
			if err := p.removeDBImprovement(ctx, tileID, objects[n].ID); err != nil {
				return err
			}
		}
	}
	tile = p.state.Tiles[index]
	env = cloneNativeCellEnvironment(tile.NativeEnvironment)
	if err := p.calcMovementType(tile, tile.NativeCellObjects, env); err != nil {
		return err
	}
	if err := p.setEnvTerrainMoveCost(tile, tile.NativeCellObjects, env); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	p.state.Tiles[index].NativeEnvironment = env
	// KillTileEvent repeats CalcTerrainMoveCost after CutImprovements. Same
	// shared getter, no RNG/dedup/resource/route/owner rewrite is introduced.
	return p.recalculateTerrainMoveCost(ctx, tileID)
}
