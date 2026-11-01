package engine

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Literal selected original tileimp.txt ROAD has Level1/MoveCost33/EnableTrade;
// RAILROAD20 and MAGLEV10 require their actual own advances. This uses the real
// fresh world constructor and shared direct insertion, NOT full CreateCity.
func TestNativeCellSelectedSourceFreeRoadUsesActualDBRowAndAdvance(t *testing.T) {
	s, rt := nativePhysicalWorldState(t, func(s *State, rt *rules.RuntimeRules) {
		rt.NativeCellObjectsVersion = rules.NativeCellObjectsVersion
		s.Nations[0].Advances = []string{"ADVANCE_TRADE"}
	})
	p, err := prepareNativeCellObjects(&s, rt)
	if err != nil {
		t.Fatal(err)
	}
	tileID := s.Tiles[0].ID
	id, err := p.bestRoad(context.Background(), tileID, "player-a")
	if err != nil || id != "TILEIMP_ROAD" {
		t.Fatal(id, err)
	}
	before := s.Nations[0].PublicWorks
	if err := p.setCityRoad(context.Background(), tileID, "player-a"); err != nil {
		t.Fatal(err)
	}
	tile := s.Tiles[0]
	if tile.NativeEnvironment.Categories.RoadLevel != 1 || *tile.NativeEnvironment.TerrainMoveCost != 33 || s.Nations[0].PublicWorks != before {
		t.Fatal("actual road/cost/free source callbacks", tile.NativeEnvironment)
	}
	raw, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	objects, err := SourceCellObjects(restored, tileID)
	if err != nil || len(objects.Objects) != 1 || objects.Objects[0].ID != "TILEIMP_ROAD" {
		t.Fatal(objects, err)
	}
}
