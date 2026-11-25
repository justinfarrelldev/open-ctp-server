package engine

import (
	"container/heap"
	"context"
	"errors"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"math"
	"sort"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

var ErrNativeNuclearAttackUnavailable = errors.New("native nuclear flight is unavailable")

// This is an exact ordinary INTENT, not proof of a previous target assignment.
type NativeNuclearAttackRequest struct {
	UnitID       string `json:"unit_id"`
	TargetCityID string `json:"target_city_id,omitempty"`
	TargetTileID string `json:"target_tile_id"`
}

// Canonical-side immutable preparation. Never expose this state/path index as
// chooser knowledge; Check returns no hidden protection or outcome information.
// Open MANAGEMENT/INTENT admission is not permission to execute a hostile body
// now: ordinary turn policy additionally enforces the actual physical phase.
type NativeNuclearAttackPreflight struct {
	state              State
	runtime            *rules.RuntimeRules
	actor              string
	visible            map[string]bool
	tiles              map[string]Tile
	own                map[string]Unit
	cities             map[string]City
	knownUnits         []Unit
	knownRefuelTiles   map[string]bool
	unknownRefuelTiles map[string]bool
}

func PrepareNativeNuclearAttack(ctx context.Context, state State, actor string) (*NativeNuclearAttackPreflight, error) {
	if ctx == nil {
		return nil, ErrNativeNuclearAttackUnavailable
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	owned, err := canonicalClone(state)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	state = owned
	runtime, err := runtimeRulesForState(state)
	if err != nil || runtime == nil || runtime.NativeNuclearAttack == nil || runtime.NativeNuclearAttack.Version != rules.NativeNuclearAttackVersion || runtime.NativePhysicalOrderVersion != "" && state.NativePhysicalOrder == nil || !nativeNuclearPhaseEligible(state, actor) {
		return nil, ErrNativeNuclearAttackUnavailable
	}
	frame := &NativeNuclearAttackPreflight{state: state, runtime: runtime, actor: actor, visible: MovementSight(state, actor, true), tiles: map[string]Tile{}, own: map[string]Unit{}, cities: map[string]City{}, knownRefuelTiles: map[string]bool{}, unknownRefuelTiles: map[string]bool{}}
	for i, tile := range state.Tiles {
		if i%256 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		if frame.visible[tile.ID] {
			frame.tiles[tile.ID] = tile
		}
	}
	for _, city := range state.Cities {
		if frame.visible[city.TileID] {
			frame.cities[city.ID] = city
			frame.knownRefuelTiles[city.TileID] = true
		}
	}
	for _, overlay := range state.Overlays {
		if !frame.visible[overlay.TileID] || overlay.OwnerID != actor || overlay.Kind != "improvement" || overlay.Remaining > 0 {
			continue
		}
		effect, applicable, err := currentNativeImprovementEffect(runtime, overlay.ImprovementID, EffectiveTerrain(state, overlay.TileID))
		if err != nil {
			frame.unknownRefuelTiles[overlay.TileID] = true
			continue
		}
		if applicable && containsString(effect.Flags, "Airport") {
			frame.knownRefuelTiles[overlay.TileID] = true
		}
	}
	for i, unit := range state.Units {
		if i%256 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		if unit.OwnerID == actor {
			frame.own[unit.ID] = unit
		}
		if MovementUnitVisible(state, actor, frame.visible, unit) {
			frame.knownUnits = append(frame.knownUnits, unit)
		}
	}
	return frame, nil
}
func PreflightNativeNuclearAttack(ctx context.Context, state State, actor string, request NativeNuclearAttackRequest) error {
	frame, err := PrepareNativeNuclearAttack(ctx, state, actor)
	if err != nil {
		return err
	}
	return frame.Check(ctx, request)
}
func (f *NativeNuclearAttackPreflight) Check(ctx context.Context, request NativeNuclearAttackRequest) error {
	_, err := f.plan(ctx, request)
	return err
}

type nativeNuclearFlight struct {
	path   []string
	movers []Unit
}

func (f *NativeNuclearAttackPreflight) plan(ctx context.Context, request NativeNuclearAttackRequest) (nativeNuclearFlight, error) {
	fail := nativeNuclearFlight{}
	if ctx == nil || f == nil || request.UnitID == "" || request.TargetCityID == "" || request.TargetTileID == "" {
		return fail, ErrNativeNuclearAttackUnavailable
	}
	if err := ctx.Err(); err != nil {
		return fail, err
	}
	unit, owned := f.own[request.UnitID]
	city, observed := f.cities[request.TargetCityID]
	if !owned || !observed || city.TileID != request.TargetTileID || city.OwnerID == f.actor || unit.TransportID != "" || unit.InSpace || unitCurrentHealth(unit) <= 0 || unit.TileID == "" || !hasEffect(unit.Effects, EffectNuclearAttack) {
		return fail, ErrNativeNuclearAttackUnavailable
	}
	definition, known := f.runtime.Unit(unit.TypeID)
	if !known || definition.Domain != unit.Domain || definition.MaxFuel != unit.MaxFuel || definition.OrderAbilities == nil || definition.OrderAbilities.Version != rules.OriginalUnitOrderAbilitiesVersion || definition.Mobility == nil || definition.Mobility.Version != rules.OriginalUnitMobilityVersion {
		return fail, ErrNativeNuclearAttackUnavailable
	}
	ability := false
	for _, predicate := range definition.OrderAbilities.Pretests {
		ability = ability || predicate == "CanNukeCity"
	}
	if !ability {
		return fail, ErrNativeNuclearAttackUnavailable
	}
	origin, exists := f.tiles[unit.TileID]
	target, targetKnown := f.tiles[request.TargetTileID]
	if !exists || !targetKnown {
		return fail, ErrNativeNuclearAttackUnavailable
	}
	radius, err := nativeNuclearSourceRange(f.runtime, definition)
	if err != nil {
		return fail, err
	}
	dx, dy := f.state.TileDelta(origin, target)
	squared := float64(dx)*float64(dx) + float64(dy)*float64(dy)
	if squared >= float64(radius)*float64(radius) {
		return fail, ErrNativeNuclearAttackUnavailable
	}
	movers := []Unit{unit}
	if unit.ArmyID != "" {
		army, exists := armyByID(&f.state, unit.ArmyID)
		if !exists || army.OwnerID != f.actor || len(army.UnitIDs) == 0 {
			return fail, ErrNativeNuclearAttackUnavailable
		}
		movers = nil
		seen := map[string]bool{}
		for _, id := range army.UnitIDs {
			member, exists := f.own[id]
			if !exists || seen[id] || member.ArmyID != army.ID || member.TileID != unit.TileID || member.TransportID != "" || member.InSpace {
				return fail, ErrNativeNuclearAttackUnavailable
			}
			seen[id] = true
			movers = append(movers, member)
		}
		if !seen[unit.ID] {
			return fail, ErrNativeNuclearAttackUnavailable
		}
	}
	allAir := true
	maximum := 0.0
	legacyMaximum := 0
	for _, member := range movers {
		current := float64(member.Movement)
		if f.runtime.NativeUnitMovementVersion == rules.NativeUnitMovementVersion || member.NativeMovement != nil {
			var err error
			current, err = CurrentUnitMovement(member)
			if err != nil {
				return fail, ErrNativeNuclearAttackUnavailable
			}
		}
		if current <= 0 && (member.FirstMove == nil || !*member.FirstMove) {
			return fail, ErrNativeNuclearAttackUnavailable
		}
		allAir = allAir && member.Domain == DomainAir
		maximum = math.Max(maximum, current)
		legacyMaximum = max(legacyMaximum, member.Movement)
	}
	searchRadius := legacyMaximum + 1
	if allAir {
		searchRadius = legacyMaximum/100 + 1
	}
	if f.runtime.NativeUnitMovementVersion == rules.NativeUnitMovementVersion {
		searchRadius = int(math.Ceil(maximum)) + 1
		if allAir {
			searchRadius = int(math.Ceil(maximum/100)) + 1
		}
	}
	local := f.state
	local.Tiles = nil
	local.Cities = nil
	local.Overlays = nil
	local.Units = f.knownUnits
	tiles := map[string]Tile{}
	coordinates := map[[2]int]string{}
	for id, tile := range f.tiles {
		if err := ctx.Err(); err != nil {
			return fail, err
		}
		x, y := f.state.TileDelta(origin, tile)
		if max(absInt(x), absInt(y)) > searchRadius {
			continue
		}
		tiles[id] = tile
		coordinates[[2]int{tile.X, tile.Y}] = id
		local.Tiles = append(local.Tiles, tile)
	}
	for _, c := range f.cities {
		if _, inside := tiles[c.TileID]; inside {
			local.Cities = append(local.Cities, c)
		}
	}
	for _, overlay := range f.state.Overlays {
		if _, inside := tiles[overlay.TileID]; inside {
			local.Overlays = append(local.Overlays, overlay)
		}
	}
	moverPointers := make([]*Unit, len(movers))
	for i := range movers {
		moverPointers[i] = &movers[i]
	}
	domains := movementDomains(local, movers[0])
	queue := &routeQueue{{id: origin.ID}}
	heap.Init(queue)
	best := map[string]int{origin.ID: 0}
	previous := map[string]string{}
	costs := map[string]int{}
	foreignCities := map[string]bool{}
	for _, c := range local.Cities {
		foreignCities[c.TileID] = c.OwnerID != f.actor
	}
	for queue.Len() > 0 {
		if err := ctx.Err(); err != nil {
			return fail, err
		}
		if len(best) > 1<<20 {
			return fail, ErrNativeNuclearAttackUnavailable
		}
		current := heap.Pop(queue).(routeNode)
		if best[current.id] != current.cost {
			continue
		}
		if current.id == target.ID {
			path := []string{}
			for id := target.ID; id != origin.ID; id = previous[id] {
				if id == "" {
					return fail, ErrNativeNuclearAttackUnavailable
				}
				path = append(path, id)
			}
			for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
				path[i], path[j] = path[j], path[i]
			}
			if len(path) == 0 {
				return fail, ErrNativeNuclearAttackUnavailable
			}
			if !f.flightBudgets(movers, unit.ID, path, costs) {
				return fail, ErrNativeNuclearAttackUnavailable
			}
			return nativeNuclearFlight{path: path, movers: movers}, nil
		}
		if current.id != origin.ID && !moversIgnoreZOC(moverPointers) && inEnemyZOC(local, f.runtime, f.actor, current.id, domains) {
			continue
		}
		from := tiles[current.id]
		neighbors := []string{}
		for x := -1; x <= 1; x++ {
			for y := -1; y <= 1; y++ {
				if x == 0 && y == 0 {
					continue
				}
				point, valid := f.state.coordinate(from.X+x, from.Y+y)
				id, exists := coordinates[point]
				if valid && exists && id != current.id {
					neighbors = append(neighbors, id)
				}
			}
		}
		sort.Strings(neighbors)
		for _, id := range neighbors {
			to := tiles[id]
			if id != target.ID {
				if foreignCities[id] || !canEnterMovementTile(local, f.runtime, f.actor, moverPointers, domains, to) {
					continue
				}
			} else {
				legal := true
				for _, member := range movers {
					legal = legal && domainCanEnter(f.runtime, []string{member.Domain}, EffectiveTerrain(local, id))
				}
				if !legal {
					continue
				}
			}
			cost, exists := costs[id]
			if !exists {
				var known bool
				cost, known = terrainCost(local, f.runtime, id)
				if !known {
					continue
				}
				costs[id] = cost
			}
			step := 0
			for _, member := range movers {
				step = max(step, UnitStepCost(1, member.Domain, cost))
			}
			if step < 1 || current.cost > int(^uint(0)>>1)-step {
				continue
			}
			total := current.cost + step
			if old, exists := best[id]; exists && old <= total {
				continue
			}
			best[id] = total
			previous[id] = current.id
			heap.Push(queue, routeNode{id: id, cost: total, estimate: total})
		}
	}
	return fail, ErrNativeNuclearAttackUnavailable
}
func nativeNuclearFuelRemaining(unit Unit, profile *rules.RuntimeNativeNuclearAttack, cost int) (int, bool) {
	if profile != nil && hasEffect(unit.Effects, EffectNoFuelThenCrash) {
		if unit.Fuel <= 0 {
			return 0, false
		}
		remaining := float64(unit.Fuel) - profile.NonSpaceFuelCost
		if remaining < 0 {
			return 0, false
		}
		return int(remaining), true
	}
	if unit.MaxFuel <= 0 {
		return unit.Fuel, true
	}
	if unit.Fuel < cost {
		return 0, false
	}
	return unit.Fuel - cost, true
}

// Diplomat::TargetNuclearAttack uses the raw DB maximum, not the live
// movement budget or effective sea/wonder maximum. Its sint32 conversion
// occurs after division and subtraction.
func nativeNuclearSourceRange(runtime *rules.RuntimeRules, definition rules.RuntimeUnitDefinition) (int, error) {
	if runtime == nil {
		return 0, ErrNativeNuclearAttackUnavailable
	}
	if runtime.NativeUnitMovementVersion == "" {
		// Preserve all previously admitted integer pins, not just source DB
		// bounds imposed by the new optional exact movement profile.
		radius := definition.Movement/100 - 5
		if radius <= 0 {
			return 0, ErrNativeNuclearAttackUnavailable
		}
		return radius, nil
	}
	profile := definition.NativeMovement
	if runtime.NativeUnitMovementVersion != rules.NativeUnitMovementVersion || profile == nil || profile.Version != rules.NativeUnitMovementVersion || profile.UnitID != definition.ID {
		return 0, ErrNativeNuclearAttackUnavailable
	}
	maximum := profile.Maximum
	if maximum < 0 || maximum > math.MaxInt32 || math.IsNaN(maximum) || math.IsInf(maximum, 0) {
		return 0, ErrNativeNuclearAttackUnavailable
	}
	radius := int(maximum/100 - 5)
	if radius <= 0 {
		return 0, ErrNativeNuclearAttackUnavailable
	}
	return radius, nil
}

func (f *NativeNuclearAttackPreflight) flightBudgets(movers []Unit, weapon string, path []string, costs map[string]int) bool {
	budgets := append([]Unit(nil), movers...)
	alive := make([]bool, len(budgets))
	for i, unit := range budgets {
		if f.runtime.NativeUnitMovementVersion == rules.NativeUnitMovementVersion && unit.NativeMovement == nil {
			return false
		}
		// The trial budget must not debit the caller's canonical/owned input.
		budgets[i].NativeMovement = cloneNativeUnitMovement(unit.NativeMovement)
		alive[i] = true
		if hasEffect(unit.Effects, EffectNoFuelThenCrash) && unit.Fuel <= 0 {
			return false
		}
	}
	for step, id := range path {
		for i := range budgets {
			if !alive[i] {
				continue
			}
			unit := &budgets[i]
			final := step == len(path)-1
			if final && unit.ID != weapon {
				continue
			}
			cost := UnitStepCost(1, unit.Domain, costs[id])
			after, allowed, err := unitMovementRemaining(*unit, cost, unit.FirstMove)
			if err != nil || !allowed {
				return false
			}
			if final {
				fuel, allowed := nativeNuclearFuelRemaining(*unit, f.runtime.NativeNuclearAttack, cost)
				if !allowed {
					return false
				}
				*unit = after
				unit.Fuel = fuel
				consumeFirstMove(unit)
				continue
			}
			unit.TileID = id
			if hasEffect(unit.Effects, EffectNoFuelThenCrash) && unit.Fuel <= int(f.runtime.NativeNuclearAttack.NonSpaceFuelCost) && f.unknownRefuelTiles[id] && !f.knownRefuelTiles[id] {
				return false
			}
			after, crashed, err := nativeUnitMoveBudget(*unit, cost, int(f.runtime.NativeNuclearAttack.NonSpaceFuelCost), f.knownRefuelTiles[id])
			if err != nil {
				return false
			}
			*unit = after
			if crashed {
				if unit.ID == weapon {
					return true
				}
				alive[i] = false
			}
		}
	}
	return true
}

func executeNativeNuclearAttack(state *State, actor string, request NativeNuclearAttackRequest, runtime *rules.RuntimeRules) (string, error) {
	return executeNativeNuclearAttackContext(context.Background(), state, actor, request, runtime)
}

func executeNativeNuclearAttackContext(ctx context.Context, state *State, actor string, request NativeNuclearAttackRequest, runtime *rules.RuntimeRules) (string, error) {
	if ctx == nil || state == nil {
		return "", ErrNativeNuclearAttackUnavailable
	}
	frame, err := PrepareNativeNuclearAttack(ctx, *state, actor)
	if err != nil {
		return "", err
	}
	flight, err := frame.plan(ctx, request)
	if err != nil {
		return "", err
	}
	for _, id := range flight.path[:len(flight.path)-1] {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if err := moveUnitWithNativeFuelContext(ctx, state, actor, moveUnitPayload{UnitID: request.UnitID, Path: []string{id}}, runtime, runtime.NativeNuclearAttack); err != nil {
			return "", err
		}
		if _, alive := unitByID(*state, request.UnitID); !alive {
			return EventNuclearAttackFailed, nil
		}
	}
	weapon, exists := unitByID(*state, request.UnitID)
	if !exists {
		return EventNuclearAttackFailed, nil
	}
	city, exists := cityByID(*state, request.TargetCityID)
	if !exists || city.TileID != request.TargetTileID || city.OwnerID == actor {
		return "", ErrNativeNuclearAttackUnavailable
	}
	cost, known := terrainCost(*state, runtime, request.TargetTileID)
	if !known {
		return "", ErrNativeNuclearAttackUnavailable
	}
	remaining, allowed := MovementRemaining(weapon.Movement, UnitStepCost(1, weapon.Domain, cost), weapon.FirstMove)
	if !allowed {
		return "", ErrNativeNuclearAttackUnavailable
	}
	fuel, allowed := nativeNuclearFuelRemaining(*weapon, runtime.NativeNuclearAttack, UnitStepCost(1, weapon.Domain, cost))
	if !allowed {
		return "", ErrNativeNuclearAttackUnavailable
	}
	weapon.Movement = remaining
	weapon.Fuel = fuel
	consumeFirstMove(weapon)
	if err := setWarStateContext(ctx, state, actor, city.OwnerID, true); err != nil {
		return "", err
	}
	city, exists = cityByID(*state, request.TargetCityID)
	if !exists {
		return "", ErrNativeNuclearAttackUnavailable
	}
	if cityProtectedFromNuclearAttack(*state, *city) {
		if state.AIObservationTrace != nil && state.AIObservationTrace.nuclearExecution != nil {
			state.AIObservationTrace.nuclearExecution.protected = true
		}
		removeUnitAndCargo(state, request.UnitID)
		return EventNuclearAttackFailed, nil
	}
	recordNativeDiplomaticNuclearLaunch(state, actor)
	recordNativeNuclearLaunchObservation(state, actor, city.OwnerID, "nuke-city", request.UnitID, request.TargetCityID)
	if err := detonateNukeAtCityContext(ctx, state, city.ID, request.UnitID, runtime); err != nil {
		return "", err
	}
	removeUnitAndCargo(state, request.UnitID)
	return EventNuclearAttack, nil
}

func nativeNuclearPhaseEligible(state State, actor string) bool {
	if state.Terminal.Ended {
		return false
	}
	player, exists := playerByIDValue(state, actor)
	if !exists || player.Lifecycle != PlayerActive {
		return false
	}
	if state.Phase.ResolutionLocked {
		return true
	}
	if state.Phase.Mode != turns.ModeSimultaneous && state.Phase.Mode != turns.ModeHybrid {
		return activeActor(state, actor) == nil
	}
	policy, err := turns.New(state.Phase.Mode, time.Second)
	if err != nil {
		return false
	}
	_, _, err = policy.Apply(state.AsTurnPolicyState(), turns.Command{Kind: turns.CommandManagement, ActorID: actor}, time.Time{})
	return err == nil
}
