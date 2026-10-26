package world

import (
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"strings"
	"testing"
)

func TestRetailHutsUseSharedOriginalDrawsAndKeepRollsPrivate(t *testing.T) {
	tiles := make([]WorldTile, 36)
	for i := range tiles {
		tiles[i] = WorldTile{X: i % 6, Y: i / 6, Terrain: "plains"}
	}
	rng := ctp2rng.New(123)
	generateRetailRuins(tiles, mapProfile{width: 6, height: 6}, &rng)
	tile := tiles[24]
	if !tile.Ruin || tile.RuinRolls == nil || tile.RuinRolls.TypeRoll != 46 || tile.RuinRolls.ValueRoll != 3196 {
		t.Fatalf("source GoodyHut constructor draws differ: %+v", tile)
	}
	if rng.Calls != 5 {
		t.Fatalf("expected chance,x,y,type,value draws: %d", rng.Calls)
	}
	raw, _ := json.Marshal(tile)
	if strings.Contains(string(raw), "3196") || strings.Contains(string(raw), "Roll") {
		t.Fatal("private hut outcome leaked into public world tile")
	}
}
