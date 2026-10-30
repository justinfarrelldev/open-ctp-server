package rules

import (
	"fmt"
	"math"
)

// ResolveTerrainImprovement is the shared ordinary terrain-specific price/time
// calculation, independent of canonical state or an AI's knowledge source.
// Explicitly absent/nonpositive transform metadata keeps the established base
// definition fallback. Overflow is invalid, never a wrapped cheap/free price.
func ResolveTerrainImprovement(definition RuntimeTerrainImprovementDefinition, movement RuntimeMovement, sourceTerrain string) (RuntimeTerrainImprovementDefinition, error) {
	if definition.TargetTerrain == "" {
		return definition, nil
	}
	from, fromOK := movement.Terrain(sourceTerrain)
	to, toOK := movement.Terrain(definition.TargetTerrain)
	if !fromOK || !toOK || from.TransformRemoveTime < 1 || from.TransformRemoveMaterials < 1 || to.TransformAddTime < 1 || to.TransformAddMaterials < 1 {
		return definition, nil
	}
	if from.TransformRemoveTime > math.MaxInt-to.TransformAddTime || from.TransformRemoveMaterials > math.MaxInt-to.TransformAddMaterials {
		return RuntimeTerrainImprovementDefinition{}, fmt.Errorf("terrain improvement price/time overflow")
	}
	effective := definition
	effective.BuildTurns = from.TransformRemoveTime + to.TransformAddTime
	effective.PublicWorksCost = from.TransformRemoveMaterials + to.TransformAddMaterials
	return effective, nil
}
