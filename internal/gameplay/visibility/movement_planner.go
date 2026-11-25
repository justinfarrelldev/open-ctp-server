package visibility

import (
	"container/heap"
	"context"
	"errors"
	"sort"
	"sync"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

// MovementPlanner owns an indexed snapshot of viewer-authorized navigation
// facts. It never accepts canonical state or looks up unknown world cells. Reuse
// one instance for all destinations of a planning operation, then discard it at
// the revision boundary. Calls are serialized; returned paths are caller-owned.
//
// The data layout follows retail Astar's indexed cells, search stamps and reusable
// priority queue. Decision policy and target-specific server path ties are not a
// port of the retail goal scheduler. Human pretty-path preferences remain separate.
type MovementPlanner struct {
	mu                  sync.Mutex
	projection          Projection
	geometry            *topology.Grid
	units               map[string]UnitProjection
	firstCosts          map[string]int
	graphs              map[string]*movementGraph
	movers              map[string]*movementMover
	futureGeometryReady bool
}

type movementGraph struct {
	tiles     []TileProjection // unique eligible IDs, sorted exactly as the old search
	byID      map[string]int
	neighbors [][]int
}

type movementMover struct {
	graph               *movementGraph
	members             []UnitProjection
	allowed             []bool
	armyMax             int
	allAir, corrected   bool
	minimum             [2]int // robot / human
	best                []int
	bestPreference      []int
	stamps              []uint32
	generation          uint32
	nodes               []movementSearchNode
	remaining           []int // replay budget: node index * member count + member index
	scratch             []int
	open                movementRouteHeap
	futureCapacityReady bool
}

type movementSearchNode struct{ tile, spent, parent, preference int }
type movementHeapEntry struct {
	node, spent, estimate, preference int
	tileID                            string
}
type movementRouteHeap []movementHeapEntry

func (q movementRouteHeap) Len() int { return len(q) }
func (q movementRouteHeap) Less(i, j int) bool {
	if q[i].estimate != q[j].estimate {
		return q[i].estimate < q[j].estimate
	}
	if q[i].preference != q[j].preference {
		return q[i].preference < q[j].preference
	}
	if q[i].spent != q[j].spent {
		return q[i].spent < q[j].spent
	}
	return q[i].tileID < q[j].tileID
}
func (q movementRouteHeap) Swap(i, j int)   { q[i], q[j] = q[j], q[i] }
func (q *movementRouteHeap) Push(value any) { *q = append(*q, value.(movementHeapEntry)) }
func (q *movementRouteHeap) Pop() any {
	old := *q
	last := old[len(old)-1]
	old[len(old)-1] = movementHeapEntry{}
	*q = old[:len(old)-1]
	return last
}

// NewMovementPlanner copies only the navigation facts it consumes. Owning these
// slices/pointers prevents a caller's later projection reconciliation from
// changing an in-flight search or contaminating another viewer's context.
func NewMovementPlanner(projection Projection) *MovementPlanner {
	owned := Projection{}
	owned.Tiles = make([]TileProjection, len(projection.Tiles))
	for i, tile := range projection.Tiles {
		copied := TileProjection{ID: tile.ID, X: tile.X, Y: tile.Y, Stale: tile.Stale}
		if tile.Planning != nil {
			v := *tile.Planning
			v.Domains = append([]string(nil), v.Domains...)
			if v.SourceMovement != nil {
				facts := *v.SourceMovement
				v.SourceMovement = &facts
			}
			copied.Planning = &v
		}
		owned.Tiles[i] = copied
	}
	owned.Units = make([]UnitProjection, len(projection.Units))
	for i, unit := range projection.Units {
		copied := UnitProjection{
			ID: unit.ID, TypeID: unit.TypeID, OwnerID: unit.OwnerID,
			TileID: unit.TileID, ArmyID: unit.ArmyID, TransportID: unit.TransportID,
			Domain: unit.Domain, Movement: unit.Movement, MaxMovement: unit.MaxMovement,
		}
		if unit.FirstMove != nil {
			v := *unit.FirstMove
			copied.FirstMove = &v
		}
		for _, effect := range unit.Effects {
			if effect.Kind == engine.EffectCantCaptureCity {
				copied.Effects = append(copied.Effects, engine.Effect{Kind: effect.Kind})
			}
		}
		owned.Units[i] = copied
	}
	owned.Cities = make([]CityProjection, len(projection.Cities))
	for i, city := range projection.Cities {
		owned.Cities[i] = CityProjection{ID: city.ID, OwnerID: city.OwnerID, TileID: city.TileID}
	}
	if projection.Rules != nil {
		owned.Rules = &RulesProjection{}
		if projection.Rules.NativeConnectivity != nil {
			owned.Rules.NativeConnectivity = &rules.RuntimeNativeConnectivity{Version: projection.Rules.NativeConnectivity.Version}
		}
		if projection.Rules.Movement != nil {
			owned.Rules.Movement = &rules.RuntimeMovement{RetailMovementVersion: projection.Rules.Movement.RetailMovementVersion}
		}
		for _, definition := range projection.Rules.Units {
			var mobility *rules.RuntimeUnitMobility
			if definition.Mobility != nil {
				v := *definition.Mobility
				mobility = &v
			}
			owned.Rules.Units = append(owned.Rules.Units, rules.RuntimeUnitDefinition{ID: definition.ID, Movement: definition.Movement, Mobility: mobility})
		}
	}
	if projection.World != nil {
		v := *projection.World
		owned.World = &v
	}
	planner := &MovementPlanner{
		projection: owned, geometry: owned.World.Geometry(),
		units:      make(map[string]UnitProjection, len(owned.Units)),
		firstCosts: make(map[string]int), graphs: make(map[string]*movementGraph),
		movers: make(map[string]*movementMover),
	}
	for _, unit := range owned.Units {
		planner.units[unit.ID] = unit
	}
	// Affordability in old legacy projections replays the FIRST matching planning
	// tile, whereas route construction uses the LAST eligible tile of an ID.
	for _, tile := range owned.Tiles {
		if tile.Planning != nil {
			if _, exists := planner.firstCosts[tile.ID]; !exists {
				planner.firstCosts[tile.ID] = tile.Planning.Cost
			}
		}
	}
	return planner
}

// Plan retains released human-only directional preferences.
func (p *MovementPlanner) Plan(unitID, targetTileID string) ([]string, error) {
	return p.plan(unitID, targetTileID, true)
}

// PlanForAI omits the human-only discount, as RobotAstar2::FindPath does.
func (p *MovementPlanner) PlanForAI(unitID, targetTileID string) ([]string, error) {
	return p.plan(unitID, targetTileID, false)
}

func (p *MovementPlanner) graph(ctx context.Context, domain string) (*movementGraph, error) {
	if graph, ok := p.graphs[domain]; ok {
		return graph, nil
	}
	eligible := make(map[string]TileProjection)
	for _, tile := range p.projection.Tiles {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		eligibleTerrain := tile.Planning != nil && projectedDomainAllows(tile.Planning.Domains, domain)
		if p.projection.Rules != nil && p.projection.Rules.NativeConnectivity != nil {
			eligibleTerrain = tile.Planning != nil && tile.Planning.SourceMovement != nil
		}
		if tile.Stale || tile.Planning == nil || tile.Planning.Cost < 1 || !eligibleTerrain {
			continue
		}
		eligible[tile.ID] = tile
	}
	graph := &movementGraph{tiles: make([]TileProjection, 0, len(eligible)), byID: make(map[string]int, len(eligible))}
	for _, tile := range eligible {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		graph.tiles = append(graph.tiles, tile)
	}
	sort.Slice(graph.tiles, func(i, j int) bool { return graph.tiles[i].ID < graph.tiles[j].ID })
	positions := movementPositionIndex(graph.tiles)
	graph.neighbors = make([][]int, len(graph.tiles))
	for i, tile := range graph.tiles {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		graph.byID[tile.ID] = i
		graph.neighbors[i] = movementNeighborIndices(tile, positions, p.geometry)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p.graphs[domain] = graph
	return graph, nil
}

func (p *MovementPlanner) mover(ctx context.Context, unit UnitProjection, graph *movementGraph, future bool) (*movementMover, error) {
	if mover, ok := p.movers[unit.ID]; ok {
		if future && !mover.futureCapacityReady {
			if err := validateFutureMembers(ctx, mover.members); err != nil {
				return nil, err
			}
			mover.futureCapacityReady = true
		}
		return mover, nil
	}
	members := projectedMovers(p.projection, unit)
	if future {
		if err := validateFutureMembers(ctx, members); err != nil {
			return nil, err
		}
	}
	mover := &movementMover{
		graph: graph, members: members, armyMax: int(^uint(0) >> 1), allAir: true,
		allowed: make([]bool, len(graph.tiles)), best: make([]int, len(graph.tiles)), bestPreference: make([]int, len(graph.tiles)),
		stamps: make([]uint32, len(graph.tiles)), scratch: make([]int, len(members)),
	}
	mover.futureCapacityReady = future
	mover.corrected = p.projection.Rules != nil && p.projection.Rules.Movement != nil && p.projection.Rules.Movement.RetailMovementVersion == 1
	stationary := make(map[string]bool)
	if mover.corrected {
		for _, definition := range p.projection.Rules.Units {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if definition.Movement == 0 {
				stationary[definition.ID] = true
			}
		}
	}
	blockedMember, cantCapture := false, false
	for _, member := range members {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		blockedMember = blockedMember || stationary[member.TypeID]
		cantCapture = cantCapture || hasEffect(member.Effects, engine.EffectCantCaptureCity)
		allowance := member.MaxMovement
		if allowance < 1 {
			allowance = max(1, member.Movement)
		}
		mover.armyMax = min(mover.armyMax, allowance)
		mover.allAir = mover.allAir && member.Domain == engine.DomainAir
	}
	occupied := make(map[string]bool)
	stackCounts := make(map[string]int)
	foreignCity := make(map[string]bool)
	for _, city := range p.projection.Cities {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if city.OwnerID != unit.OwnerID {
			foreignCity[city.TileID] = true
		}
	}
	for _, other := range p.projection.Units {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if other.TransportID == "" {
			stackCounts[other.TileID]++
		}
		if other.OwnerID != unit.OwnerID && other.ID != unit.ID {
			occupied[other.TileID] = true
		}
	}
	mover.minimum = [2]int{int(^uint(0) >> 1), int(^uint(0) >> 1)}
	sourceSelected := p.projection.Rules != nil && p.projection.Rules.NativeConnectivity != nil
	var sourceMasks []rules.NativeMovementMask
	sourceKnown := false
	if sourceSelected {
		sourceMasks, sourceKnown = projectedSourceMovementMasks(p.projection, members)
	}
	for i, tile := range graph.tiles {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		canEnter := true
		if sourceSelected {
			facts := tile.Planning.SourceMovement
			canEnter = facts != nil && (facts.OwnCity || sourceKnown && rules.SourceMovementMasksCanEnter(sourceMasks, *facts))
		} else {
			for _, member := range members {
				canEnter = canEnter && projectedDomainAllows(tile.Planning.Domains, member.Domain)
			}
		}
		if mover.corrected {
			canEnter = canEnter && !blockedMember && stackCounts[tile.ID]+len(members) <= 12 && (!cantCapture || !foreignCity[tile.ID])
		}
		mover.allowed[i] = tile.Planning.Accessible && !occupied[tile.ID] && canEnter
		for policy := range mover.minimum {
			mover.minimum[policy] = min(mover.minimum[policy], engine.MovementRouteCostForVersion(p.movementVersion(), engine.Tile{}, engine.Tile{}, tile.Planning.Cost, mover.armyMax, mover.allAir, policy == 1))
		}
	}
	for policy := range mover.minimum {
		if mover.allAir {
			mover.minimum[policy] = min(mover.minimum[policy], 9000)
		}
		if !mover.corrected {
			mover.minimum[policy] = 0
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p.movers[unit.ID] = mover
	return mover, nil
}

func (p *MovementPlanner) delta(from, to TileProjection) (int, int) {
	if p.geometry != nil {
		return p.geometry.Delta(from.X, from.Y, to.X, to.Y)
	}
	return to.X - from.X, to.Y - from.Y
}

func (p *MovementPlanner) movementVersion() int {
	if p.projection.Rules != nil && p.projection.Rules.Movement != nil {
		return p.projection.Rules.Movement.RetailMovementVersion
	}
	return 0
}

func (p *MovementPlanner) plan(unitID, targetTileID string, pretty bool) ([]string, error) {
	return p.search(context.Background(), unitID, targetTileID, pretty, false)
}

var (
	errMovementTargetNotVisible = errors.New("planner target is not currently visible")
	errNoLegalVisibleRoute      = errors.New("no legal visible route")
)

type movementPreviewDestination struct{ X, Y int }

func (p *MovementPlanner) search(ctx context.Context, unitID, targetTileID string, pretty, future bool) ([]string, error) {
	return p.searchDestination(ctx, unitID, targetTileID, pretty, future, nil)
}

// A destination without an observed tile may expose only a reachable observed
// frontier prefix. Existing complete/current-budget searches retain nil here.
func (p *MovementPlanner) searchDestination(ctx context.Context, unitID, targetTileID string, pretty, future bool, destination *movementPreviewDestination) ([]string, error) {
	if ctx == nil {
		return nil, errors.New("movement planning requires context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if p == nil {
		return nil, errors.New("planner inputs are unavailable")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	unit, exists := p.units[unitID]
	if !exists || unit.Domain == "" || unit.TileID == "" || unit.Movement < 0 || targetTileID == "" && destination == nil {
		return nil, errors.New("planner inputs are unavailable")
	}
	if future {
		if err := p.validateFutureGeometry(ctx); err != nil {
			return nil, err
		}
	}
	graph, err := p.graph(ctx, unit.Domain)
	if err != nil {
		return nil, err
	}
	origin, ok := graph.byID[unit.TileID]
	if !ok {
		return nil, errors.New("planner origin is not currently visible")
	}
	target, ok := graph.byID[targetTileID]
	if !ok {
		target = -1
	}
	if !ok && destination == nil {
		return nil, errMovementTargetNotVisible
	}
	if destination != nil && p.geometry == nil {
		return nil, errors.New("frontier preview requires public bounded geometry")
	}
	if origin == target {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return nil, nil
	}
	mover, err := p.mover(ctx, unit, graph, future)
	if err != nil {
		return nil, err
	}
	policy := 0
	if pretty {
		policy = 1
	}
	targetPoint := TileProjection{}
	if target >= 0 {
		targetPoint = graph.tiles[target]
	} else {
		targetPoint.X = destination.X
		targetPoint.Y = destination.Y
	}
	frontier, frontierDistance := -1, int(^uint(0)>>1)
	observed := map[[2]int]bool{}
	if target < 0 {
		for _, tile := range p.projection.Tiles {
			observed[[2]int{tile.X, tile.Y}] = !tile.Stale && tile.Planning != nil
		}
	}
	estimate := func(tile int) int {
		dx, dy := p.delta(graph.tiles[tile], targetPoint)
		distance := max(abs(dx), abs(dy))
		if future && mover.minimum[policy] > 0 && distance > int(^uint(0)>>1)/mover.minimum[policy] {
			return 0
		}
		return distance * mover.minimum[policy]
	}
	mover.beginSearch(origin, estimate(origin), future)
	work := 0
	for len(mover.open) > 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		entry := heap.Pop(&mover.open).(movementHeapEntry)
		current := mover.nodes[entry.node]
		if mover.best[current.tile] != current.spent || mover.bestPreference[current.tile] != current.preference {
			continue
		}
		if current.tile == target {
			path := mover.path(entry.node)
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			return path, nil
		}
		from := graph.tiles[current.tile]
		if target < 0 && current.tile != origin {
			boundary := from.Planning.EnemyZOC
			for _, point := range p.geometry.Neighbors(from.X, from.Y, false) {
				boundary = boundary || !observed[point]
			}
			if boundary {
				dx, dy := p.delta(from, targetPoint)
				distance := max(abs(dx), abs(dy))
				better := frontier < 0 || distance < frontierDistance
				if frontier >= 0 && distance == frontierDistance {
					old := mover.nodes[frontier]
					better = current.spent < old.spent || current.spent == old.spent && (current.preference < old.preference || current.preference == old.preference && from.ID < graph.tiles[old.tile].ID)
				}
				if better {
					frontier = entry.node
					frontierDistance = distance
				}
			}
			if from.Planning.EnemyZOC {
				continue
			}
		}
		for _, neighbor := range graph.neighbors[current.tile] {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if future {
				work++
				if work > MaxFutureRouteWork {
					return nil, errors.New("future route work exceeds bound")
				}
			}
			to := graph.tiles[neighbor]
			if !mover.allowed[neighbor] || (target >= 0 && to.Planning.EnemyZOC && neighbor != target) {
				continue
			}
			if future {
				if !mover.prepareFutureStep(p, to) {
					continue
				}
			} else if !mover.prepareStep(p, entry.node, to) {
				continue
			}
			dx, dy := p.delta(from, to)
			cost := engine.MovementRouteCostForVersion(p.movementVersion(), engine.Tile{}, engine.Tile{X: dx, Y: dy}, to.Planning.Cost, mover.armyMax, mover.allAir, pretty)
			if !mover.corrected {
				cost = to.Planning.Cost * 100
			}
			if future && (cost < 1 || cost > int(^uint(0)>>1)-current.spent) {
				return nil, errors.New("future route cost overflow")
			}
			spent := current.spent + cost
			preference := current.preference + engine.MovementRoutePreferenceForVersion(p.movementVersion(), engine.Tile{}, engine.Tile{X: dx, Y: dy}, pretty)
			if mover.stamps[neighbor] == mover.generation && (mover.best[neighbor] < spent || mover.best[neighbor] == spent && mover.bestPreference[neighbor] <= preference) {
				continue
			}
			mover.stamps[neighbor] = mover.generation
			mover.best[neighbor] = spent
			mover.bestPreference[neighbor] = preference
			index := len(mover.nodes)
			mover.nodes = append(mover.nodes, movementSearchNode{tile: neighbor, spent: spent, parent: entry.node, preference: preference})
			if !future {
				mover.remaining = append(mover.remaining, mover.scratch...)
			}
			heuristic := estimate(neighbor)
			if future && heuristic > int(^uint(0)>>1)-spent {
				heuristic = 0
			}
			heap.Push(&mover.open, movementHeapEntry{node: index, tileID: to.ID, spent: spent, preference: preference, estimate: spent + heuristic})
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if target < 0 && frontier >= 0 {
		return mover.path(frontier), nil
	}
	return nil, errNoLegalVisibleRoute
}

// beginSearch reuses storage without clearing every world cell on every target.
func (m *movementMover) beginSearch(origin, estimate int, future bool) {
	m.generation++
	if m.generation == 0 {
		clear(m.stamps)
		m.generation = 1
	}
	m.nodes = m.nodes[:0]
	m.remaining = m.remaining[:0]
	m.open = m.open[:0]
	m.nodes = append(m.nodes, movementSearchNode{tile: origin, parent: -1})
	if !future {
		for _, member := range m.members {
			m.remaining = append(m.remaining, member.Movement)
		}
	}
	m.best[origin] = 0
	m.bestPreference[origin] = 0
	m.stamps[origin] = m.generation
	heap.Push(&m.open, movementHeapEntry{node: 0, tileID: m.graph.tiles[origin].ID, estimate: estimate})
}

// prepareStep evaluates every member's own budget and stages the budgets used
// when extending this node. For ordinary unique-ID projections these are just
// incremental movement allowances. A legacy duplicate ID must preserve the old
// first-planning-tile replay lookup, even if its entry cost differs.
func (m *movementMover) prepareStep(p *MovementPlanner, node int, to TileProjection) bool {
	spentFirstMove := false
	for i, member := range m.members {
		first := &spentFirstMove
		if m.nodes[node].parent < 0 {
			first = member.FirstMove
		}
		budget := m.remaining[node*len(m.members)+i]
		if _, ok := engine.MovementRemaining(budget, projectedStepCost(p.projection, member, to.Planning.Cost), first); !ok {
			return false
		}
		remaining, ok := engine.MovementRemaining(budget, projectedStepCost(p.projection, member, p.firstCosts[to.ID]), first)
		if !ok {
			remaining = -1 // the path may end here but cannot extend
		}
		m.scratch[i] = remaining
	}
	return len(m.members) > 0
}

func (m *movementMover) path(index int) []string {
	var path []string
	for m.nodes[index].parent >= 0 {
		path = append(path, m.graph.tiles[m.nodes[index].tile].ID)
		index = m.nodes[index].parent
	}
	for left, right := 0, len(path)-1; left < right; left, right = left+1, right-1 {
		path[left], path[right] = path[right], path[left]
	}
	return path
}
