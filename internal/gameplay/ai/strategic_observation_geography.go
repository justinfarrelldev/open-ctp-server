package ai

import (
	"context"
	"fmt"
	"sort"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

type strategicGeographyCell struct{ water, land, physicalWater, waterKnown, landKnown bool }
type StrategicGeography struct {
	config retail.AnalysisGridConfig
	at     map[[2]int]retail.ObservedContinent
}

// ObserveStrategicGeography follows native two-pass connectivity while retaining
// only observed cells. Water ports and restored sea tunnels can join components
// without being counted in the opposite final continent's size. IDs are local.
func ObserveStrategicGeography(ctx context.Context, p visibility.Projection) (*StrategicGeography, error) {
	if ctx == nil {
		return nil, fmt.Errorf("strategic geography requires context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if p.World == nil || p.Rules == nil || p.ViewerPlayerID == "" || len(p.Tiles) > retail.MaxAnalysisGridCells || len(p.Cities) > retail.MaxAnalysisGridCells {
		return nil, fmt.Errorf("invalid strategic geography projection")
	}
	w := p.World
	config := retail.AnalysisGridConfig{Width: w.Width, Height: w.Height, Resolution: 1, WrapX: w.WrapX, WrapY: w.WrapY}
	// Validate dimensions without allocating a map-sized grid.
	if w.Width < 1 || w.Height < 1 || w.Width > 1<<30 || w.Height > 1<<30 {
		return nil, fmt.Errorf("invalid strategic geography geometry")
	}
	g := &StrategicGeography{config: config, at: make(map[[2]int]retail.ObservedContinent)}
	if p.Rules.NativeConnectivity == nil {
		return g, nil
	}
	if p.Rules.NativeConnectivity.Version != rules.OriginalNativeConnectivityVersion {
		return nil, fmt.Errorf("unsupported strategic geography profile")
	}
	cities := make(map[string]bool)
	for _, city := range p.Cities {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !city.Stale && city.Observed == p.Turn {
			if cities[city.TileID] {
				return nil, fmt.Errorf("duplicate current city position")
			}
			cities[city.TileID] = true
		}
	}
	cells := make(map[[2]int]strategicGeographyCell, len(p.Tiles))
	points := make([][2]int, 0, len(p.Tiles))
	ids := make(map[string]bool, len(p.Tiles))
	occupied := make(map[[2]int]bool, len(p.Tiles))
	for _, tile := range p.Tiles {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		x, xok := observerCoordinate(tile.X, w.MinX, w.Width)
		y, yok := observerCoordinate(tile.Y, w.MinY, w.Height)
		point := [2]int{x, y}
		if !xok || !yok || tile.ID == "" || ids[tile.ID] || occupied[point] {
			return nil, fmt.Errorf("invalid/duplicate strategic geography cell")
		}
		ids[tile.ID] = true
		occupied[point] = true
		if tile.Stale || tile.Observed != p.Turn || tile.NativeConnectivity == nil {
			continue
		}
		f := tile.NativeConnectivity
		if f.Version != rules.OriginalNativeConnectivityVersion || f.Movement & ^(rules.NativeMoveLand|rules.NativeMoveSea|rules.NativeMoveAir|rules.NativeMoveMountain|rules.NativeMoveTrade|rules.NativeMoveShallowWater|rules.NativeMoveSpace) != 0 || f.CanalTunnel && f.Movement&rules.NativeMoveLand == 0 {
			return nil, fmt.Errorf("invalid current native environment")
		}
		water := f.Movement&(rules.NativeMoveSea|rules.NativeMoveShallowWater) != 0
		land := !water && f.Movement&(rules.NativeMoveLand|rules.NativeMoveMountain) != 0 || water && f.CanalTunnel
		cells[point] = strategicGeographyCell{water: water, land: land, physicalWater: water, waterKnown: true, landKnown: true}
		points = append(points, point)
	}
	// A city of any owner adjacent to ACTUAL water is a water-flood conduit.
	// Missing adjacent terrain cannot prove an inland city is not a port.
	for _, tile := range p.Tiles {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !cities[tile.ID] {
			continue
		}
		x, _ := observerCoordinate(tile.X, w.MinX, w.Width)
		y, _ := observerCoordinate(tile.Y, w.MinY, w.Height)
		point := [2]int{x, y}
		cell, ok := cells[point]
		if !ok || cell.water {
			continue
		}
		anyWater, unknown := false, false
		g.neighbors(point, func(n [2]int) {
			v, ok := cells[n]
			if !ok {
				unknown = true
			} else if v.physicalWater {
				anyWater = true
			}
		})
		if anyWater {
			cell.water = true
		} else if unknown {
			cell.waterKnown = false
		}
		cells[point] = cell
	}
	sort.Slice(points, func(i, j int) bool {
		if points[i][0] != points[j][0] {
			return points[i][0] < points[j][0]
		}
		return points[i][1] < points[j][1]
	})
	nextID := 0
	for _, landPass := range []bool{false, true} {
		assigned := make(map[[2]int]bool)
		queue := make([][2]int, 0, len(points))
		eligible := func(c strategicGeographyCell) (bool, bool) {
			if landPass {
				return c.land, c.landKnown
			}
			return c.water, c.waterKnown
		}
		for _, start := range points {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			include, known := eligible(cells[start])
			if assigned[start] || !include || !known {
				continue
			}
			component := retail.ObservedContinent{ID: nextID, Land: landPass, Complete: true}
			nextID++
			queue = append(queue[:0], start)
			assigned[start] = true
			for cursor := 0; cursor < len(queue); cursor++ {
				if err := ctx.Err(); err != nil {
					return nil, err
				}
				point := queue[cursor]
				// Final GetContinent uses the environment water predicate, not traversal
				// membership; a land port and sea tunnel never inflate opposite sizes.
				if landPass != cells[point].physicalWater {
					component.Size++
				}
				g.neighbors(point, func(n [2]int) {
					cell, exists := cells[n]
					if !exists {
						component.Complete = false
						return
					}
					yes, known := eligible(cell)
					if !known {
						component.Complete = false
						return
					}
					if yes && !assigned[n] {
						assigned[n] = true
						queue = append(queue, n)
					}
				})
			}
			for _, point := range queue {
				if landPass != cells[point].physicalWater {
					g.at[point] = component
				}
			}
		}
	}
	return g, nil
}
func (g *StrategicGeography) neighbors(p [2]int, visit func([2]int)) {
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 1; dy++ {
			if dx == 0 && dy == 0 {
				continue
			}
			x, y := p[0]+dx, p[1]+dy
			if g.config.WrapX {
				x = (x + g.config.Width) % g.config.Width
			}
			if g.config.WrapY {
				y = (y + g.config.Height) % g.config.Height
			}
			if x >= 0 && y >= 0 && x < g.config.Width && y < g.config.Height {
				visit([2]int{x, y})
			}
		}
	}
}
func (g *StrategicGeography) Continent(x, y int) (retail.ObservedContinent, bool) {
	if g == nil {
		return retail.ObservedContinent{}, false
	}
	c, ok := g.at[[2]int{x, y}]
	return c, ok
}
func (g *StrategicGeography) AverageSettledContinentSize(cities [][2]int) (int64, bool) {
	size, observed, complete := g.observedSettledContinentSize(cities)
	return size, observed && complete
}

// Preserve the source's per-city integer division. An open component can
// estimate a size; a missing city cell cannot even supply that estimate.
func (g *StrategicGeography) observedSettledContinentSize(cities [][2]int) (size int64, observed, complete bool) {
	if g == nil || len(cities) > retail.MaxAnalysisGridCells {
		return 0, false, false
	}
	complete = true
	for _, p := range cities {
		c, ok := g.Continent(p[0], p[1])
		if !ok {
			return 0, false, false
		}
		if c.Land {
			size += c.Size / int64(len(cities))
			complete = complete && c.Complete
		}
	}
	return size, true, complete
}
