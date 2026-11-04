package engine

import (
	"fmt"
	"math"
	"reflect"
	"sort"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

// Verbatim prechange cityGoodsInRadius oracle, apart from its function name.
func originalCityGoodsInRadius(state State, tileID string) []string {
	center, ok := tileByID(state, tileID)
	if !ok {
		return nil
	}
	goods := make([]string, 0)
	seen := make(map[string]bool)
	for _, tile := range state.Tiles {
		if tile.GoodID == "" {
			continue
		}
		if tile.ID != center.ID && !state.adjacent(center, tile) {
			continue
		}
		if !seen[tile.GoodID] {
			goods = append(goods, tile.GoodID)
			seen[tile.GoodID] = true
		}
	}
	sort.Strings(goods)
	return goods
}
func goodsPreparationState(width, height, cities int) State {
	s := State{}
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			n := y*width + x
			good := ""
			if n%3 == 0 {
				good = fmt.Sprint("good-", n%11)
			}
			s.Tiles = append(s.Tiles, Tile{ID: fmt.Sprint("tile-", n), X: x, Y: y, Terrain: TerrainPlains, Open: true, GoodID: good})
		}
	}
	for n := 0; n < cities; n++ {
		id := "absent"
		if len(s.Tiles) > 0 {
			id = s.Tiles[(n*17)%len(s.Tiles)].ID
		}
		s.Cities = append(s.Cities, City{ID: fmt.Sprint("city-", n), TileID: id})
	}
	return s
}
func TestLegacyCityGoodsPreparationVisitsOnlyBoundedCellsOn9800(t *testing.T) {
	s := goodsPreparationState(140, 70, 128)
	prepared := prepareLegacyCityGoods(s)
	if prepared == nil {
		t.Fatal("annual batch did not prepare")
	}
	indices, count := prepared.neighbors(s.Tiles[1400])
	if count > 9 || count < 4 {
		t.Fatal("not bounded actual neighbor work", count)
	}
	for _, n := range indices[:count] {
		if n < 0 || n >= len(s.Tiles) {
			t.Fatal("invalid handle")
		}
	}
	for _, city := range s.Cities {
		if got, want := prepared.goods(s, city.TileID), originalCityGoodsInRadius(s, city.TileID); !reflect.DeepEqual(got, want) {
			t.Fatal("full goods changed", city.ID, got, want)
		}
	}
}
func TestLegacyCityGoodsPreparationPreservesAliasesExtremesWrapAndNilEmpty(t *testing.T) {
	for _, kind := range []string{"plain", "wrap", "tiny-wrap", "duplicate-coordinate", "duplicate-center-id", "outside-grid", "extreme", "missing", "empty", "new-current-good"} {
		t.Run(kind, func(t *testing.T) {
			s := goodsPreparationState(8, 8, 32)
			switch kind {
			case "wrap":
				s.Topology = &topology.Grid{Shape: topology.Donut, Width: 8, Height: 8}
			case "tiny-wrap":
				s = goodsPreparationState(1, 2, 32)
				s.Topology = &topology.Grid{Shape: topology.Donut, Width: 1, Height: 2}
			case "duplicate-coordinate":
				s.Tiles[1].X = 0
				s.Tiles[1].GoodID = "coincident"
			case "duplicate-center-id":
				extra := s.Tiles[0]
				extra.X = 100
				extra.GoodID = "far-duplicate-ID"
				s.Tiles = append(s.Tiles, extra)
			case "outside-grid":
				s.Topology = &topology.Grid{Shape: topology.Earth, Width: 8, Height: 8}
				s.Tiles[1].X = 100
			case "extreme":
				s.Tiles[0].X = math.MinInt
				s.Tiles[1].X = 0
			case "missing":
				s.Cities[0].TileID = "missing"
			case "empty":
				s.Tiles = nil
			}
			p := prepareLegacyCityGoods(s)
			if p == nil {
				t.Fatal("batch preparation missing")
			}
			if kind == "new-current-good" {
				s.Tiles[0].GoodID = "changed"
				s.Tiles[1].GoodID = "new"
				s.Tiles[3].GoodID = ""
			}
			for _, city := range s.Cities {
				if got, want := p.goods(s, city.TileID), originalCityGoodsInRadius(s, city.TileID); !reflect.DeepEqual(got, want) {
					t.Fatal("changed original semantics", city.TileID, got, want)
				}
			}
		})
	}
	s := goodsPreparationState(10, 10, 1)
	if prepareLegacyCityGoods(s) != nil {
		t.Fatal("singleton paid full annual preparation")
	}
	s = goodsPreparationState(2, 2, 32)
	for n := range s.Tiles {
		s.Tiles[n].GoodID = ""
	}
	p := prepareLegacyCityGoods(s)
	if got := p.goods(s, "tile-0"); got == nil || len(got) != 0 {
		t.Fatal("known empty center lost nonnil-empty contract")
	}
}
func TestLegacyCityGoodsPreparationRejectsReplacedTileRootsAndChangedTopology(t *testing.T) {
	s := goodsPreparationState(8, 8, 32)
	p := prepareLegacyCityGoods(s)
	s.Tiles = append([]Tile(nil), s.Tiles...)
	s.Tiles[0].GoodID = "replacement-root"
	want := originalCityGoodsInRadius(s, "tile-0")
	if got := p.goods(s, "tile-0"); !reflect.DeepEqual(got, want) {
		t.Fatal("preparation used stale replaced tile root", got, want)
	}
	s = goodsPreparationState(8, 8, 32)
	s.Topology = &topology.Grid{Shape: topology.Flat, Width: 8, Height: 8}
	p = prepareLegacyCityGoods(s)
	s.Topology.Shape = topology.Donut
	s.Tiles[7].GoodID = "wrapped-new-good"
	if got, want := p.goods(s, "tile-0"), originalCityGoodsInRadius(s, "tile-0"); !reflect.DeepEqual(got, want) {
		t.Fatal("changed topology reused old geometry", got, want)
	}
}

func BenchmarkLegacyCityGoodsAnnual9800(b *testing.B) {
	s := goodsPreparationState(140, 70, 128)
	b.Run("original", func(b *testing.B) {
		b.ReportAllocs()
		for n := 0; n < b.N; n++ {
			for _, c := range s.Cities {
				_ = originalCityGoodsInRadius(s, c.TileID)
			}
		}
	})
	b.Run("prepared-including-build", func(b *testing.B) {
		b.ReportAllocs()
		for n := 0; n < b.N; n++ {
			p := prepareLegacyCityGoods(s)
			for _, c := range s.Cities {
				_ = p.goods(s, c.TileID)
			}
		}
	})
}
