package engine

import (
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// NativeSourceRefuelOpportunity is own actor data, not a scheduler task or
// a grant to move. An empty CityID selects the existing airfield branch.
type NativeSourceRefuelOpportunity struct{ ArmyID, UnitID, CityID string }

const nativeSourceRefuelCommandPrefix = "native-refuel:"

func NativeSourceRefuelCommandID(ref NativeSourceCallbackReference) string {
	return fmt.Sprintf("%s%s:%d:%d", nativeSourceRefuelCommandPrefix, ref.NativeIdentityHash, ref.EventSerial, ref.FrameGeneration)
}

// This only chooses whether to continue replaying the pure prefix. Actual
// admission requires the exact final callback, original CAS and locked chooser.
func isNativeSourceRefuelSubmission(command *Command) bool {
	return command != nil && command.AI != nil && command.Type == CommandMoveUnit && command.IdempotencyKey == command.ID && strings.HasPrefix(command.ID, nativeSourceRefuelCommandPrefix)
}

type nativeSourceRefuelOffer struct {
	NativeSourceRefuelOpportunity
	from, to, airportID, unitType string
	fuel, capacity                int
	movementAfter                 float64
}

func (request NativeParticipantProgressRequest) NativeSourceRefuelOpportunity() (*NativeSourceRefuelOpportunity, error) {
	if request.origin == nil || request.SourceCallback == nil || request.SourceCallback.Callback != NativeSourceCallbackMatchResources {
		return nil, ErrNativeSourceFrameUnavailable
	}
	supplied := cloneNativeProgressRequest(request)
	supplied.origin = nil
	if !reflect.DeepEqual(supplied, request.origin.scope) {
		return nil, ErrNativeSourceFrameUnavailable
	}
	return OwnNativeSourceRefuelOpportunity(request.origin.state, request.Cursor.PlayerID)
}

func OwnNativeSourceRefuelOpportunity(state State, actor string) (*NativeSourceRefuelOpportunity, error) {
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		return nil, err
	}
	ref, err := CurrentNativeSourceCallbackReference(state, actor, NativeSourceCallbackMatchResources)
	if err != nil {
		return nil, err
	}
	offer, err := nativeSourceRefuelOfferAtCallback(state, ref, runtime)
	if offer == nil || err != nil {
		return nil, err
	}
	return &offer.NativeSourceRefuelOpportunity, nil
}

// The caller has just obtained or validated ref against state.
func nativeSourceRefuelOfferAtCallback(state State, ref NativeSourceCallbackReference, runtime *rules.RuntimeRules) (*nativeSourceRefuelOffer, error) {
	actor := ref.Actor
	cycles, err := nativeSourceMatchingCycles(runtime)
	if err != nil {
		return nil, err
	}
	if ref.EventKind != NativeSourceEventProcessMatches || ref.Callback != NativeSourceCallbackMatchResources || ref.EventActor != actor || ref.MatchCycle != cycles-1 || state.Phase.Mode != turns.ModeSequential || runtime.NativeNuclearAttack == nil || runtime.NativeUnitMovementVersion != NativeUnitMovementVersion {
		return nil, nil
	}
	player, known := playerByIDValue(state, actor)
	h := state.NativeSourceTurn
	if !known || player.Controller != ControllerAI || player.NativeIndex == nil || h.Scheduler == nil || h.Wormhole == nil {
		return nil, nil
	}
	slot := h.Scheduler.Slots[*player.NativeIndex]
	if slot.Work == nil || slot.Work.Matching != nil || slot.Work.CommittedAgents != 0 || len(slot.Work.Matches) != 0 || len(slot.NewGoals) != 0 {
		return nil, nil
	}
	for _, goal := range slot.Goals {
		if !nativeSourceUnrankedGoal(goal) {
			return nil, nil
		}
	}
	armies, err := SourceActorArmyRoster(state, actor)
	if err != nil {
		return nil, err
	}
	units, err := SourceActorUnitRoster(state, actor)
	if err != nil {
		return nil, err
	}
	cities, err := SourceActorCityRoster(state, actor)
	if err != nil {
		return nil, err
	}
	if len(armies) != 1 || len(units) != 1 || len(cities) > 1 {
		return nil, nil
	}
	army, armyKnown := armyByID(&state, armies[0])
	unit, unitKnown := unitByID(state, units[0])
	if !armyKnown || !unitKnown || unit.OwnerID != actor || !nativeSingletonMember(*unit, army) || !nativeArmyOrdersKnownEmpty(*army) || army.NativeBegin == nil || army.NativeBegin.Pirating || army.NativeBegin.InSpace || army.NativeBegin.ExecutedThisTurn {
		return nil, nil
	}
	if unit.Domain != DomainAir || unit.Health <= 0 || unit.Asleep || unit.Fortified || unit.InSpace || unit.TransportID != "" || unit.CargoCapacity != 0 {
		return nil, nil
	}
	for _, order := range state.MovementOrders {
		if order.PlayerID == actor && (order.UnitID == unit.ID || containsString(order.UnitIDs, unit.ID)) {
			return nil, nil
		}
	}
	definition, known := runtime.Unit(unit.TypeID)
	if !known || definition.OriginalClass == nil || definition.OriginalClass.Nuclear || definition.OriginalClass.CanBombard || definition.TransportCapacity != 0 || definition.NativeBegin == nil || !definition.NativeBegin.NoFuelThenCrash {
		return nil, nil
	}
	nation := nationForID(&state, player.NationID)
	if nation == nil || nation.NativeParticipant == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	if nation.NativeParticipant.Phase != NativeParticipantPhaseMap || nation.NativeParticipant.Pending != nil {
		return nil, nil
	}
	for _, advance := range definition.ObsoleteBy {
		if containsString(nation.Advances, advance) {
			return nil, nil
		}
	}
	program, err := runtime.NativeController.Program()
	if err != nil {
		return nil, err
	}
	_, strategy, err := program.AdvanceRetainedStrategy(nation.NativeParticipant.CurrentStrategy, nil)
	if err != nil {
		return nil, err
	}
	if raw, present := strategy.Scalar("DisbandArmyCount"); present {
		count, err := strconv.ParseInt(raw, 10, 32)
		if err != nil || count < 0 || count > math.MaxInt16 {
			return nil, nil
		}
	}
	if !nativeSourcePlayerScriptsExclude(runtime, "BeginTurnExecute") {
		return nil, nil
	}
	for _, event := range []string{"MoveOrder", "MoveArmy", "FinishMove", "MoveUnits"} {
		if !nativeSourceScriptsExcludeEvent(runtime, event) {
			return nil, nil
		}
	}
	return nativeSourceObservedRefuelArrival(state, actor, *unit, runtime)
}

// The proposal (including the factory's locked replay of the chooser) must
// use the same current tile and unit disclosure as the viewer projection.
func nativeSourceObservedRefuelArrival(state State, actor string, unit Unit, runtime *rules.RuntimeRules) (*nativeSourceRefuelOffer, error) {
	visible := MovementSight(state, actor, true)
	known := state
	known.Units = nil
	for _, candidate := range state.Units {
		if MovementUnitVisible(state, actor, visible, candidate) {
			known.Units = append(known.Units, candidate)
		}
	}
	return nativeSourceRefuelArrivalOnKnownTiles(known, actor, unit, runtime, func(id string) bool { return visible[id] })
}

// Only locked execution may rule out undisclosed obstruction and interception.
func nativeSourceLockedRefuelArrival(state State, actor string, unit Unit, runtime *rules.RuntimeRules) (*nativeSourceRefuelOffer, error) {
	offer, err := nativeSourceRefuelArrivalOnKnownTiles(state, actor, unit, runtime, func(string) bool { return true })
	if offer == nil || err != nil {
		return nil, err
	}
	// MoveUnits calls CheckActiveDefenders before its post-move orders and
	// stops if the army dies. That callback is not joined. Conservatively
	// veto any unused hostile defender with possible range rather than
	// assume source range, cargo, or defender-to-aircraft visibility results.
	for _, defender := range state.Units {
		if defender.OwnerID == actor || defender.UsedActiveDefense || !playersAtWar(state, defender.OwnerID, actor) {
			continue
		}
		definition, known := runtime.Unit(defender.TypeID)
		if !known || definition.ActiveDefenseRange > 0 || defender.ActiveDefenseRange > 0 {
			return nil, nil
		}
	}
	return offer, nil
}

// Only one owned facility, an unoccupied destination, and one fully paid
// edge. The ordinary move refills only when the fuel debit would exhaust fuel.
func nativeSourceRefuelArrivalOnKnownTiles(state State, actor string, unit Unit, runtime *rules.RuntimeRules, tileKnown func(string) bool) (*nativeSourceRefuelOffer, error) {
	if !tileKnown(unit.TileID) || runtime.NativeNuclearAttack == nil || !hasEffect(unit.Effects, EffectNoFuelThenCrash) || unit.Fuel <= 0 || unit.Fuel >= unit.MaxFuel || unit.Fuel > int(runtime.NativeNuclearAttack.NonSpaceFuelCost) {
		return nil, nil
	}
	var cityID, airportID, destination string
	for _, city := range state.Cities {
		if city.TileID == unit.TileID { // RefuelAirplane returns immediately in a city.
			return nil, nil
		}
		if city.OwnerID == actor {
			if cityID != "" || !tileKnown(city.TileID) {
				return nil, nil
			}
			cityID, destination = city.ID, city.TileID
		}
	}
	for _, overlay := range state.Overlays {
		if overlay.OwnerID != actor || overlay.Kind != "improvement" || overlay.Remaining > 0 {
			continue
		}
		if !tileKnown(overlay.TileID) {
			if cityID != "" {
				return nil, nil // Cannot rule out a competing airfield without current terrain.
			}
			continue
		}
		ready, err := nativeAirportCanRefuel(overlay, EffectiveTerrain(state, overlay.TileID), runtime)
		if err != nil {
			return nil, err
		}
		if ready {
			// Join the sole-city path without running the city/carrier/airfield
			// distance comparison. Carrier absence is proven at MatchResources.
			if cityID != "" || airportID != "" {
				return nil, nil
			}
			airportID, destination = overlay.ID, overlay.TileID
		}
	}
	if destination == "" {
		return nil, nil
	}
	from, fromKnown := tileByID(state, unit.TileID)
	to, toKnown := tileByID(state, destination)
	if !fromKnown || !toKnown || from.ID == to.ID || !state.adjacent(from, to) || to.Ruin != nil || (to.OwnerID != "" && to.OwnerID != actor) {
		return nil, nil
	}
	if city, exists := cityByTile(state, to.ID); exists && (cityID == "" || city.ID != cityID || city.OwnerID != actor) {
		return nil, nil
	}
	for _, occupant := range state.Units {
		if occupant.TileID == to.ID {
			return nil, nil
		}
	}
	movers, domains := []*Unit{&unit}, movementDomains(state, unit)
	if !canEnterMovementTile(state, runtime, actor, movers, domains, to) || (!moversIgnoreZOC(movers) && inEnemyZOC(state, runtime, actor, to.ID, domains)) {
		return nil, nil
	}
	cost, known := terrainCost(state, runtime, to.ID)
	if !known {
		return nil, nil
	}
	current, err := CurrentUnitMovement(unit)
	if err != nil {
		return nil, err
	}
	step := UnitStepCost(runtime.Movement.RetailMovementVersion, unit.Domain, cost)
	if step <= 0 || current < float64(step) || unit.Fuel < step {
		return nil, nil
	}
	return &nativeSourceRefuelOffer{
		NativeSourceRefuelOpportunity: NativeSourceRefuelOpportunity{ArmyID: unit.ArmyID, UnitID: unit.ID, CityID: cityID},
		from:                          from.ID, to: to.ID, airportID: airportID, unitType: unit.TypeID,
		fuel: unit.Fuel, capacity: unit.MaxFuel, movementAfter: current - float64(step),
	}, nil
}
