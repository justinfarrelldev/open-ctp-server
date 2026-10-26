package world

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"strings"
)

// World::GenerateGoodyHuts and GoodyHut::GoodyHut consume g_rand, including the
// guaranteed (100%) chance check. Outcomes are drawn at creation, not discovery.
func generateRetailRuins(tiles []WorldTile, profile mapProfile, rng *ctp2rng.State) {
	for x := 0; x < profile.width/6; x++ {
		for y := 0; y < profile.height/6; y++ {
			if rng.Next(100) >= 100 {
				continue
			}
			tx, ty := x*6+rng.Next(6), y*6+rng.Next(6)
			i := ty*profile.width + tx
			if !isLandTerrain(tiles[i].Terrain) || strings.Contains(tiles[i].Terrain, "mountain") {
				continue
			}
			tiles[i].Ruin = true
			tiles[i].RuinRolls = &RuinRolls{TypeRoll: rng.Next(100), ValueRoll: rng.Next(10000)}
		}
	}
}
