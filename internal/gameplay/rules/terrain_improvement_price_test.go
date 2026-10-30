package rules

import (
	"math"
	"reflect"
	"testing"
)

// The ordinary engine and observed action projection currently compute the same
// remove+add terrain price. Keep ONE checked implementation for native AI use.
func TestTerrainImprovementPriceUsesBothTerrainRecordsAndCheckedArithmetic(t *testing.T) {
	base := RuntimeTerrainImprovementDefinition{ID: "restore", TargetTerrain: "grass", BuildTurns: 1, PublicWorksCost: 1}
	movement := RuntimeMovement{Terrains: []RuntimeTerrain{{ID: "dead", TransformRemoveTime: 2, TransformRemoveMaterials: 8}, {ID: "grass", TransformAddTime: 3, TransformAddMaterials: 7}}}
	effective, err := ResolveTerrainImprovement(base, movement, "dead")
	if err != nil || effective.BuildTurns != 5 || effective.PublicWorksCost != 15 || base.PublicWorksCost != 1 {
		t.Fatal("terrain remove/add price or ownership", effective, err)
	}
	fallback, err := ResolveTerrainImprovement(base, movement, "absent")
	if err != nil || !reflect.DeepEqual(fallback, base) {
		t.Fatal("ordinary explicit missing-record fallback changed", err)
	}
	for _, kind := range []string{"materials", "turns"} {
		t.Run(kind, func(t *testing.T) {
			copy := movement
			copy.Terrains = append([]RuntimeTerrain(nil), movement.Terrains...)
			if kind == "materials" {
				copy.Terrains[0].TransformRemoveMaterials = math.MaxInt
			} else {
				copy.Terrains[0].TransformRemoveTime = math.MaxInt
			}
			if _, err := ResolveTerrainImprovement(base, copy, "dead"); err == nil {
				t.Fatal("terrain sum overflow certified as price/time")
			}
		})
	}
}
