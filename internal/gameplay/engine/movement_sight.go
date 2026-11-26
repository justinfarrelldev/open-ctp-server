package engine

import (
	"encoding/binary"
	"math"
	"sort"
	"strings"
	"sync"

	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

// Counted sight follows retail Vision's indexed, overlapping-source reference
// counts. Range/LOS remain the pinned server rules, not a silent switch to native
// skew MapPoint coordinates. Everything here is canonical-side derived data;
// only the resulting authorized cell IDs cross the viewer boundary.
var movementSightCache = newSightCache(4)

const (
	sightCachedCellLimit = 65536
	sightCachedKeyLimit  = 4 << 20
	sightViewerLimit     = 32
	sightReferenceBudget = 1 << 20
	sightFootprintBudget = 1 << 18
	sightFootprintLimit  = 4096
)

type sightCache struct {
	mu       sync.RWMutex
	worlds   map[string]*sightWorld
	order    []string
	capacity int
}
type sightCell struct {
	id     string
	x, y   int
	forest bool
}
type sightSource struct {
	origin, radius int
	circle         bool
	squared        int
}
type sightView struct {
	counts  []uint64
	sources map[sightSource]uint64
}
type sightWorld struct {
	mu             sync.Mutex
	cells          []sightCell
	grid           *topology.Grid
	byID           map[string]int
	byXY           map[[2]int][]int
	views          map[string]*sightView
	viewOrder      []string
	footprints     map[sightSource][]int
	footprintOrder []sightSource
	footprintCells int
}

func newSightCache(capacity int) *sightCache {
	return &sightCache{worlds: make(map[string]*sightWorld), capacity: min(4, max(0, capacity))}
}

func (c *sightCache) query(state State, player string, globalRadar bool) map[string]bool {
	return c.world(state, sightOverrides(state)).query(state, player, globalRadar)
}

// FogSightByPlayer prepares the exact layout once for a single fog boundary.
// Each viewer still has independent sources, radar grants and caller-owned output.
func FogSightByPlayer(state State) map[string]map[string]bool {
	result := make(map[string]map[string]bool, len(state.Players))
	if len(state.Players) == 0 {
		return result
	}
	world := movementSightCache.world(state, sightOverrides(state))
	for _, p := range state.Players {
		result[p.ID] = world.query(state, p.ID, true)
	}
	return result
}

// ObserverTileRows indexes the current and remembered tile IDs in canonical slice
// order. The caller supplies only this player's fog. Memory admits a row, never
// current inspection, movement facts, or an occupant.
func ObserverTileRows(state State, player string, memory map[string]int) (map[string]bool, []int) {
	var world *sightWorld
	visible := map[string]bool{}
	for _, p := range state.Players {
		if p.ID == player {
			world = movementSightCache.world(state, sightOverrides(state))
			visible = world.query(state, player, true)
			break
		}
	}
	return visible, orderedObserverRows(state, world, visible, memory)
}

func orderedObserverRows[T any](state State, world *sightWorld, visible map[string]bool, memory map[string]T) []int {
	if len(visible) == 0 && len(memory) == 0 {
		return nil
	}
	rows := make([]int, 0, min(len(state.Tiles), max(len(visible), len(memory))))
	// Unique IDs suffice: coordinate aliases remain distinct rows. For dense
	// knowledge a linear pass costs less than sorting most of the board.
	if world != nil && len(world.byID) == len(state.Tiles) && len(visible)+len(memory) < len(state.Tiles)/4 {
		for id := range visible {
			rows = append(rows, world.byID[id])
		}
		for id := range memory {
			if index, ok := world.byID[id]; ok && !visible[id] {
				rows = append(rows, index)
			}
		}
		sort.Ints(rows)
	} else {
		for i := range state.Tiles {
			id := state.Tiles[i].ID
			_, remembered := memory[id]
			if visible[id] || remembered {
				rows = append(rows, i)
			}
		}
	}
	return rows
}

func (world *sightWorld) query(state State, player string, globalRadar bool) map[string]bool {
	if world == nil {
		return map[string]bool{}
	}
	if globalRadar && HasActiveWonderEffect(state, player, EffectGlobalRadar) {
		result := make(map[string]bool, len(world.cells))
		for _, cell := range world.cells {
			result[cell.id] = true
		}
		return result
	}
	sources := world.sourceCounts(state, player)
	world.mu.Lock()
	defer world.mu.Unlock()
	view := world.viewer(player)
	for source, count := range view.sources {
		if next := sources[source]; next < count {
			for _, cell := range world.footprint(source) {
				view.counts[cell] -= count - next
			}
		}
	}
	for source, count := range sources {
		if previous := view.sources[source]; count > previous {
			for _, cell := range world.footprint(source) {
				view.counts[cell] += count - previous
			}
		}
	}
	view.sources = sources
	result := make(map[string]bool)
	for i, count := range view.counts {
		if count > 0 {
			result[world.cells[i].id] = true
		}
	}
	return result
}

func (c *sightCache) world(state State, overrides map[string]sightOverride) *sightWorld {
	// Reuse requires exact current-input verification. Do not build a full
	// signature/first-ID map just to verify a warm immutable layout.
	var candidates [4]*sightWorld
	c.mu.RLock()
	count := 0
	for _, key := range c.order {
		candidates[count] = c.worlds[key]
		count++
	}
	c.mu.RUnlock()
	for _, candidate := range candidates[:count] {
		if candidate.matches(state, overrides) {
			return candidate
		}
	}
	signature, forests, valid := sightSignature(state, overrides)
	if !valid {
		return nil
	}
	cacheable := c.capacity > 0 && len(state.Tiles) <= sightCachedCellLimit && len(signature) <= sightCachedKeyLimit
	world := newSightWorld(state, forests)
	if !cacheable {
		return world
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if existing := c.worlds[string(signature)]; existing != nil {
		return existing
	}
	for len(c.worlds) >= c.capacity {
		oldest := c.order[0]
		delete(c.worlds, oldest)
		c.order[0] = ""
		c.order = c.order[1:]
	}
	key := string(signature)
	c.worlds[key] = world
	c.order = append(c.order, key)
	return world
}

// Terraform uses the first overlay exactly as EffectiveTerrain does, even when
// that overlay does not affect terrain and a later overlay would have done so.
type sightOverride struct{ applies, forest bool }

func sightOverrides(state State) map[string]sightOverride {
	first := make(map[string]sightOverride, len(state.Overlays))
	for _, overlay := range state.Overlays {
		if _, exists := first[overlay.TileID]; !exists {
			first[overlay.TileID] = sightOverride{applies: overlay.Kind == "terraform" && overlay.Remaining == 0, forest: overlay.TargetTerrain == TerrainForest}
		}
	}
	return first
}
func (w *sightWorld) matches(state State, overrides map[string]sightOverride) bool {
	if len(state.Tiles) != len(w.cells) || (state.Topology == nil) != (w.grid == nil) {
		return false
	}
	if w.grid != nil && *state.Topology != *w.grid {
		return false
	}
	unique := len(w.byID) == len(w.cells)
	for i := range state.Tiles {
		tile := &state.Tiles[i]
		cell := &w.cells[i]
		if tile.ID != cell.id || tile.X != cell.x || tile.Y != cell.y {
			return false
		}
		// Verified ID order makes the cached first-ID index valid here, including
		// legacy duplicate IDs. Never use a last-write terrain map.
		forest := tile.Terrain == TerrainForest
		if !unique {
			forest = state.Tiles[w.byID[cell.id]].Terrain == TerrainForest
		}
		if len(overrides) > 0 {
			if override := overrides[cell.id]; override.applies {
				forest = override.forest
			}
		}
		if forest != cell.forest {
			return false
		}
	}
	return true
}

// Signature uses exact immutable inputs, not game/revision hints or an unchecked
// hash. Only forest/nonforest affects LOS. ID/coordinate order preserves legacy
// first-ID/first-coordinate lookups. Warm reuse verifies the same inputs directly.
func sightSignature(state State, overrides map[string]sightOverride) ([]byte, map[string]bool, bool) {
	signature := make([]byte, 0, len(state.Tiles)*32)
	if state.Topology == nil {
		signature = append(signature, 0)
	} else {
		if state.Topology.Validate() != nil {
			return nil, nil, false
		}
		signature = append(signature, 1)
		signature = appendSightString(signature, state.Topology.Shape)
		signature = appendSightInt(signature, state.Topology.Width)
		signature = appendSightInt(signature, state.Topology.Height)
	}
	forests := make(map[string]bool, len(state.Tiles))
	signature = appendSightInt(signature, len(state.Tiles))
	for _, tile := range state.Tiles {
		if state.Topology != nil && (tile.X < 0 || tile.Y < 0 || tile.X >= state.Topology.Width || tile.Y >= state.Topology.Height) {
			return nil, nil, false
		}
		forest, exists := forests[tile.ID]
		if !exists {
			forest = tile.Terrain == TerrainForest
			if override, exists := overrides[tile.ID]; exists && override.applies {
				forest = override.forest
			}
			forests[tile.ID] = forest
		}
		signature = appendSightString(signature, tile.ID)
		signature = appendSightInt(signature, tile.X)
		signature = appendSightInt(signature, tile.Y)
		if forest {
			signature = append(signature, 1)
		} else {
			signature = append(signature, 0)
		}
	}
	return signature, forests, true
}
func appendSightInt(buffer []byte, value int) []byte {
	return binary.LittleEndian.AppendUint64(buffer, uint64(int64(value)))
}
func appendSightString(buffer []byte, value string) []byte {
	buffer = appendSightInt(buffer, len(value))
	return append(buffer, value...)
}
func newSightWorld(state State, forests map[string]bool) *sightWorld {
	world := &sightWorld{cells: make([]sightCell, len(state.Tiles)), byID: make(map[string]int, len(state.Tiles)), byXY: make(map[[2]int][]int, len(state.Tiles)), views: make(map[string]*sightView), footprints: make(map[sightSource][]int)}
	if state.Topology != nil {
		grid := *state.Topology
		world.grid = &grid
	}
	for i, tile := range state.Tiles {
		id := strings.Clone(tile.ID)
		world.cells[i] = sightCell{id: id, x: tile.X, y: tile.Y, forest: forests[tile.ID]}
		if _, exists := world.byID[id]; !exists {
			world.byID[id] = i
		}
		point := [2]int{tile.X, tile.Y}
		world.byXY[point] = append(world.byXY[point], i)
	}
	return world
}
func (w *sightWorld) sourceCounts(state State, player string) map[sightSource]uint64 {
	result := make(map[sightSource]uint64)
	add := func(id string, radius int) {
		if origin, ok := w.byID[id]; ok {
			result[sightSource{origin: origin, radius: radius}]++
		}
	}
	for _, unit := range state.Units {
		if unit.OwnerID == player {
			add(unit.TileID, max(2, unit.VisibilityRange))
		}
	}
	for _, city := range state.Cities {
		if city.OwnerID != player {
			continue
		}
		if city.NativeEconomy == nil || city.NativeEconomy.Size == nil {
			// Existing compatibility sight remains separate from a selected,
			// actually retained projected source-size history.
			add(city.TileID, 2)
			continue
		}
		p := city.NativeEconomy
		if p.OwnerID != city.OwnerID || p.CityID != city.ID || p.RulesHash != state.Rules.ContentHash || validateNativeCitySizeValue(p.Size) != nil || !p.Size.VisionAdded {
			continue
		}
		radius, squared := nativeCityVisionCircle(p.Size.VisionRadius)
		if origin, ok := w.byID[city.TileID]; ok {
			result[sightSource{origin: origin, radius: radius, circle: true, squared: squared}]++
		}
	}
	for _, overlay := range state.Overlays {
		if overlay.OwnerID != player || overlay.Remaining > 0 || overlay.Kind != "improvement" {
			continue
		}
		radius := max(overlay.VisionRange, overlay.RadarRange)
		if overlay.ListeningPost {
			radius = max(radius, 2)
		}
		if radius > 0 {
			add(overlay.TileID, radius)
		}
	}
	return result
}
func (w *sightWorld) viewer(player string) *sightView {
	if existing := w.views[player]; existing != nil {
		return existing
	}
	view := &sightView{counts: make([]uint64, len(w.cells)), sources: make(map[sightSource]uint64)}
	if len(player) > 256 || len(w.cells) > sightReferenceBudget {
		return view
	}
	for len(w.views) >= sightViewerLimit || (len(w.views)+1)*len(w.cells) > sightReferenceBudget {
		oldest := w.viewOrder[0]
		delete(w.views, oldest)
		w.viewOrder[0] = ""
		w.viewOrder = w.viewOrder[1:]
	}
	key := strings.Clone(player)
	w.views[key] = view
	w.viewOrder = append(w.viewOrder, key)
	return view
}
func (w *sightWorld) footprint(source sightSource) []int {
	if found, exists := w.footprints[source]; exists {
		return found
	}
	origin := w.cells[source.origin]
	var result []int
	consider := func(index int) {
		target := w.cells[index]
		dx, dy, ok := w.delta(origin, target)
		if !ok || dx == math.MinInt || dy == math.MinInt {
			return
		}
		ax, ay := absInt(dx), absInt(dy)
		if source.circle {
			// The selected explicit RECT projection uses Vision::FillCircle's
			// radius+.5/truncated-square mask, not legacy Manhattan/forest LOS.
			if ax <= source.radius && ay <= source.radius && ax*ax+ay*ay <= source.squared {
				result = append(result, index)
			}
			return
		}
		if ax > source.radius || ay > source.radius-ax {
			return
		}
		if w.lineOfSight(origin, dx, dy) {
			result = append(result, index)
		}
	}
	// Never enumerate an unbounded radius. Large/sparse footprints are bounded by
	// the number of world cells; ordinary small-radius sources visit local cells.
	if source.radius > 16 || (source.radius*2+1)*(source.radius*2+1) > len(w.cells)*2 {
		for index := range w.cells {
			consider(index)
		}
	} else {
		visited := make(map[[2]int]bool)
		for dx := -source.radius; dx <= source.radius; dx++ {
			for dy := -source.radius; dy <= source.radius; dy++ {
				point, ok := w.coordinate(origin, dx, dy)
				if !ok || visited[point] {
					continue
				}
				visited[point] = true
				for _, index := range w.byXY[point] {
					consider(index)
				}
			}
		}
	}
	if len(result) > sightFootprintBudget {
		return result
	}
	for len(w.footprints) >= sightFootprintLimit || w.footprintCells+len(result) > sightFootprintBudget {
		oldest := w.footprintOrder[0]
		w.footprintCells -= len(w.footprints[oldest])
		delete(w.footprints, oldest)
		w.footprintOrder = w.footprintOrder[1:]
	}
	w.footprints[source] = result
	w.footprintOrder = append(w.footprintOrder, source)
	w.footprintCells += len(result)
	return result
}
func (w *sightWorld) delta(from, to sightCell) (int, int, bool) {
	if w.grid != nil {
		dx, dy := w.grid.Delta(from.x, from.y, to.x, to.y)
		return dx, dy, true
	}
	dx, xok := sightSubtract(to.x, from.x)
	dy, yok := sightSubtract(to.y, from.y)
	return dx, dy, xok && yok
}
func sightSubtract(value, origin int) (int, bool) {
	if origin > 0 && value < math.MinInt+origin || origin < 0 && value > math.MaxInt+origin {
		return 0, false
	}
	return value - origin, true
}
func sightAdd(value, offset int) (int, bool) {
	if offset > 0 && value > math.MaxInt-offset || offset < 0 && value < math.MinInt-offset {
		return 0, false
	}
	return value + offset, true
}
func sightAxis(origin, offset, size int, wrap bool) (int, bool) {
	if wrap {
		delta := offset % size
		if delta < 0 {
			delta += size
		}
		return int((uint(origin) + uint(delta)) % uint(size)), true
	}
	result, ok := sightAdd(origin, offset)
	return result, ok && (size == 0 || result >= 0 && result < size)
}
func (w *sightWorld) coordinate(origin sightCell, dx, dy int) ([2]int, bool) {
	if w.grid == nil {
		x, xok := sightAdd(origin.x, dx)
		y, yok := sightAdd(origin.y, dy)
		return [2]int{x, y}, xok && yok
	}
	x, xok := sightAxis(origin.x, dx, w.grid.Width, w.grid.WrapX())
	y, yok := sightAxis(origin.y, dy, w.grid.Height, w.grid.WrapY())
	return [2]int{x, y}, xok && yok
}
func (w *sightWorld) lineOfSight(origin sightCell, dx, dy int) bool {
	x, y := 0, 0
	for x != dx || y != dy {
		x += combatSign(dx - x)
		y += combatSign(dy - y)
		if x == dx && y == dy {
			return true
		}
		point, valid := w.coordinate(origin, x, y)
		indices := w.byXY[point]
		if !valid || len(indices) == 0 || w.cells[indices[0]].forest {
			return false
		}
	}
	return true
}
