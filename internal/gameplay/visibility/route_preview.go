package visibility

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"sort"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const UnitRoutePreviewVersion = "ctp2-viewer-route-preview-v1"

var ErrStaleRoutePreview = errors.New("route preview revision/rules changed")

type RoutePreviewRequest struct {
	UnitID           string `json:"unit_id"`
	TargetX          int    `json:"target_x"`
	TargetY          int    `json:"target_y"`
	ExpectedRevision int64  `json:"expected_revision"`
	ContentHash      string `json:"content_hash"`
}
type RoutePreviewLeg struct {
	TileID          string `json:"tile_id"`
	X               int    `json:"x"`
	Y               int    `json:"y"`
	OwnerTurnOffset int    `json:"owner_turn_offset"`
}
type UnitRoutePreview struct {
	Version      string            `json:"version"`
	PlayerID     string            `json:"player_id"`
	UnitID       string            `json:"unit_id"`
	ArmyID       string            `json:"army_id,omitempty"`
	MemberIDs    []string          `json:"member_ids"`
	Revision     int64             `json:"revision"`
	ContentHash  string            `json:"content_hash"`
	Turn         int               `json:"turn"`
	OriginTileID string            `json:"origin_tile_id"`
	TargetX      int               `json:"target_x"`
	TargetY      int               `json:"target_y"`
	Status       string            `json:"status"`
	Assumption   string            `json:"assumption"`
	Legs         []RoutePreviewLeg `json:"legs"`
}

type routePreviewMemberFacts struct {
	unsupported, ignoresZOC bool
	fuel, maxFuel           int
	refreshedMovement       int
	exact                   bool
	exactMovement           float64
	sourceFuel, fuelCrash   bool
	fuelDebit               int
}

type routeMemberBudget struct {
	remaining, fuel, maxFuel int
	exactRemaining           float64
	first, exact             bool
	sourceFuel, fuelCrash    bool
	fuelDebit                int
}

func (b *routeMemberBudget) step(cost int) bool {
	if b.maxFuel > 0 && b.fuel < cost {
		return false
	}
	var ok bool
	if b.exact {
		b.exactRemaining, ok = engine.SourceMovementRemaining(b.exactRemaining, float64(cost), &b.first)
	} else {
		b.remaining, ok = engine.MovementRemaining(b.remaining, cost, &b.first)
	}
	if ok {
		b.first = false
		if b.maxFuel > 0 && !b.sourceFuel {
			b.fuel -= cost
		}
	}
	return ok
}

type routePreviewRoster struct {
	selected, complete bool
	armies             map[string][]string
}

// Own only navigation dependencies before any later context callback can mutate
// borrowed first-move pointers, rules/masks, roster records or visible cell facts.
func routePreviewNavigationSnapshot(p Projection) (*MovementPlanner, Projection, map[string]routePreviewMemberFacts, routePreviewRoster) {
	planner := NewMovementPlanner(p)
	owned := planner.projection
	owned.ViewerPlayerID = p.ViewerPlayerID
	owned.Revision = p.Revision
	owned.Turn = p.Turn
	owned.TurnContext = copyValue(p.TurnContext)
	owned.Rules.ContentHash = p.Rules.ContentHash
	owned.routeRefuel = maps.Clone(p.routeRefuel)
	owned.routeSourceRefuel = maps.Clone(p.routeSourceRefuel)
	owned.routeUnknownSourceRefuel = maps.Clone(p.routeUnknownSourceRefuel)
	types := make(map[string]rules.RuntimeUnitDefinition, len(p.Rules.Units))
	for _, d := range p.Rules.Units {
		types[d.ID] = d
	}
	facts := make(map[string]routePreviewMemberFacts, len(p.Units))
	for _, unit := range p.Units {
		unknownTransit := p.Rules.NativeTransitVersion != "" && (p.Rules.NativeTransitVersion != rules.NativeTransitVersion || unit.NativeTransit == nil)
		invalidTransit := unit.NativeTransit != nil && (unit.NativeTransit.Version != rules.NativeTransitVersion || unit.NativeTransit.InWormhole)
		fact := routePreviewMemberFacts{
			unsupported: unit.InSpace || unit.Domain == engine.DomainSpace || unit.TransportID != "" || unknownTransit || invalidTransit,
			ignoresZOC:  hasEffect(unit.Effects, engine.EffectIgnoreZOC),
		}
		definition := types[unit.TypeID]
		if definition.NativeMovement != nil || unit.NativeMovement != nil {
			current, err := engine.CurrentUnitMovement(engine.Unit{Movement: unit.Movement, NativeMovement: unit.NativeMovement})
			fact.unsupported = fact.unsupported || definition.NativeMovement == nil || err != nil
			fact.exact, fact.exactMovement = true, current
		}
		fact.fuelCrash = hasEffect(unit.Effects, engine.EffectNoFuelThenCrash)
		if profile := p.Rules.NativeNuclearAttack; profile != nil {
			cost := profile.NonSpaceFuelCost
			fact.sourceFuel = true
			if profile.Version == rules.NativeNuclearAttackVersion && cost >= 0 && cost <= math.MaxInt32 && math.Trunc(cost) == cost {
				fact.fuelDebit = int(cost)
			} else if fact.fuelCrash {
				fact.unsupported = true
			}
		}
		if unit.Fuel != nil {
			fact.fuel, fact.maxFuel = unit.Fuel.Remaining, unit.Fuel.Maximum
			fact.unsupported = fact.unsupported || fact.fuel < 0 || fact.maxFuel <= 0 || fact.fuel > fact.maxFuel
		} else if definition.MaxFuel > 0 || fact.fuelCrash {
			fact.unsupported = true
		}
		fact.refreshedMovement = unit.MaxMovement
		if unit.MaxMovement > 0 && unit.MaxMovement <= 1<<31-1 && unit.MaxHealth <= 1<<31-1 {
			fact.refreshedMovement = engine.LegacyMovementAfterDamage(engine.Unit{Health: unit.Health, MaxHealth: unit.MaxHealth, NativeHealth: unit.NativeHealth, ExactHealth: unit.ExactHealth, Effects: unit.Effects}, unit.MaxMovement)
		}
		facts[unit.ID] = fact
	}
	return planner, owned, facts, snapshotRoutePreviewRoster(p)
}

// Ordinary ZOC uses the group's terrain domains, even when source masks grant
// entry on terrain that none of the projected movement domains could enter.
func routePreviewZOCUsesTerrain(members []UnitProjection, domains []string) bool {
	for _, member := range members {
		if projectedDomainAllows(domains, member.Domain) {
			return true
		}
	}
	return false
}

// Observation bindings establish only read-projection completeness. They never
// replace canonical command membership, source callbacks or execution authority.
func snapshotRoutePreviewRoster(p Projection) routePreviewRoster {
	roster := routePreviewRoster{selected: p.Rules.NativeArmyRosterVersion != "", armies: map[string][]string{}}
	observation := p.NativePhysicalOrder
	if !roster.selected || p.Rules.NativeArmyRosterVersion != rules.NativeArmyRosterVersion || observation == nil {
		return roster
	}
	if observation.Version != rules.NativePhysicalOrderVersion || observation.Revision != p.Revision || observation.Turn != p.Turn || observation.PlayerID != p.ViewerPlayerID || observation.RulesHash != p.Rules.ContentHash || observation.UnitIDs == nil || observation.Armies == nil {
		return roster
	}
	unitIDs := map[string]bool{}
	for _, id := range observation.UnitIDs {
		if id == "" || unitIDs[id] {
			return roster
		}
		unitIDs[id] = true
	}
	count := 0
	for _, unit := range p.Units {
		if unit.OwnerID == p.ViewerPlayerID {
			count++
			if !unitIDs[unit.ID] {
				return roster
			}
		}
	}
	if count != len(unitIDs) {
		return roster
	}
	grouped := map[string]bool{}
	for _, army := range observation.Armies {
		if _, duplicate := roster.armies[army.ArmyID]; duplicate || army.ArmyID == "" || army.MemberOrderVersion != rules.OriginalArmyMemberOrderVersion || len(army.UnitIDs) == 0 || len(army.UnitIDs) > 12 {
			return roster
		}
		for _, id := range army.UnitIDs {
			if !unitIDs[id] || grouped[id] {
				return roster
			}
			grouped[id] = true
		}
		roster.armies[army.ArmyID] = append([]string(nil), army.UnitIDs...)
		sort.Strings(roster.armies[army.ArmyID])
	}
	roster.complete = true
	return roster
}

// PreviewMovementRouteForController binds the server-known controller policy;
// controller is not a client-selectable JSON request field.
func PreviewMovementRouteForController(ctx context.Context, p Projection, request RoutePreviewRequest, controller string) (*UnitRoutePreview, error) {
	if controller != engine.ControllerHuman && controller != engine.ControllerAI {
		return nil, errors.New("route preview controller unavailable")
	}
	return previewMovementRoute(ctx, p, request, controller)
}

// PreviewMovementRoute is a read-only observation, never execution permission.
// It consumes ONLY the already viewer-authorized immutable snapshot.
func PreviewMovementRoute(ctx context.Context, p Projection, request RoutePreviewRequest) (*UnitRoutePreview, error) {
	return PreviewMovementRouteForController(ctx, p, request, engine.ControllerHuman)
}
func previewMovementRoute(ctx context.Context, p Projection, request RoutePreviewRequest, controller string) (result *UnitRoutePreview, err error) {
	defer func() {
		if err != nil {
			result = nil
			return
		}
		if ctx != nil {
			if canceled := ctx.Err(); canceled != nil {
				result = nil
				err = canceled
			}
		}
	}()
	if ctx == nil {
		return nil, errors.New("route preview requires context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if p.Rules == nil || p.ViewerPlayerID == "" || request.UnitID == "" {
		return nil, errors.New("route preview inputs unavailable")
	}
	if request.ExpectedRevision != p.Revision || request.ContentHash == "" || request.ContentHash != p.Rules.ContentHash {
		return nil, ErrStaleRoutePreview
	}
	if len(p.Tiles) > MaxFutureRouteCells || len(p.Units) > MaxFutureRouteCells || len(p.Cities) > MaxFutureRouteCells {
		return nil, errors.New("route preview exceeds snapshot bound")
	}
	planner, owned, facts, roster := routePreviewNavigationSnapshot(p)
	p = owned
	result = &UnitRoutePreview{Version: UnitRoutePreviewVersion, PlayerID: p.ViewerPlayerID, UnitID: request.UnitID, Revision: p.Revision, ContentHash: p.Rules.ContentHash, Turn: p.Turn, TargetX: request.TargetX, TargetY: request.TargetY, Status: "unavailable", Assumption: "known-current-map-and-unchanged-future-movement-capacity", Legs: []RoutePreviewLeg{}, MemberIDs: []string{}}
	var subject UnitProjection
	found := false
	ids := map[string]bool{}
	for _, unit := range p.Units {
		if ids[unit.ID] {
			return nil, errors.New("ambiguous preview unit identity")
		}
		ids[unit.ID] = true
		if unit.ID == request.UnitID {
			subject = unit
			found = true
		}
	}
	if !found || subject.OwnerID != p.ViewerPlayerID {
		return nil, errors.New("route preview subject unavailable")
	}
	if p.TurnContext != nil && (p.TurnContext.Status == "ended" || p.TurnContext.Status == "resolving" || p.TurnContext.Revision != p.Revision || p.TurnContext.Turn != p.Turn) {
		return result, nil
	}
	result.ArmyID = subject.ArmyID
	result.OriginTileID = subject.TileID
	members := projectedMovers(p, subject)
	if err := validateFutureMembers(ctx, members); err != nil {
		if canceled := ctx.Err(); canceled != nil {
			return nil, canceled
		}
		return result, nil
	}
	memberIDs := make([]string, 0, len(members))
	ignoresZOC := true
	for _, member := range members {
		if member.OwnerID != p.ViewerPlayerID || member.TileID != subject.TileID || member.Movement < 0 || facts[member.ID].unsupported {
			return result, nil
		}
		memberIDs = append(memberIDs, member.ID)
		ignoresZOC = ignoresZOC && facts[member.ID].ignoresZOC
	}
	sort.Strings(memberIDs)
	if roster.selected {
		expected, known := roster.armies[subject.ArmyID]
		if !roster.complete || !known || len(expected) != len(memberIDs) {
			return result, nil
		}
		for i, id := range expected {
			if id != memberIDs[i] {
				return result, nil
			}
		}
	}
	result.MemberIDs = memberIDs
	if p.Rules.NativeConnectivity != nil {
		if p.Rules.NativeConnectivity.Version != rules.OriginalNativeConnectivityVersion {
			return result, nil
		}
		if _, known := projectedSourceMovementMasks(p, members); !known {
			return result, nil
		}
		for _, tile := range p.Tiles {
			if !tile.Stale && tile.Planning != nil && tile.Planning.SourceMovement == nil {
				return result, nil
			}
		}
	}
	if err := planner.validateFutureGeometry(ctx); err != nil {
		if canceled := ctx.Err(); canceled != nil {
			return nil, canceled
		}
		return result, nil
	}
	if planner.geometry == nil {
		return result, nil
	}
	if request.TargetX < 0 || request.TargetY < 0 || request.TargetX >= planner.geometry.Width || request.TargetY >= planner.geometry.Height {
		return nil, errors.New("route preview destination outside public geometry")
	}
	tiles := map[string]TileProjection{}
	points := map[[2]int]bool{}
	target := ""
	for _, tile := range planner.projection.Tiles {
		if tile.ID == "" || points[[2]int{tile.X, tile.Y}] {
			return result, nil
		}
		if _, duplicate := tiles[tile.ID]; duplicate {
			return result, nil
		}
		tiles[tile.ID] = tile
		points[[2]int{tile.X, tile.Y}] = true
		if tile.Stale || tile.Planning == nil {
			continue
		}
		if tile.Planning.EnemyZOC && (ignoresZOC || !routePreviewZOCUsesTerrain(members, tile.Planning.Domains)) {
			tile.Planning.EnemyZOC = false // planner owns these cells
		}
		if tile.X == request.TargetX && tile.Y == request.TargetY {
			target = tile.ID
		}
	}
	partial := target == ""
	var destination *movementPreviewDestination
	if partial {
		destination = &movementPreviewDestination{X: request.TargetX, Y: request.TargetY}
	}
	// Human secondary path preference never changes movement costs. AI uses
	// its actual ordinary robot policy; the adapter, not request JSON, binds it.
	path, err := planner.searchDestination(ctx, request.UnitID, target, controller == engine.ControllerHuman, true, destination)
	if err != nil {
		if canceled := ctx.Err(); canceled != nil {
			return nil, canceled
		}
		if !errors.Is(err, errNoLegalVisibleRoute) && !errors.Is(err, errMovementTargetNotVisible) {
			return result, nil
		}
		result.Status = "blocked"
		if partial {
			result.Status = "unknown"
		}
		return result, nil
	}
	if len(path) > MaxFutureRouteCells {
		return nil, errors.New("route preview exceeds leg bound")
	}
	budgets := make([]routeMemberBudget, len(members))
	scratch := make([]routeMemberBudget, len(members))
	ownRefuelCities := make(map[string]bool)
	for _, city := range p.Cities {
		if city.OwnerID == p.ViewerPlayerID {
			ownRefuelCities[city.TileID] = true
		}
	}
	for i, member := range members {
		fact := facts[member.ID]
		budgets[i] = routeMemberBudget{
			remaining: member.Movement, exactRemaining: fact.exactMovement, exact: fact.exact,
			first: member.FirstMove != nil && *member.FirstMove, fuel: fact.fuel, maxFuel: fact.maxFuel,
			sourceFuel: fact.sourceFuel, fuelCrash: fact.fuelCrash, fuelDebit: fact.fuelDebit,
		}
	}
	offset := 0
	from := subject.TileID
	for _, id := range path {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		tile, exists := tiles[id]
		if !exists || tile.Planning == nil || tile.Stale {
			return nil, fmt.Errorf("preview path lost observed tile")
		}
		advance := func() bool {
			for i, member := range members {
				scratch[i] = budgets[i]
				if !scratch[i].step(projectedStepCost(p, member, tile.Planning.Cost)) {
					return false
				}
			}
			return true
		}
		if !advance() {
			offset++
			canRefuel := ownRefuelCities[from] || p.routeRefuel[from]
			unknownReset := false
			for i, member := range members {
				budget := &budgets[i]
				cost := projectedStepCost(p, member, tile.Planning.Cost)
				unknownReset = unknownReset || budget.exact || !canRefuel && p.routeRefuel == nil && budget.fuel < cost && budget.maxFuel >= cost
				budget.remaining, budget.first = facts[member.ID].refreshedMovement, true
				canResetFuel := canRefuel
				if budget.sourceFuel && budget.fuelCrash {
					sourceRefuel := ownRefuelCities[from] || p.routeSourceRefuel[from]
					// Retained movement still uses its legacy check before waiting
					// when the tank is too low to attempt this step.
					canResetFuel = sourceRefuel && (budget.fuel >= cost || canRefuel)
					unknownReset = unknownReset || !sourceRefuel && p.routeUnknownSourceRefuel[from]
				}
				if canResetFuel && budget.maxFuel > 0 {
					budget.fuel = budget.maxFuel
				}
			}
			if unknownReset || !advance() {
				switch {
				case len(result.Legs) > 0:
					result.Status = "partial"
				case unknownReset:
					result.Status = "unavailable"
				default:
					result.Status = "blocked"
				}
				return result, nil
			}
		}
		for i := range scratch {
			budget := &scratch[i]
			if !budget.sourceFuel || !budget.fuelCrash {
				continue
			}
			ready := ownRefuelCities[id] || p.routeSourceRefuel[id]
			after, survived := engine.SourceFuelAfterStep(budget.fuel, budget.maxFuel, budget.fuelDebit, ready)
			if !survived {
				result.Status = "blocked"
				if len(result.Legs) > 0 {
					result.Status = "partial"
				} else if p.routeSourceRefuel == nil || p.routeUnknownSourceRefuel[id] {
					result.Status = "unavailable"
				}
				return result, nil
			}
			budget.fuel = after
		}
		budgets, scratch = scratch, budgets
		from = id
		result.Legs = append(result.Legs, RoutePreviewLeg{TileID: id, X: tile.X, Y: tile.Y, OwnerTurnOffset: offset})
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	result.Status = "complete"
	if partial {
		result.Status = "partial"
	}
	return result, nil
}
