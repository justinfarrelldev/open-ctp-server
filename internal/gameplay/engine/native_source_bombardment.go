package engine

import (
	"fmt"
	"math"
	"reflect"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// NativeSourceBombardOpportunity is observed policy data, not a scheduler task
// or permission to attack the canonical occupants of the tile.
type NativeSourceBombardOpportunity struct{ ArmyID, UnitID, TargetTileID string }

type nativeSourceBombardOffer struct {
	NativeSourceBombardOpportunity
	targetUnitID, targetOwner string
}

const nativeSourceBombardCommandPrefix = "native-bombard:"

func NativeSourceBombardCommandID(ref NativeSourceCallbackReference) string {
	return fmt.Sprintf("%s%s:%d:%d", nativeSourceBombardCommandPrefix, ref.NativeIdentityHash, ref.EventSerial, ref.FrameGeneration)
}

// Prefix only routes replay of the pure source prefix; it grants no authority.
func isNativeSourceBombardSubmission(command *Command) bool {
	return command != nil && command.AI != nil && command.Type == CommandBombard && command.IdempotencyKey == command.ID && strings.HasPrefix(command.ID, nativeSourceBombardCommandPrefix)
}

func (request NativeParticipantProgressRequest) NativeSourceBombardOpportunity() (*NativeSourceBombardOpportunity, error) {
	if request.origin == nil || request.SourceCallback == nil || request.SourceCallback.Callback != NativeSourceCallbackMatchResources {
		return nil, ErrNativeSourceFrameUnavailable
	}
	supplied := cloneNativeProgressRequest(request)
	supplied.origin = nil
	if !reflect.DeepEqual(supplied, request.origin.scope) {
		return nil, ErrNativeSourceFrameUnavailable
	}
	return OwnNativeSourceBombardOpportunity(request.origin.state, request.Cursor.PlayerID)
}

func OwnNativeSourceBombardOpportunity(state State, actor string) (*NativeSourceBombardOpportunity, error) {
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		return nil, err
	}
	ref, err := CurrentNativeSourceCallbackReference(state, actor, NativeSourceCallbackMatchResources)
	if err != nil {
		return nil, err
	}
	offer, _, err := nativeSourceBombardOfferAtCallback(state, ref, runtime)
	if offer == nil || err != nil {
		return nil, err
	}
	return &offer.NativeSourceBombardOpportunity, nil
}

// checked means the sole bombarding army's opportunity was evaluated. Only
// this closed case can fall through to EntrenchOrder with a bombarding army.
func nativeSourceBombardOfferAtCallback(state State, ref NativeSourceCallbackReference, runtime *rules.RuntimeRules) (offer *nativeSourceBombardOffer, checked bool, err error) {
	cycles, err := nativeSourceMatchingCycles(runtime)
	if err != nil {
		return nil, false, err
	}
	actor := ref.Actor
	if ref.EventKind != NativeSourceEventProcessMatches || ref.Callback != NativeSourceCallbackMatchResources || ref.EventActor != actor || ref.MatchCycle != cycles-1 || !nativeOpportunityExecutionWindow(state) || runtime.NativeUnitMovementVersion != NativeUnitMovementVersion || !nativeActionTracking(runtime) {
		return nil, false, nil
	}
	player, known := playerByIDValue(state, actor)
	h := state.NativeSourceTurn
	if !known || player.Controller != ControllerAI || player.NativeIndex == nil || h == nil || h.Scheduler == nil {
		return nil, false, nil
	}
	slot := h.Scheduler.Slots[*player.NativeIndex]
	if slot.Work == nil || slot.Work.Matching != nil || slot.Work.CommittedAgents != 0 || len(slot.Work.Matches) != 0 || len(slot.NewGoals) != 0 {
		return nil, false, nil
	}
	for _, goal := range slot.Goals {
		if !nativeSourceUnrankedGoal(goal) {
			return nil, false, nil
		}
	}
	armyIDs, err := SourceActorArmyRoster(state, actor)
	if err != nil {
		return nil, false, err
	}
	unitIDs, err := SourceActorUnitRoster(state, actor)
	if err != nil {
		return nil, false, err
	}
	if len(armyIDs) != 1 || len(unitIDs) != 1 {
		return nil, false, nil
	}
	army, known := armyByID(&state, armyIDs[0])
	unit, alive := unitByID(state, unitIDs[0])
	if !known || !alive || unit.OwnerID != actor || !nativeSingletonMember(*unit, army) || !nativeArmyOrdersKnownEmpty(*army) || army.NativeBegin == nil || army.NativeBegin.Pirating || army.NativeBegin.InSpace || army.NativeBegin.ExecutedThisTurn {
		return nil, false, nil
	}
	sortie := nativeSourceAirSortieReady(*unit, runtime)
	if unit.Asleep || unit.InSpace || unit.TransportID != "" || unit.CargoCapacity != 0 || unitCurrentHealth(*unit) <= 0 || (!sortie && (unit.Fuel != 0 || unit.MaxFuel != 0 || unit.Domain != DomainLand && unit.Domain != DomainSea)) {
		return nil, false, nil
	}
	for _, order := range state.MovementOrders {
		if order.PlayerID == actor && (order.UnitID == unit.ID || containsString(order.UnitIDs, unit.ID)) {
			return nil, false, nil
		}
	}
	d, known := runtime.Unit(unit.TypeID)
	if !known || d.OriginalClass == nil || !d.OriginalClass.CanBombard || d.OriginalClass.Nuclear || d.TransportCapacity != 0 || d.NativeBegin == nil || (!sortie && (d.MaxFuel != 0 || d.NativeBegin.NoFuelThenCrash)) || (sortie && (!d.NativeBegin.NoFuelThenCrash || !hasEffect(unit.Effects, EffectNoFuelThenCrash))) || hasEffect(unit.Effects, EffectSingleUse) || !bombarderHasCanBombardMetadata(*unit) || unit.Ranged <= 0 || unit.BombRounds < 1 || unit.BombardRange < 1 {
		return nil, false, nil
	}
	// BombRounds belongs to the unit record: it limits rolls per order, not
	// an ammunition inventory. Ability to repeat is retained turn history.
	if unit.FirstMove == nil || unit.ActionState == nil || validateUnitActionState(unit.ActionState) != nil || unit.ActionState.UsedSpecial == nil || unit.ActionState.Fought == nil || runtime.Constants.SpecialActionMoveCost <= 0 {
		return nil, false, nil
	}
	if _, err := CurrentUnitMovement(*unit); err != nil {
		return nil, false, err
	}
	if !nativeSourceScriptsExcludeEvent(runtime, "BombardOrder") {
		return nil, false, nil
	}
	if !nativeSourceBombardActionReady(*unit, runtime) {
		return nil, true, nil
	}
	return nativeSourceObservedBombardment(state, *unit), true, nil
}

// Aircraft bombard only with more than one fuel debit in reserve. The ordinary
// bombard body spends the action; it is not a movement edge or a free refuel.
func nativeSourceAirSortieReady(u Unit, r *rules.RuntimeRules) bool {
	return u.Domain == DomainAir && u.MaxFuel >= u.Fuel && r.NativeNuclearAttack != nil && r.NativeNuclearAttack.NonSpaceFuelCost > 0 && float64(u.Fuel) > r.NativeNuclearAttack.NonSpaceFuelCost
}

func nativeSourceBombardActionReady(unit Unit, runtime *rules.RuntimeRules) bool {
	if unit.FirstMove == nil || unit.ActionState == nil || unit.ActionState.UsedSpecial == nil || *unit.ActionState.UsedSpecial || unit.ActionState.Fought == nil || *unit.ActionState.Fought {
		return false
	}
	movement, err := CurrentUnitMovement(unit)
	return err == nil && (*unit.FirstMove || movement >= float64(runtime.Constants.SpecialActionMoveCost))
}

// The supported field branch uses current map sight and unit detection, not
// saved fog, shared-map positions or the original's hidden-city scan. Ties
// use tile IDs; a canonical obstruction can only veto the locked body.
func nativeSourceObservedBombardment(state State, unit Unit) *nativeSourceBombardOffer {
	origin, known := tileByID(state, unit.TileID)
	if !known {
		return nil
	}
	actor := unit.OwnerID
	visible := MovementSight(state, actor, false)
	state.NativeMapIntelligence = nil
	adjacent := make(map[string]bool)
	for _, tile := range state.Tiles {
		if visible[tile.ID] && state.adjacent(origin, tile) {
			adjacent[tile.ID] = true
		}
	}
	observed := make(map[string][]Unit)
	for _, target := range state.Units {
		if adjacent[target.TileID] && MovementUnitVisible(state, actor, visible, target) {
			observed[target.TileID] = append(observed[target.TileID], target)
		}
	}
	var best *nativeSourceBombardOffer
	cityTiles := make(map[string]bool)
	for _, city := range state.Cities {
		if adjacent[city.TileID] {
			cityTiles[city.TileID] = true
		}
	}
	for id, targets := range observed {
		if cityTiles[id] || len(targets) != 1 || (best != nil && id >= best.TargetTileID) {
			continue
		}
		target := targets[0]
		if target.OwnerID != actor && target.TransportID == "" && !target.InSpace && playersAtWar(state, actor, target.OwnerID) && attackerCanBombardTarget(unit, target) {
			best = &nativeSourceBombardOffer{NativeSourceBombardOpportunity: NativeSourceBombardOpportunity{ArmyID: unit.ArmyID, UnitID: unit.ID, TargetTileID: id}, targetOwner: target.OwnerID, targetUnitID: target.ID}
		}
	}
	return best
}

// The ordinary body is tile-targeted. Do not let an unseen occupant change the
// chosen entity, cause collateral damage, or switch a city shot to a unit shot.
// Unjoined counterfire/interception and possible deaths veto before any roll.
func (offer nativeSourceBombardOffer) requireLockedTarget(state State, unit Unit, runtime *rules.RuntimeRules) error {
	origin, originKnown := tileByID(state, unit.TileID)
	tile, tileKnown := tileByID(state, offer.TargetTileID)
	if !originKnown || !tileKnown || !state.adjacent(origin, tile) || !playersAtWar(state, unit.OwnerID, offer.targetOwner) || !nativeSourceBombardActionReady(unit, runtime) {
		return ErrNativeSourceFrameUnavailable
	}
	var target *Unit
	for i := range state.Units {
		u := &state.Units[i]
		if u.TileID != tile.ID {
			continue
		}
		if offer.targetUnitID == "" || u.ID != offer.targetUnitID || target != nil || u.OwnerID != offer.targetOwner || u.InSpace || u.TransportID != "" || u.CargoCapacity != 0 || unitCurrentHealth(*u) <= 0 || !attackerCanBombardTarget(unit, *u) {
			return ErrNativeSourceFrameUnavailable
		}
		target = u
	}
	_, hasCity := cityByTile(state, tile.ID)
	if target == nil || hasCity || hasEffect(target.Effects, EffectCanCounterBombard) || len(activeDefenseInterceptors(state, unit.OwnerID, offer.targetOwner, unit, origin)) != 0 {
		return ErrNativeSourceFrameUnavailable
	}
	for _, u := range state.Units {
		if u.TransportID == target.ID {
			return ErrNativeSourceFrameUnavailable
		}
	}
	damage := combatDamage(unit, *target)
	if unit.BombRounds < 1 || damage < 1 || damage > math.MaxInt/unit.BombRounds {
		return ErrNativeSourceFrameUnavailable
	}
	worst := *target // Reuse the ordinary damage authority on a detached copy.
	if err := applyOrdinaryCombatDamage(state, &worst, damage*unit.BombRounds, runtime, false); err != nil || unitCurrentHealth(worst) < 1 {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}
