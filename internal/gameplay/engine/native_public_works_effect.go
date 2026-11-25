package engine

import (
	"errors"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

var ErrNativePublicWorksEffectUnknown = errors.New("native current terrain improvement effect unavailable")

// CURRENT terrain effect, shared by native physical consumers. A known source
// record with no applicable effect is known NONE; missing source is UNKNOWN.
// Neither a retained overlay identity nor its old flat snapshot grants effects.
func currentNativeImprovementEffect(runtime *rules.RuntimeRules, id, terrain string) (rules.NativePublicWorksEffect, bool, error) {
	if runtime == nil || runtime.NativePublicWorks == nil {
		return rules.NativePublicWorksEffect{}, false, ErrNativePublicWorksEffectUnknown
	}
	found := false
	for _, record := range runtime.NativePublicWorks.Records {
		if record.ID == id {
			found = true
			break
		}
	}
	if !found {
		return rules.NativePublicWorksEffect{}, false, ErrNativePublicWorksEffectUnknown
	}
	effect, applicable := runtime.NativePublicWorks.Effect(id, terrain)
	return effect, applicable, nil
}

// The planner and ordinary build body read the same selected terrain terms.
// A per-terrain effect (or real generic effect) supersedes the lossy first-effect
// compatibility projection. The paid-work path supports positive cost and time.
func resolveNativeSimpleTerrainWork(r *rules.RuntimeRules, record rules.NativePublicWorksRecord, definition rules.RuntimeTerrainImprovementDefinition, terrainID string, advances []string) (rules.RuntimeTerrainImprovementDefinition, int, bool) {
	e, applicable := r.NativePublicWorks.Effect(record.ID, terrainID)
	terrain, known := r.Movement.Terrain(terrainID)
	if !known || !applicable || containsString(record.CantBuildOn, terrainID) ||
		e.Cost <= 0 || e.Turns <= 0 || e.EnableAdvance != "" && !containsString(advances, e.EnableAdvance) {
		return definition, 0, false
	}
	for _, id := range e.ObsoleteAdvances {
		if containsString(advances, id) {
			return definition, 0, false
		}
	}
	definition.RequiredAdvanceID = e.EnableAdvance
	definition.PublicWorksCost, definition.BuildTurns = e.Cost, e.Turns
	definition.YieldFood, definition.YieldProduction, definition.YieldGold = e.Food, e.Production, e.Gold
	moveCost := 0
	definition.MovementCostDelta = 0
	if e.MovementCost != nil {
		moveCost = *e.MovementCost
		delta := int64(moveCost) - int64(terrain.Cost)
		if delta < math.MinInt32 || delta > math.MaxInt32 {
			return definition, 0, false
		}
		definition.MovementCostDelta = int(delta)
	}
	return definition, moveCost, true
}
