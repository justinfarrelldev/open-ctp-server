package visibility

import (
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

func TestActionNeighborhoodRetainsFullScanLegacyGeometryAndIDAliases(t *testing.T) {
	for _, shape := range []string{"", topology.Flat, topology.Earth, topology.Donut} {
		for _, scenario := range []string{"outside-grid", "id-alias", "extreme"} {
			t.Run(shape+"/"+scenario, func(t *testing.T) {
				p := navigationFixture(3, 3)
				if shape != "" {
					p.World = &WorldProjection{MapShape: shape, Width: 3, Height: 3, WrapX: shape != topology.Flat, WrapY: shape == topology.Donut}
				}
				switch scenario {
				case "outside-grid":
					p.Tiles = append(p.Tiles, TileProjection{ID: "outside", X: 8, Y: 8}, TileProjection{ID: "neighbor", X: 9, Y: 8})
				case "id-alias":
					alias := p.Tiles[0]
					alias.X = 2
					alias.Y = 2
					p.Tiles = append(p.Tiles, alias)
				case "extreme":
					p.Tiles = append(p.Tiles, TileProjection{ID: "max", X: int(^uint(0) >> 1), Y: 0}, TileProjection{ID: "min", X: -int(^uint(0)>>1) - 1, Y: 0})
				}
				prepared := prepareActionNeighborhood(p)
				for _, from := range p.Tiles {
					for _, includeCenter := range []bool{false, true} {
						want := []TileProjection{}
						for _, to := range p.Tiles {
							if p.adjacent(from, to) || includeCenter && from.ID == to.ID {
								want = append(want, to)
							}
						}
						got := prepared.neighbors(p, from, includeCenter)
						if !reflect.DeepEqual(got, want) {
							t.Fatal("bounded candidate proof changed supported helper semantics", from.ID, includeCenter, got, want)
						}
					}
				}
			})
		}
	}
}
