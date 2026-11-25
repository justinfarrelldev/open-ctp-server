package engine

import (
	"context"
	"slices"
	"sort"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func completedNativeGaiaTower(overlay TileOverlay, r *rules.RuntimeRules) bool {
	return overlay.Kind == "improvement" && overlay.Remaining == 0 &&
		(overlay.NativeWork == nil || !overlay.NativeWork.Pending) && nativeGaiaTowerID(r, overlay.ImprovementID)
}

func nativeGaiaTowerWorkEffect(s State, o TileOverlay, r *rules.RuntimeRules) (rules.NativePublicWorksEffect, bool) {
	var empty rules.NativePublicWorksEffect
	w := o.NativeWork
	if w == nil || !w.Started || !nativeGaiaTowerID(r, o.ImprovementID) || r.NativePublicWorks == nil ||
		o.Kind != "improvement" || o.TargetTerrain != "" || o.PollutionDelta != 0 || o.NativeConnectivity != nil || o.MovementCostDelta != 0 ||
		o.YieldFood != 0 || o.YieldProduction != 0 || o.YieldGold != 0 || o.Airport || o.Radar || o.ListeningPost || o.CanUpgrade ||
		o.DefenseBonusPercent != 0 || o.HealRatePercent != 0 || o.Freight != 0 || len(o.CanSee) != 0 || o.IntBorderRadius != 0 || o.SquaredBorderRadius != 0 {
		return empty, false
	}
	for _, record := range r.NativePublicWorks.Records {
		if record.ID != o.ImprovementID {
			continue
		}
		if !nativeGaiaTowerWorkRecord(r, record) {
			return empty, false
		}
		tile, known := tileByID(s, o.TileID)
		if !known {
			return empty, false
		}
		effect, supported := nativeGaiaTowerEffect(r, record.ID, tile.Terrain)
		if !supported || int(w.MaterialCost) != effect.Cost || o.Remaining < 0 || o.Remaining > effect.Turns {
			return empty, false
		}
		if w.Pending {
			return effect, !o.Endgame && o.VisionRange == 0 && o.RadarRange == 0
		}
		return effect, o.Endgame && o.Remaining == 0 && o.VisionRange == effect.VisionRange && o.RadarRange == effect.RadarRange
	}
	return empty, false
}

// Retire the live TerrainImprovement cell object and create its physical
// installation before the GaiaController ImprovementComplete post callback.
func completeNativeGaiaTower(ctx context.Context, s *State, r *rules.RuntimeRules, o *TileOverlay) error {
	effect, supported := nativeGaiaTowerWorkEffect(*s, *o, r)
	if !supported || !o.NativeWork.Pending || o.Remaining != 0 {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	cells, err := prepareNativeCellObjects(s, r)
	if err != nil {
		return err
	}
	index, err := cells.cell(o.TileID)
	if err != nil {
		return err
	}
	tile := s.Tiles[index]
	pending := NativeCellObject{Kind: NativeCellObjectTerrainImprovement, ID: o.ID}
	if tile.OwnerID != o.OwnerID || cells.cityTiles[tile.ID] || tile.NativeEnvironment.Categories.Installation ||
		!slices.Contains(tile.NativeCellObjects.Objects, pending) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	for _, object := range tile.NativeCellObjects.Objects {
		if object != pending && object.Kind != NativeCellObjectTradeRoute {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	if err := cells.insertDBImprovement(ctx, o.TileID, o.ImprovementID); err != nil {
		return err
	}
	if err := cells.mutatePoolObject(ctx, o.TileID, pending.Kind, pending.ID, false); err != nil {
		return err
	}
	tile = s.Tiles[index]
	env := cloneNativeCellEnvironment(tile.NativeEnvironment)
	env.Categories.Installation = true
	if err := cells.setEnvTerrainMoveCost(tile, tile.NativeCellObjects, env); err != nil {
		return err
	}
	s.Tiles[index].NativeEnvironment = env
	o.NativeWork.CompleteSerial = 0
	o.NativeWork.Pending = false
	o.Endgame, o.VisionRange, o.RadarRange = true, effect.VisionRange, effect.RadarRange
	return recordNativeGaiaInstallationChange(s, *o, false)
}

// Filter actual physical instances and refresh each affected owner once. The
// source caches and overlay list publish together; borrowed backing arrays and
// the original world are untouched if any owner history is unavailable.
func removePhysicalOverlays(s *State, remove func(TileOverlay) bool) error {
	if s == nil || remove == nil {
		return ErrNativeSourceFrameUnavailable
	}
	kept := make([]TileOverlay, 0, len(s.Overlays))
	removed := []TileOverlay{}
	for _, overlay := range s.Overlays {
		if remove(overlay) {
			removed = append(removed, overlay)
		} else {
			kept = append(kept, overlay)
		}
	}
	if len(removed) == 0 {
		return nil
	}
	r, err := runtimeRulesForState(*s)
	if err != nil {
		return err
	}
	trial := *s
	if err := unlinkRemovedNativeTerrainWork(&trial, r, removed); err != nil {
		return err
	}
	trial.Overlays = kept
	trial.Nations = append([]Nation(nil), s.Nations...)
	if nativeGaiaProfileEnabled(r) {
		owners := map[string]bool{}
		var cells *nativeCellObjectsContext
		for _, overlay := range removed {
			if completedNativeGaiaTower(overlay, r) {
				if overlay.NativeWork != nil {
					if cells == nil {
						trial.Tiles = slices.Clone(trial.Tiles)
						cells, err = prepareNativeCellObjects(&trial, r)
						if err != nil {
							return err
						}
					}
					i, err := cells.cell(overlay.TileID)
					if err != nil {
						return err
					}
					tile := trial.Tiles[i]
					if tile.NativeCellObjects == nil || !slices.Contains(tile.NativeCellObjects.Objects, NativeCellObject{Kind: NativeCellObjectDBImprovement, ID: overlay.ImprovementID}) || tile.NativeEnvironment == nil || tile.NativeEnvironment.Categories == nil || !tile.NativeEnvironment.Categories.Installation {
						return ErrNativeSourceFrameUnavailable
					}
					if err = cells.removeDBImprovement(context.Background(), tile.ID, overlay.ImprovementID); err != nil {
						return err
					}
					env := cloneNativeCellEnvironment(tile.NativeEnvironment)
					env.Categories.Installation = false
					if err = cells.setEnvTerrainMoveCost(tile, trial.Tiles[i].NativeCellObjects, env); err != nil {
						return err
					}
					trial.Tiles[i].NativeEnvironment = env
				}
				owners[overlay.OwnerID] = true
			}
		}
		ordered := make([]string, 0, len(owners))
		for owner := range owners {
			ordered = append(ordered, owner)
		}
		sort.Strings(ordered)
		for _, owner := range ordered {
			if err := refreshNativeGaiaInstallationOwner(&trial, owner, true); err != nil {
				return err
			}
		}
	}
	s.Tiles = trial.Tiles
	s.Overlays = kept
	for i := range s.Nations {
		s.Nations[i].NativeEconomy = trial.Nations[i].NativeEconomy
	}
	return nil
}

func recordNativeGaiaInstallationChange(s *State, overlay TileOverlay, removal bool) error {
	if s == nil {
		return ErrNativeSourceFrameUnavailable
	}
	r, err := runtimeRulesForState(*s)
	if err != nil {
		return err
	}
	if !nativeGaiaProfileEnabled(r) {
		return nil
	}
	if !completedNativeGaiaTower(overlay, r) {
		return nil
	}
	return refreshNativeGaiaInstallationOwner(s, overlay.OwnerID, removal)
}

// Called AFTER the actual physical installation list/lifetime change. Rebuild
// the source's coverage cache from owned installation instances; never infer
// satellite launch history or repair missing old controller state.
func refreshNativeGaiaInstallationOwner(s *State, owner string, removal bool) error {
	if s == nil {
		return ErrNativeSourceFrameUnavailable
	}
	r, err := runtimeRulesForState(*s)
	if err != nil {
		return err
	}
	if !nativeGaiaProfileEnabled(r) {
		return nil
	}
	n := nationForID(s, nationForPlayer(*s, owner))
	if n == nil || n.NativeEconomy == nil || n.NativeEconomy.Gaia == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	next := cloneNativeNationEconomy(n.NativeEconomy)
	if err := recomputeNativeGaiaCoverage(*s, owner, next.Gaia, r); err != nil {
		return err
	}
	trial := *s
	trial.Nations = append([]Nation(nil), s.Nations...)
	nationForID(&trial, n.ID).NativeEconomy = next
	if removal {
		ready, err := nativeGaiaCanStartCountdown(trial, owner, r)
		if err != nil {
			return err
		}
		if !ready {
			next.Gaia.CompletedTurn = -1
		}
	}
	n.NativeEconomy = next
	return nil
}
