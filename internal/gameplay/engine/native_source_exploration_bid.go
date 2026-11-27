package engine

import (
	"context"
	"math"
	"strconv"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/goalpolicy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Use the existing player-relative route search. It searches known cells and
// can return an affordable information frontier, not a fabricated hidden route.
func nativeSourceExploreStep(ctx context.Context, state State, actor string, goal NativeSourceGoal, armyID string, r *rules.RuntimeRules) (Tile, bool, error) {
	b := nativeExploreBids{ctx: ctx, state: &state, actor: actor, runtime: r}
	return b.step(goal, armyID)
}

// One read-only matching loop over one actor and one state. Each bid gets its
// own target and search path, never a previously selected move. Borrowed
// contexts can run code at cancellation checkpoints, so only independently
// checked geometry may be shared between their bids.
type nativeExploreBids struct {
	state    *State
	ctx      context.Context
	actor    string
	runtime  *rules.RuntimeRules
	observer *preparedMovementRoute
	geometry checkedExploreGeometry
	// Lexical to this immutable matching observation. No movement path is cached.
	unseenReachable map[string]bool
}

func (b *nativeExploreBids) route(order MovementOrder) (*preparedMovementRoute, bool) {
	state := *b.state
	if b.ctx != context.Background() {
		b.observer, b.unseenReachable = nil, nil
		r, ok := prepareMovementRoute(state, order, b.runtime, b.geometry.matchExploreTiles(state.Tiles))
		if ok && b.geometry.index != r.spatial.geometry {
			b.geometry = checkedExploreGeometry{index: r.spatial.geometry}
		}
		return r, ok
	}
	if b.observer == nil {
		r, ok := prepareMovementRoute(state, order, b.runtime, nil)
		if !ok {
			return nil, false
		}
		template := *r
		b.observer = &template
		return r, true
	}
	target := *b.observer
	group, ok := prepareMovementGroup(state, order, b.runtime)
	if !ok {
		return nil, false
	}
	target.order, target.group = order, group
	return &target, true
}
func (b *nativeExploreBids) step(goal NativeSourceGoal, armyID string) (Tile, bool, error) {
	return b.explore(goal, armyID, false)
}

func (b *nativeExploreBids) explore(goal NativeSourceGoal, armyID string, reachabilityOnly bool) (Tile, bool, error) {
	state := *b.state
	ctx, actor, r := b.ctx, b.actor, b.runtime
	if err := ctx.Err(); err != nil {
		return Tile{}, false, err
	}
	army, known := armyByID(&state, armyID)
	if !known || army.OwnerID != actor || len(army.UnitIDs) != 1 || !nativeArmyOrdersKnownEmpty(*army) {
		return Tile{}, false, nil
	}
	unit, known := unitByID(state, army.UnitIDs[0])
	if !known || unit.TransportID != "" || unit.InSpace || !validNativeUnitMovement(unit.NativeMovement) || unit.NativeMovement.Current <= 0 {
		return Tile{}, false, nil
	}
	d, known := r.Unit(unit.TypeID)
	if !known || d.MaxFuel != 0 || d.TransportCapacity != 0 {
		return Tile{}, false, nil
	}
	order := MovementOrder{PlayerID: actor, UnitID: unit.ID, ArmyID: army.ID, UnitIDs: []string{unit.ID}, TileID: unit.TileID, TargetX: goal.X, TargetY: goal.Y}
	route, known := b.route(order)
	if !known {
		return Tile{}, false, nil
	}
	// A bid scores distance to the goal, not the preferred first leg. Never
	// use the shortcut for another owner's unit or ambiguous input geometry.
	bidOnly := reachabilityOnly && unit.OwnerID == actor && route.exploreGeometry(ctx) != nil
	unseen := bidOnly && route.unseenBidTarget()
	if unseen && b.unseenReachable[unit.ID] {
		// Only bid() uses this answer. A step request always searches for its
		// own target and runs the preference and final allowance checks.
		return Tile{}, true, nil
	}
	step, ready, err := nativeSourceExplorePrepared(ctx, route, bidOnly)
	if unseen && ready && err == nil && route.allExploreExitsAdmitted(*unit) {
		if b.unseenReachable == nil {
			b.unseenReachable = make(map[string]bool)
		}
		b.unseenReachable[unit.ID] = true
	}
	return step, ready, err
}

// Pure search over one owned prepared observation; neither routes nor retained
// historical observations admit an ordinary movement body.
func nativeSourceExplorePreparedStep(ctx context.Context, route *preparedMovementRoute) (Tile, bool, error) {
	return nativeSourceExplorePrepared(ctx, route, false)
}

func nativeSourceExplorePrepared(ctx context.Context, route *preparedMovementRoute, reachabilityOnly bool) (Tile, bool, error) {
	return explorePreparedWithCellMask(ctx, route, reachabilityOnly, nil)
}

func explorePreparedWithCellMask(ctx context.Context, route *preparedMovementRoute, reachabilityOnly bool, visibleCells []bool) (Tile, bool, error) {
	if err := ctx.Err(); err != nil {
		return Tile{}, false, err
	}
	state, order, r := route.state, route.order, route.runtime
	actor := order.PlayerID
	unit, present := unitByID(state, order.UnitID)
	if !present {
		return Tile{}, false, ErrNativeSourceFrameUnavailable
	}
	inputs, targetID := route.prepareSearchInputs()
	step, known := route.searchWithInputs(inputs, targetID)
	if !known {
		return Tile{}, false, nil
	}
	// An unseen destination has no certified complete route. Prefer a legal
	// known first step that gains more potential observation, while making
	// progress toward the same real source goal. This is the labeled observer
	// exploration policy, not hidden terrain/choke/army knowledge. It avoids
	// repeatedly hugging a world edge solely because an unseen A* endpoint
	// wins an arbitrary shortest-prefix tie.
	origin, present := route.explorationTile(ctx, unit.TileID)
	if !present {
		return Tile{}, false, ErrNativeSourceFrameUnavailable
	}
	// A bid needs only a yes/no. Once one valid prefix exists,
	// preference cannot change that result: every replacement is subject to
	// the same ownership and movement checks. This shortcut never chooses a
	// physical move and only executes within an uninterrupted observation.
	if reachabilityOnly && ctx == context.Background() {
		if admitted, err := route.exploreStepAllowed(ctx, *unit, step); err == nil && admitted {
			return step, true, nil
		}
	}
	explored := map[string]bool{}
	for _, seen := range state.Fog {
		if seen.PlayerID == actor {
			explored[seen.TileID] = true
		}
	}
	distance := func(tile Tile) float64 {
		dx, dy := math.Abs(float64(order.TargetX-tile.X)), math.Abs(float64(order.TargetY-tile.Y))
		if state.Topology.WrapX() {
			dx = math.Min(dx, float64(state.Topology.Width)-dx)
		}
		if state.Topology.WrapY() {
			dy = math.Min(dy, float64(state.Topology.Height)-dy)
		}
		return dx*dx + dy*dy
	}
	bestGain, bestDistance := -1, math.Inf(1)
	var scratch [8]int
	handles, indexed := route.visibleAdjacentHandles(ctx, origin, &scratch)
	count := len(state.Tiles)
	if indexed {
		count = len(handles)
	}
	for i := 0; i < count; i++ {
		n := i
		if indexed {
			n = handles[i]
		} else if visibleCells != nil && !visibleCells[i] {
			// A caller-controlled poll can mutate the borrowed grid, unit or
			// runtime. Only this historical projection's visibility is fixed.
			if err := ctx.Err(); err != nil {
				return Tile{}, false, err
			}
			continue
		}
		candidate := state.Tiles[n]
		if err := ctx.Err(); err != nil {
			return Tile{}, false, err
		}
		if !route.visible[candidate.ID] || !state.adjacent(origin, candidate) || distance(candidate) >= distance(origin) || candidate.OwnerID != "" && candidate.OwnerID != actor {
			continue
		}
		probe := order
		probe.TargetX, probe.TargetY = candidate.X, candidate.Y
		prepared := *route
		prepared.order, prepared.path = probe, nil
		// Indexed handles are unique and currently visible; no borrowed poll
		// can change the mover or this observation between candidate probes.
		// Fall back to A* whenever the direct leg is not proven optimal.
		var first Tile
		var ready bool
		if indexed && prepared.directExploreNeighbor(inputs, candidate) {
			first, ready = candidate, true
		} else if indexed {
			first, ready = prepared.searchWithInputs(inputs, candidate.ID)
		} else {
			first, ready = prepared.search()
		}
		if !ready || first.ID != candidate.ID {
			continue
		}
		cost, ready := inputs.costs[candidate.ID]
		if !indexed {
			cost, ready = terrainCost(state, r, candidate.ID)
		}
		if !ready {
			continue
		}
		_, affordable, err := unitMovementRemaining(*unit, UnitStepCost(r.Movement.RetailMovementVersion, unit.Domain, cost), unit.FirstMove)
		if err != nil {
			return Tile{}, false, err
		}
		if !affordable {
			continue
		}
		gain := nativeExplorationGain(state, route.spatial, candidate, explored, max(2, unit.VisibilityRange))
		d := distance(candidate)
		if gain > bestGain || gain == bestGain && (d < bestDistance || d == bestDistance && candidate.ID < step.ID) {
			step, bestGain, bestDistance = candidate, gain, d
		}
	}
	if step.OwnerID != "" && step.OwnerID != actor {
		return Tile{}, false, nil
	}
	// A route is a proposal, not mutation authority. Check the actual own
	// allowance against this observed first step without consuming it.
	cost, known := inputs.costs[step.ID]
	if !indexed {
		cost, known = terrainCost(state, r, step.ID)
	}
	if !known {
		return Tile{}, false, nil
	}
	admitted, err := nativeExploreMovementAllowance(r, *unit, cost)
	if err != nil {
		return Tile{}, false, err
	}
	return step, admitted, ctx.Err()
}

// Called only for an indexed visible neighbor on this uninterrupted search.
// For direction-independent entry prices, every route into the candidate pays
// the same last edge. Any detour also pays at least one positive edge. The
// direct edge therefore wins without an A* tie; recheck its actual legality
// just as searchWithInputs does when expanding the origin (no origin ZOC).
// This proves only the first leg; the caller still checks current allowance.
func (p *preparedMovementRoute) directExploreNeighbor(inputs routeSearchInputs, to Tile) bool {
	from, originKnown := inputs.tiles[p.order.TileID]
	cost, priced := inputs.costs[to.ID]
	if !originKnown || !priced || from.ID == "" || to.ID == "" || inputs.minimum <= 0 || !p.state.adjacent(from, to) {
		return false
	}
	if p.group.pretty && p.runtime.Movement.RetailMovementVersion == 0 {
		return false // Classic directional discounts need the ordinary search.
	}
	if p.avoidForeignTerritory && to.OwnerID != "" && to.OwnerID != p.order.PlayerID {
		return false
	}
	return p.spatial.canEnter(p.known, p.runtime, p.order.PlayerID, p.group.movers, p.group.domains, to) && p.group.possible(p.state, p.runtime, cost)
}

func nativeExploreStepAllowed(state State, r *rules.RuntimeRules, unit Unit, step Tile) (bool, error) {
	route := preparedMovementRoute{state: state, runtime: r}
	return route.exploreStepAllowed(context.Background(), unit, step)
}

func (route *preparedMovementRoute) exploreStepAllowed(ctx context.Context, unit Unit, step Tile) (bool, error) {
	if step.OwnerID != "" && step.OwnerID != unit.OwnerID {
		return false, nil
	}
	tile, known := route.explorationTile(ctx, step.ID)
	if !known {
		return false, nil
	}
	r := route.runtime
	cost, known := terrainCostAtTile(route.state, r, tile)
	if !known {
		return false, nil
	}
	return nativeExploreMovementAllowance(r, unit, cost)
}

func nativeExploreMovementAllowance(r *rules.RuntimeRules, unit Unit, cost int) (bool, error) {
	_, admitted, err := unitMovementRemaining(unit, UnitStepCost(r.Movement.RetailMovementVersion, unit.Domain, cost), unit.FirstMove)
	return admitted, err
}

// Count known exploration geometry within Manhattan vision range. Large
// radii, duplicate coordinates and tiny wrapped axes retain the exact scan.
func nativeExplorationGain(state State, spatial *movementSpatialIndex, candidate Tile, explored map[string]bool, radius int) int {
	grid := state.Topology
	if spatial != nil && spatial.geometry != nil && grid != nil && radius >= 0 && radius <= 8 {
		g := spatial.geometry
		if len(g.tiles) == len(state.Tiles) && len(state.Tiles) > 2*radius*(radius+1)+1 && &g.tiles[0] == &state.Tiles[0] &&
			!g.ambiguous && !g.negativeCoordinates && g.maxX < grid.Width && g.maxY < grid.Height &&
			candidate.X >= 0 && candidate.X < grid.Width && candidate.X <= math.MaxInt-radius &&
			candidate.Y >= 0 && candidate.Y < grid.Height && candidate.Y <= math.MaxInt-radius &&
			(!grid.WrapX() || grid.Width > 2*radius) && (!grid.WrapY() || grid.Height > 2*radius) {
			gain := 0
			for dx := -radius; dx <= radius; dx++ {
				limit := radius - absInt(dx)
				for dy := -limit; dy <= limit; dy++ {
					point, ok := state.coordinate(candidate.X+dx, candidate.Y+dy)
					if n, found := g.coordinates[point]; ok && found && !explored[state.Tiles[n].ID] {
						gain++
					}
				}
			}
			return gain
		}
	}
	gain := 0
	for n := range state.Tiles {
		point := &state.Tiles[n]
		if !explored[point.ID] && state.TileDistance(candidate, *point) <= radius {
			gain++
		}
	}
	return gain
}

func (b *nativeExploreBids) bid(goal NativeSourceGoal, squad retail.AllocationSquad, definition goalpolicy.OriginalGoalPolicy, strategy *rules.OriginalAIEffectiveRecord) (retail.AllocationBid, retail.AllocationStrength, error) {
	state := *b.state
	ctx, actor, r := b.ctx, b.actor, b.runtime
	bid := retail.AllocationBid{GoalID: nativeSourceGoalAllocationID(goal), AgentID: squad.ID, Value: retail.BadUtility}
	var fresh retail.AllocationStrength
	if goal.Evaluation == nil || goal.Evaluation.Explore == nil || len(squad.Agents) != 1 || squad.Agents[0].Dead || !squad.Agents[0].Executable || squad.Agents[0].Class&definition.RequiredClass == 0 {
		return bid, fresh, nil
	}
	_, known, err := b.explore(goal, squad.ID, true)
	if err != nil || !known {
		return bid, fresh, err
	}
	army, _ := armyByID(&state, squad.ID)
	unit, _ := unitByID(state, army.UnitIDs[0])
	d, known := r.Unit(unit.TypeID)
	if !known {
		return bid, fresh, ErrNativeSourceFrameUnavailable
	}
	n := nationForID(&state, nationForPlayer(state, actor))
	if n == nil {
		return bid, fresh, ErrNativeSourceFrameUnavailable
	}
	obsolete := false
	for _, advance := range d.ObsoleteBy {
		obsolete = obsolete || containsString(n.Advances, advance)
	}
	from, known := tileByID(state, unit.TileID)
	if !known {
		return bid, fresh, ErrNativeSourceFrameUnavailable
	}
	dx, dy := math.Abs(float64(goal.X-from.X)), math.Abs(float64(goal.Y-from.Y))
	if state.Topology.WrapX() {
		dx = math.Min(dx, float64(state.Topology.Width)-dx)
	}
	if state.Topology.WrapY() {
		dy = math.Min(dy, float64(state.Topology.Height)-dy)
	}
	raw, present := strategy.Scalar("DistanceModifierFactor")
	if !present {
		return bid, fresh, ErrNativeSourceTurnCallbacksUnavailable
	}
	modifier, err := strconv.ParseInt(raw, 10, 32)
	if err != nil {
		return bid, fresh, err
	}
	bid.Value, err = retail.MatchingValue(retail.Utility(goal.Evaluation.Explore.Priority), retail.BidWeights{DistanceModifier: retail.Utility(modifier), Obsolete: definition.ObsoleteArmyBonus, Trespassing: definition.TrespassingArmyBonus}, retail.BidFacts{PretestPassed: true, IncursionAllowed: true, TargetOwner: -1, Special: squad.Agents[0].Class&retail.ClassSpecial != 0, Obsolete: obsolete, MinimumMovement: unit.NativeMovement.Current, SquaredDistance: dx*dx + dy*dy})
	if err != nil {
		return bid, fresh, err
	}
	strength, err := nativeSourceArmyRawStrength(ctx, state, actor, army.ID, r)
	if err != nil {
		return bid, fresh, err
	}
	strength.Agents = int64(len(army.UnitIDs))
	fresh = retail.AllocationStrength{AgentID: army.ID, Strength: strength}
	return bid, fresh, nil
}
