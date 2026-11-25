package engine

import (
	"context"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeGaiaTowerID(r *rules.RuntimeRules, id string) bool {
	return r != nil && r.NativeWorldUnion != nil && r.NativeWorldUnion.GaiaTowers != nil &&
		r.NativeWorldUnion.GaiaTowers.RecordPresent && r.NativeWorldUnion.GaiaTowers.ImprovementID == id
}

func nativeGaiaTowerWorkRecord(r *rules.RuntimeRules, record rules.NativePublicWorksRecord) bool {
	return nativeGaiaProfileEnabled(r) && nativeGaiaTowerID(r, record.ID) && record.TerraformTerrain == "" &&
		record.IntBorderRadius == 0 && record.SquaredBorderRadius == 0 && len(record.CanSee) == 0 && len(record.Flags) == 0 &&
		record.Class&(rules.NativePublicWorksClassRoad|rules.NativePublicWorksClassOceanRoad) == 0 && nativeImprovementConnectivity(r, record.ID) == nil
}

// Only the processing-tower installation effect is joined, not arbitrary
// capability, border, upgrade, or terrain-replacement work.
func nativeGaiaTowerEffect(r *rules.RuntimeRules, id, terrain string) (rules.NativePublicWorksEffect, bool) {
	effect, known := r.NativePublicWorks.Effect(id, terrain)
	return effect, known && effect.Cost > 0 && effect.Cost <= math.MaxInt32 && effect.Turns > 0 && len(effect.Flags) == 1 && effect.Flags[0] == "Endgame" &&
		effect.RadarRange >= 0 && effect.VisionRange >= effect.RadarRange &&
		effect.MovementCost == nil && effect.Food == 0 && effect.Production == 0 && effect.Gold == 0 && effect.DefenseBonus == 0 && effect.HealRate == 0 && effect.Freight == 0
}

func nativeGaiaTowerTile(s State, r *rules.RuntimeRules, tile Tile, record rules.NativePublicWorksRecord, n *Nation) (rules.RuntimeTerrainImprovementDefinition, bool, error) {
	var empty rules.RuntimeTerrainImprovementDefinition
	if _, city := cityByTile(s, tile.ID); city {
		return empty, false, nil
	}
	effect, supported := nativeGaiaTowerEffect(r, record.ID, tile.Terrain)
	if !supported || effect.EnableAdvance == "" || n.PublicWorks < effect.Cost {
		return empty, false, nil
	}
	// Do not copy the flat compatibility definition's first terrain effect.
	// Installation capabilities only enter the overlay at actual completion.
	terms, _, allowed := resolveNativeSimpleTerrainWork(r, record, rules.RuntimeTerrainImprovementDefinition{ID: record.ID}, tile.Terrain, n.Advances)
	if !allowed {
		return empty, false, nil
	}
	objects, err := nativeCellDBObjectsPrepared(s, r, tile)
	if err != nil {
		return empty, false, err
	}
	env, err := sourceCellEnvironmentPrepared(s, tile, r)
	if err != nil || env.Categories == nil {
		return empty, false, ErrNativeEconomyUnavailable
	}
	if env.Categories.Installation {
		return empty, false, nil
	}
	for _, object := range objects {
		if object.Kind != NativeCellObjectTradeRoute {
			return empty, false, nil // The joined path never replaces another improvement.
		}
	}
	return terms, true, nil
}

// CtpAi::BeginTurn -> BuildProcessingTowers -> tail CreateImprovement. This
// selects one affordable, currently visible owned site far from existing work.
func nativeSourceEndgameWorks(ctx context.Context, s State, actor string, round int32, r *rules.RuntimeRules) ([]NativeSourceEvent, error) {
	n, minTowers, err := nativeSourceImprovementGaiaContext(&s, actor, r)
	if err != nil {
		return nil, err
	}
	coverage := 0.0
	for _, row := range r.NativeWorldUnion.Objects {
		if row.ID == "ENDGAME_PROCESSING_TOWER" && row.MinCoverage != nil {
			coverage = *row.MinCoverage
		}
	}
	needsCoverage := float64(n.NativeEconomy.Gaia.Coverage) < coverage
	if !needsCoverage && n.NativeEconomy.Gaia.Towers >= minTowers {
		// Static tower eligibility persists even after the network is complete.
		if nativeSourceRoadPrioritiesDue(round) {
			return nativeSourceTilePlacement(ctx, s, actor, r)
		}
		return nil, nil
	}
	if n.PublicWorks < 0 || n.PublicWorks > math.MaxInt32 || r.NativePublicWorks == nil || r.NativeCellObjectsVersion != rules.NativeCellObjectsVersion {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	if err := validateNativeTerrainWork(s, *n); err != nil {
		return nil, err
	}
	occupied := make(map[string]bool, len(s.Overlays))
	inProgress := int(n.NativeEconomy.Gaia.Towers)
	var towers []Tile
	for _, overlay := range s.Overlays {
		occupied[overlay.TileID] = true
		if overlay.OwnerID == actor && nativeGaiaTowerID(r, overlay.ImprovementID) {
			if tile, ok := tileByID(s, overlay.TileID); ok {
				towers = append(towers, tile)
			}
			if !completedNativeGaiaTower(overlay, r) {
				inProgress++
			}
		}
	}
	// Include pending work when testing the minimum tower count.
	if !needsCoverage && inProgress >= int(minTowers) {
		return nil, nil
	}
	var record rules.NativePublicWorksRecord
	var index int
	for i, candidate := range r.NativePublicWorks.Records {
		if nativeGaiaTowerWorkRecord(r, candidate) {
			record, index = candidate, i+1
			break
		}
	}
	if index == 0 {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	visible := MovementSight(s, actor, false)
	var best Tile
	bestSpacing := -1
	for _, tile := range s.Tiles {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !visible[tile.ID] || tile.OwnerID != actor || occupied[tile.ID] {
			continue
		}
		_, allowed, err := nativeGaiaTowerTile(s, r, tile, record, n)
		if err != nil {
			return nil, err
		}
		spacing := math.MaxInt
		for _, center := range towers {
			spacing = min(spacing, s.TileDistance(center, tile))
		}
		if allowed && (spacing > bestSpacing || spacing == bestSpacing && (tile.X < best.X || tile.X == best.X && tile.Y < best.Y)) {
			bestSpacing = spacing
			best = tile
		}
	}
	if best.ID == "" {
		return nil, nil
	}
	return []NativeSourceEvent{{Kind: NativeSourceEventCreateImprovement, Actor: actor, SubjectID: best.ID, ImprovementSourceIndex: index}}, nil
}

func (trial *nativeSourceResolutionSession) createNativeGaiaTower(event NativeSourceEvent, record rules.NativePublicWorksRecord) error {
	s, r := trial.state, trial.runtime
	tile, known := tileByID(*s, event.SubjectID)
	if !known || tile.OwnerID != event.Actor || !MovementSight(*s, event.Actor, false)[tile.ID] {
		return nil
	}
	for _, overlay := range s.Overlays {
		if overlay.TileID == tile.ID {
			return nil
		}
	}
	n := nationForID(s, nationForPlayer(*s, event.Actor)) // Already bound by CreateImprovement inputs.
	terms, allowed, err := nativeGaiaTowerTile(*s, r, tile, record, n)
	if err != nil || !allowed {
		return err
	}
	if err := queuePaidTerrainImprovement(s, event.Actor, n, tile, terms, nil, r); err != nil {
		return err
	}
	return InsertNativeCellTerrainImprovement(trial.ctx, s, r, tile.ID, s.Overlays[len(s.Overlays)-1].ID)
}
