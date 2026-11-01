package engine

import (
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"math"
)

// This typed OWN observation never masquerades as an Army/spatial unit.
type NativeTraderFact struct {
	UnitID          string              `json:"unit_id"`
	PositionTileID  *string             `json:"position_tile_id,omitempty"`
	TypeID          string              `json:"type_id"`
	TransportPoints int32               `json:"transport_points"`
	Health          *NativeUnitHealth   `json:"health"`
	Movement        *NativeUnitMovement `json:"movement"`
}
type NativeTraderObservation struct {
	Version string            `json:"version"`
	Before  *NativeTraderFact `json:"before,omitempty"`
	After   *NativeTraderFact `json:"after,omitempty"`
}

func nativeTraderFact(unit Unit, runtime *rules.RuntimeRules) (NativeTraderFact, error) {
	definition, known := runtime.Unit(unit.TypeID)
	if !known || definition.NativeMovement == nil || definition.NativeMovement.Maximum < 0 || definition.NativeMovement.Maximum > math.MaxInt32 {
		return NativeTraderFact{}, ErrNativeUnitMovementUnavailable
	}
	var position *string
	if unit.NativeTraderPosition != nil {
		value := unit.NativeTraderPosition.TileID
		position = &value
	}
	return NativeTraderFact{UnitID: unit.ID, PositionTileID: position, TypeID: unit.TypeID, TransportPoints: int32(definition.NativeMovement.Maximum), Health: cloneNativeUnitHealth(unit.NativeHealth), Movement: cloneNativeUnitMovement(unit.NativeMovement)}, nil
}
func cloneNativeTraderFact(p *NativeTraderFact) *NativeTraderFact {
	if p == nil {
		return nil
	}
	next := *p
	if p.PositionTileID != nil {
		position := *p.PositionTileID
		next.PositionTileID = &position
	}
	next.Health = cloneNativeUnitHealth(p.Health)
	next.Movement = cloneNativeUnitMovement(p.Movement)
	return &next
}
func cloneNativeTraderObservation(p *NativeTraderObservation) *NativeTraderObservation {
	if p == nil {
		return nil
	}
	next := *p
	next.Before = cloneNativeTraderFact(p.Before)
	next.After = cloneNativeTraderFact(p.After)
	return &next
}
func validateNativeTraderObservation(p *NativeTraderObservation, kind string) error {
	if p == nil || p.Version != rules.NativeTradeRoutesVersion {
		return fmt.Errorf("invalid typed source trader observation")
	}
	switch kind {
	case "trader-created":
		if p.Before != nil || p.After == nil {
			return fmt.Errorf("invalid source trader arrival")
		}
	case "trader-removed":
		if p.Before == nil || p.After != nil {
			return fmt.Errorf("invalid source trader departure")
		}
	default:
		return fmt.Errorf("unsupported source trader lifecycle")
	}
	for _, fact := range []*NativeTraderFact{p.Before, p.After} {
		if fact != nil && (!physicalBodyToken(fact.UnitID) || !physicalBodyToken(fact.TypeID) || fact.PositionTileID != nil && !physicalBodyToken(*fact.PositionTileID) || fact.TransportPoints < 0 || !validNativeUnitHealth(fact.Health) || !validNativeUnitMovement(fact.Movement)) {
			return fmt.Errorf("invalid actual source trader fact")
		}
	}
	return nil
}
func recordNativeTraderLifecycle(state *State, actor, kind string, before, after *Unit, runtime *rules.RuntimeRules) error {
	cursor := nativeLifecycleActor(state.NativeLifecycleJournal, actor)
	if cursor == nil {
		return nil
	}
	if cursor.LastMutation == math.MaxUint64 {
		return fmt.Errorf("source trader lifecycle frontier exhausted")
	}
	trader := &NativeTraderObservation{Version: rules.NativeTradeRoutesVersion}
	if before != nil {
		fact, err := nativeTraderFact(*before, runtime)
		if err != nil {
			return err
		}
		trader.Before = &fact
	}
	if after != nil {
		fact, err := nativeTraderFact(*after, runtime)
		if err != nil {
			return err
		}
		trader.After = &fact
	}
	fact := NativeLifecycleObservation{Turn: state.Phase.Turn, PlayerID: actor, NativeIdentityHash: cursor.Baseline.NativeIdentityHash, Mutation: cursor.LastMutation + 1, Kind: kind, Trader: trader, OwnBefore: []AIPhysicalUnitFact{}, OwnAfter: []AIPhysicalUnitFact{}, ArmiesBefore: []AIPhysicalArmyFact{}, ArmiesAfter: []AIPhysicalArmyFact{}}
	if err := ValidateNativeLifecycleObservation(fact, actor, state.Phase.Turn); err != nil {
		return err
	}
	if state.AIObservationTrace == nil {
		state.AIObservationTrace = &aiObservationTrace{}
	}
	fact.Ordinal = len(state.AIObservationTrace.lifecycle)
	state.AIObservationTrace.lifecycle = append(state.AIObservationTrace.lifecycle, fact)
	cursor.LastMutation = fact.Mutation
	return nil
}

// NativeTraderUnitAppended is actual Player::CreateUnit's early trader branch.
// It shares ONE UnitPool/HP/MP/live flags but never InsertUnitReference/Support,
// cell/cargo/army insertion, singleton creation or a fake movement callback.
func NativeTraderUnitAppended(state *State, id, positionTileID string) error {
	if state == nil || state.NativeSourcePreflight {
		return ErrNativeEconomyUnavailable
	}
	runtime, err := runtimeRulesForState(*state)
	if err != nil {
		return err
	}
	if err := nativeTradeHeader(*state, runtime); err != nil {
		return err
	}
	unit, known := unitByID(*state, id)
	if !known || unit.NativeTraderPosition != nil || unit.TileID != "" || unit.TransportID != "" || unit.ArmyID != "" || unit.InSpace || unit.CargoCapacity != 0 {
		return fmt.Errorf("source trader birth requires actual new pool object")
	}
	n, known := nativeTraderActor(state.NativeTradeRoutes, unit.OwnerID)
	if !known || containsString(state.NativeTradeRoutes.Actors[n].UnitIDs, id) {
		return fmt.Errorf("source trader actor birth/reference missing or duplicate")
	}
	if _, known := tileByID(*state, positionTileID); !known {
		return fmt.Errorf("trader requires actual source constructor position")
	}
	definition, known := runtime.Unit(unit.TypeID)
	if !known || !runtimeUnitDefinitionHasEffect(definition, EffectIsTrader) {
		return fmt.Errorf("trader birth requires actual source trader record")
	}
	if n, known := physicalActorRow(state.NativePhysicalOrder, unit.OwnerID); !known || containsString(state.NativePhysicalOrder.Actors[n].UnitIDs, id) {
		return fmt.Errorf("trader birth cannot replace ordinary ActorUNIT membership")
	}
	count := 0
	for _, candidate := range state.Units {
		if candidate.ID == id {
			count++
		}
	}
	if count != 1 {
		return fmt.Errorf("trader birth requires one new actual UnitPool object")
	}
	unit.NativeTraderPosition = &NativeTraderPosition{Version: NativeTraderPositionVersion, TileID: positionTileID}
	if err := initializeNativeUnitTransitAtAppend(state, unit); err != nil {
		return err
	}
	if err := initializeNativeUnitHealthAtBirth(state, unit); err != nil {
		return err
	}
	if err := initializeNativeUnitMovementAtBirth(state, unit); err != nil {
		return err
	}
	fact, err := nativeTraderFact(*unit, runtime)
	if err != nil {
		return err
	}
	nation := nationForID(state, nationForPlayer(*state, unit.OwnerID))
	if nation == nil || nation.TradeTransportPoints > math.MaxInt32-int(fact.TransportPoints) {
		return fmt.Errorf("source trader transport capacity overflow")
	}
	state.NativeTradeRoutes.Actors[n].UnitIDs = append(state.NativeTradeRoutes.Actors[n].UnitIDs, id)
	nation.TradeTransportPoints += int(fact.TransportPoints)
	return recordNativeTraderLifecycle(state, unit.OwnerID, "trader-created", nil, unit, runtime)
}

type nativeTraderDeparture struct {
	state    *State
	unit     Unit
	finished bool
}

func nativeTraderUnitDeparting(state *State, id string, runtime *rules.RuntimeRules) (*nativeTraderDeparture, error) {
	unit, known := unitByID(*state, id)
	if !known || !nativeTraderPresent(*state, id) {
		return nil, ErrNativeEconomyUnavailable
	}
	n, known := nativeTraderActor(state.NativeTradeRoutes, unit.OwnerID)
	if !known || !containsString(state.NativeTradeRoutes.Actors[n].UnitIDs, id) {
		return nil, fmt.Errorf("source trader owner reference absent")
	}
	fact, err := nativeTraderFact(*unit, runtime)
	if err != nil {
		return nil, err
	}
	nation := nationForID(state, nationForPlayer(*state, unit.OwnerID))
	if nation == nil || nation.TradeTransportPoints < int(fact.TransportPoints) {
		return nil, fmt.Errorf("source trader capacity removal underflow")
	}
	if err := invalidateNativePhysicalQueue(state, *unit, nil); err != nil {
		return nil, err
	}
	recordAIPhysicalRemoval(state, *unit)
	departure := &nativeTraderDeparture{state: state, unit: *unit}
	state.NativeTradeRoutes.Actors[n].UnitIDs = physicalStableDelete(state.NativeTradeRoutes.Actors[n].UnitIDs, id)
	nation.TradeTransportPoints -= int(fact.TransportPoints)
	if err := recordNativeTraderLifecycle(state, unit.OwnerID, "trader-removed", unit, nil, runtime); err != nil {
		return nil, err
	}
	return departure, nil
}
func nativeTraderUnitDepartureFinished(state *State, departure *nativeTraderDeparture) error {
	if departure == nil || departure.state != state || departure.finished {
		return fmt.Errorf("missing/reused/cross-trial trader departure")
	}
	unit, known := unitByID(*state, departure.unit.ID)
	if !known || unit.TypeID != departure.unit.TypeID || unit.OwnerID != departure.unit.OwnerID || unit.NativeTraderPosition != departure.unit.NativeTraderPosition {
		return fmt.Errorf("actual trader departure reference changed")
	}
	n, known := nativeTraderActor(state.NativeTradeRoutes, unit.OwnerID)
	if !known || containsString(state.NativeTradeRoutes.Actors[n].UnitIDs, unit.ID) {
		return fmt.Errorf("source trader references not departed")
	}
	departure.finished = true
	return nil
}
func OwnNativeTraders(state State, actor string) ([]NativeTraderFact, error) {
	ids, err := SourceActorTraderRoster(state, actor)
	if err != nil {
		return nil, err
	}
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		return nil, err
	}
	out := make([]NativeTraderFact, 0, len(ids))
	for _, id := range ids {
		unit, known := unitByID(state, id)
		if !known {
			return nil, ErrNativeEconomyUnavailable
		}
		fact, err := nativeTraderFact(*unit, runtime)
		if err != nil {
			return nil, err
		}
		out = append(out, fact)
	}
	return out, nil
}
