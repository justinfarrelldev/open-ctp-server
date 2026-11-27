package engine

import (
	"context"
	"fmt"
	"sort"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// nativeAnnualContext is canonical and single-writer, never a forecast snapshot.
// Geometry is indexed once; each lookup reads the CURRENT canonical slice. The
// source pre-city global peace cache intentionally does not track later births.
type nativeAnnualContext struct {
	totalProduction                                 int64 // checked actual ProcessProduction deltas before federal payment
	actor                                           string
	production                                      map[string]NativeCityEconomicResult
	collected                                       map[string]Yield
	cityTiles                                       map[string]bool
	state                                           *State
	inspector                                       *NativeEconomicInspector
	ctx                                             context.Context
	tileIndices                                     map[[2]int]int
	tilesByID                                       map[string]int
	unitsByTile                                     map[string][]int
	unitCount, cityCount, wonderCount, overlayCount int
	indexedTiles, indexedUnits                      int
}

func newNativeAnnualContext(ctx context.Context, state *State, runtime *rules.RuntimeRules, actors ...string) (*nativeAnnualContext, error) {
	if !nativePipeline(runtime) {
		return nil, nil
	}
	out := &nativeAnnualContext{state: state, ctx: ctx}
	// A borrowed poll may change coordinates between duplicate validation
	// and the live writer's index pass. Only combine those scans when no
	// callback can intervene. Standalone inspectors retain their tile values.
	var indexed *nativeAnnualContext
	if ctx == context.Background() {
		indexed = out
	}
	inspector, err := prepareNativeEconomicInspector(ctx, *state, runtime, nil, indexed)
	if err != nil {
		return nil, err
	}
	out.inspector = inspector
	if len(actors) > 0 {
		out.actor = actors[0]
	}
	if indexed == nil {
		out.initTileIndex(len(state.Tiles))
		for n, tile := range state.Tiles {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			out.indexTile(n, tile)
		}
	}
	inspector.live = out
	out.cityTiles = map[string]bool{}
	for _, city := range state.Cities {
		out.cityTiles[city.TileID] = true
	}
	out.rebuildUnits()
	out.cityCount = len(state.Cities)
	out.wonderCount = len(state.Wonders)
	out.overlayCount = len(state.Overlays)
	if err := out.refreshCapitalCosts(); err != nil {
		return nil, err
	}
	return out, nil
}
func (c *nativeAnnualContext) initTileIndex(count int) {
	c.tileIndices = make(map[[2]int]int, count)
	c.tilesByID = make(map[string]int, count)
}

func (c *nativeAnnualContext) indexTile(n int, tile Tile) {
	c.tileIndices[[2]int{tile.X, tile.Y}] = n
	c.tilesByID[tile.ID] = n
	c.indexedTiles++
}

func (c *nativeAnnualContext) rebuildUnits() {
	c.unitsByTile = map[string][]int{}
	c.unitCount = 0
	c.appendUnits()
}
func (c *nativeAnnualContext) appendUnits() {
	for n := c.unitCount; n < len(c.state.Units); n++ {
		unit := c.state.Units[n]
		c.unitsByTile[unit.TileID] = append(c.unitsByTile[unit.TileID], n)
		c.indexedUnits++
	}
	c.unitCount = len(c.state.Units)
}
func (c *nativeAnnualContext) afterProduction() error {
	if c == nil {
		return nil
	}
	if err := c.ctx.Err(); err != nil {
		return err
	}
	if len(c.state.Tiles) != len(c.tileIndices) {
		return fmt.Errorf("native annual map topology changed")
	}
	// Actual global wonder callbacks can delete/reorder units and cities. Rebuild
	// those affected small rosters ONLY on a real callback, never all map cells.
	global := len(c.state.Wonders) != c.wonderCount
	if global || len(c.state.Units) < c.unitCount {
		c.rebuildUnits()
	} else {
		c.appendUnits()
	}
	i := c.inspector
	i.state = *c.state
	if len(c.state.Cities) != c.cityCount {
		i.cities = map[string]int{}
		i.centers = map[string]Tile{}
		for n, city := range c.state.Cities {
			i.cities[city.ID] = n
			if tile, ok := c.tilesByID[city.TileID]; ok {
				i.centers[city.ID] = c.state.Tiles[tile]
			}
		}
		c.cityCount = len(c.state.Cities)
	}
	if global || len(c.state.Overlays) != c.overlayCount {
		i.overlays = map[string][]TileOverlay{}
		i.effectiveTerrain = map[string]string{}
		seen := map[string]bool{}
		for _, overlay := range c.state.Overlays {
			if !seen[overlay.TileID] {
				seen[overlay.TileID] = true
				if overlay.Kind == "terraform" && overlay.Remaining == 0 {
					i.effectiveTerrain[overlay.TileID] = overlay.TargetTerrain
				}
			}
			if overlay.Kind == "improvement" && overlay.Remaining == 0 {
				i.overlays[overlay.TileID] = append(i.overlays[overlay.TileID], overlay)
			}
		}
		c.overlayCount = len(c.state.Overlays)
	}
	// Local buildings and shared feats/wonders may change in completeProduction.
	// Recomputing bounded active asset effects is not reindexing the world.
	i.effects = map[string]nativeEconomicEffects{}
	c.wonderCount = len(c.state.Wonders)
	return nil
}
func (i *NativeEconomicInspector) tileAt(point [2]int) (Tile, bool) {
	if i.live != nil {
		n, ok := i.live.tileIndices[point]
		if !ok {
			return Tile{}, false
		}
		return i.live.state.Tiles[n], true
	}
	tile, ok := i.coordinates[point]
	return tile, ok
}
func (i *NativeEconomicInspector) martialLawDefenders(city City) int {
	count := 0
	add := func(unit Unit) {
		if unit.OwnerID == city.OwnerID && unit.TileID == city.TileID && unit.TransportID == "" && hasEffect(unit.Effects, EffectExertsMartialLaw) {
			count++
		}
	}
	if i.live != nil {
		for _, n := range i.live.unitsByTile[city.TileID] {
			add(i.live.state.Units[n])
		}
	} else {
		for _, unit := range i.state.Units {
			add(unit)
		}
	}
	return count
}
func (c *nativeAnnualContext) cityYield(city City) (Yield, error) {
	if value, known := c.production[city.ID]; known {
		return value.Yield(), nil
	}
	if err := c.afterProduction(); err != nil {
		return Yield{}, err
	}
	result, err := c.inspector.City(c.ctx, city.ID, city.OwnerID, nil, nil)
	if err != nil {
		return Yield{}, err
	}
	if result == nil || (!result.HappinessKnown && (city.NativeEconomy == nil || !city.NativeEconomy.OwnerTransition)) {
		return Yield{}, ErrNativeEconomyUnavailable
	}
	return result.Yield(), nil
}

func (c *nativeAnnualContext) cityGoods(tileID string) []string {
	n, known := c.tilesByID[tileID]
	if !known {
		return nil
	}
	center := c.state.Tiles[n]
	found := map[string]bool{}
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			point, valid := c.state.coordinate(center.X+dx, center.Y+dy)
			if !valid {
				continue
			}
			tile, ok := c.inspector.tileAt(point)
			if ok && tile.GoodID != "" {
				found[tile.GoodID] = true
			}
		}
	}
	goods := make([]string, 0, len(found))
	for id := range found {
		goods = append(goods, id)
	}
	sort.Strings(goods)
	return goods
}
