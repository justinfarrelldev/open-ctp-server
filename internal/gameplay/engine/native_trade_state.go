package engine

import (
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"math"
	"sort"
)

const NativeTraderPositionVersion = "ctp2-source-trader-position-v1"

// UnitData::m_pos for a genuine trader pool object is NOT Cell membership.
// Nil is unknown, never permission to create/migrate a trader registration.
type NativeTraderPosition struct {
	Version string `json:"version"`
	TileID  string `json:"tile_id"`
}

func (p *NativeTraderPosition) UnmarshalJSON(raw []byte) error {
	type plain NativeTraderPosition
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	*p = NativeTraderPosition(next)
	return nil
}
func cloneNativeTraderPosition(p *NativeTraderPosition) *NativeTraderPosition {
	if p == nil {
		return nil
	}
	next := *p
	return &next
}

type NativeActorTraderRoster struct {
	PlayerID            string   `json:"player_id"`
	UnitIDs             []string `json:"unit_ids"`
	UsedTransportPoints int32    `json:"used_transport_points"`
}
type NativeCityTradeRoster struct {
	CityID              string   `json:"city_id"`
	SourceRouteIDs      []string `json:"source_route_ids"`
	DestinationRouteIDs []string `json:"destination_route_ids"`
}

// Cell objects, city lists and route geometry are DISTINCT source authorities.
// Record keys sort, but every actual ID list preserves append/stable deletion.
type NativeTradeRouteState struct {
	// Bounded captured actual-event suffix, NOT complete earlier trade history
	// and NEVER event execution authority. Old missing observations stay absent.
	EventOutcomes     []NativeTradeEventOutcome  `json:"event_outcomes,omitempty"`
	Lifecycle         *NativeTradeLifecycleState `json:"lifecycle,omitempty"`
	Version           string                     `json:"version"`
	RulesHash         string                     `json:"rules_hash"`
	CatalogHash       string                     `json:"catalog_hash"`
	NextRouteSequence uint64                     `json:"next_route_sequence"`
	Actors            []NativeActorTraderRoster  `json:"actors"`
	Cities            []NativeCityTradeRoster    `json:"cities"`
}

func (p *NativeTradeRouteState) UnmarshalJSON(raw []byte) error {
	type plain NativeTradeRouteState
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	*p = NativeTradeRouteState(next)
	return nil
}
func cloneNativeTradeState(p *NativeTradeRouteState) *NativeTradeRouteState {
	if p == nil {
		return nil
	}
	next := *p
	if p.EventOutcomes != nil {
		next.EventOutcomes = append([]NativeTradeEventOutcome{}, p.EventOutcomes...)
	}
	if p.Lifecycle != nil {
		lifecycle := *p.Lifecycle
		lifecycle.RouteIDs = append([]string{}, p.Lifecycle.RouteIDs...)
		next.Lifecycle = &lifecycle
	}
	next.Actors = append([]NativeActorTraderRoster{}, p.Actors...)
	for n := range next.Actors {
		next.Actors[n].UnitIDs = append([]string{}, p.Actors[n].UnitIDs...)
	}
	next.Cities = append([]NativeCityTradeRoster{}, p.Cities...)
	for n := range next.Cities {
		next.Cities[n].SourceRouteIDs = append([]string{}, p.Cities[n].SourceRouteIDs...)
		next.Cities[n].DestinationRouteIDs = append([]string{}, p.Cities[n].DestinationRouteIDs...)
	}

	return &next
}
func nativeTradeEnabled(runtime *rules.RuntimeRules) bool {
	return runtime != nil && runtime.NativeTradeRoutes != nil
}

// Derived once for an owned batch; the actual ordered Player trader arrays
// remain sole class authority. No DB flag, freight balance or position token.
func nativeTraderMembership(state State) (map[string]string, error) {
	out := map[string]string{}
	if state.NativeTradeRoutes == nil {
		return out, nil
	}
	for _, row := range state.NativeTradeRoutes.Actors {
		for _, id := range row.UnitIDs {
			if _, duplicate := out[id]; duplicate {
				return nil, fmt.Errorf("duplicate actual trader reference")
			}
			out[id] = row.PlayerID
		}
	}
	return out, nil
}
func nativeTraderPresent(state State, id string) bool {
	if state.NativeTradeRoutes == nil {
		return false
	}
	for _, row := range state.NativeTradeRoutes.Actors {
		if containsString(row.UnitIDs, id) {
			return true
		}
	}
	return false
}
func nativeTraderActor(p *NativeTradeRouteState, actor string) (int, bool) {
	if p == nil {
		return 0, false
	}
	n := sort.Search(len(p.Actors), func(n int) bool { return p.Actors[n].PlayerID >= actor })
	return n, n < len(p.Actors) && p.Actors[n].PlayerID == actor
}
func nativeTradeCity(p *NativeTradeRouteState, id string) (int, bool) {
	if p == nil {
		return 0, false
	}
	n := sort.Search(len(p.Cities), func(n int) bool { return p.Cities[n].CityID >= id })
	return n, n < len(p.Cities) && p.Cities[n].CityID == id
}
func nativeTradeHeader(state State, runtime *rules.RuntimeRules) error {
	p := state.NativeTradeRoutes
	if !nativeTradeEnabled(runtime) || p == nil || p.Version != rules.NativeTradeRoutesVersion || p.RulesHash != state.Rules.ContentHash || state.AIControl == nil || p.CatalogHash != state.AIControl.CatalogHash || p.Actors == nil || p.Cities == nil || p.NextRouteSequence == 0 {
		return ErrNativeEconomyUnavailable
	}
	if nativeRouteLifecycleSelected(runtime) && (p.Lifecycle == nil || p.Lifecycle.Version != rules.NativeTradeLifecycleVersion || p.Lifecycle.RouteIDs == nil) {
		return ErrNativeEconomyUnavailable
	}
	return nil
}
func prepareFreshNativeTradeState(state State, runtime *rules.RuntimeRules) (*NativeTradeRouteState, error) {
	if !nativeTradeEnabled(runtime) {
		return nil, nil
	}
	if state.NativeTradeRoutes != nil || state.Revision != 0 || state.EventSequence != 0 || state.Phase.Turn != 1 || len(state.Units) != 0 || len(state.Cities) != 0 || len(state.TradeRoutes) != 0 || state.AIControl == nil {
		return nil, fmt.Errorf("native trade world requires genuine empty construction")
	}
	p := &NativeTradeRouteState{Version: rules.NativeTradeRoutesVersion, RulesHash: state.Rules.ContentHash, CatalogHash: state.AIControl.CatalogHash, NextRouteSequence: 1, Actors: []NativeActorTraderRoster{}, Cities: []NativeCityTradeRoster{}}

	if nativeRouteLifecycleSelected(runtime) {
		p.Lifecycle = &NativeTradeLifecycleState{Version: rules.NativeTradeLifecycleVersion, RouteIDs: []string{}}
	}
	for _, player := range state.Players {
		nation := nationForID(&state, player.NationID)
		if nation == nil || nation.TradeTransportPoints != 0 {
			return nil, fmt.Errorf("native trader constructor cannot hydrate freight points")
		}
		p.Actors = append(p.Actors, NativeActorTraderRoster{PlayerID: player.ID, UnitIDs: []string{}})
	}
	sort.Slice(p.Actors, func(i, j int) bool { return p.Actors[i].PlayerID < p.Actors[j].PlayerID })
	return p, nil
}
func appendNativeTraderActorAtBirth(state *State, actor string) error {
	p := state.NativeTradeRoutes
	if p == nil {
		return nil
	}
	if _, known := nativeTraderActor(p, actor); known {
		if state.Revision == 0 && state.EventSequence == 0 && state.Phase.Turn == 1 {
			return nil
		}
		return fmt.Errorf("source trader actor born twice")
	}
	nation := nationForID(state, nationForPlayer(*state, actor))
	if nation == nil || nation.NativeEconomy == nil || nation.NativeEconomy.CreatedTurn != state.Phase.Turn || nation.NativeEconomy.Turn != state.Phase.Turn || nation.NativeEconomy.Evaluated || nation.TradeTransportPoints != 0 {
		return fmt.Errorf("source trader actor requires actual fresh nation")
	}
	p.Actors = append(p.Actors, NativeActorTraderRoster{PlayerID: actor, UnitIDs: []string{}})
	sort.Slice(p.Actors, func(i, j int) bool { return p.Actors[i].PlayerID < p.Actors[j].PlayerID })
	return nil
}
func validateNativeTradePool(state State, runtime *rules.RuntimeRules) error {
	if !nativeTradeEnabled(runtime) {
		if state.NativeTradeRoutes != nil {
			return fmt.Errorf("unselected source trade state")
		}
		for _, unit := range state.Units {
			if unit.NativeTraderPosition != nil {
				return fmt.Errorf("unselected source trader position")
			}
		}
		return nil
	}
	if state.NativeTradeRoutes == nil {
		if len(state.Units) == 0 {
			return nil
		}
		return ErrNativeEconomyUnavailable
	}
	if err := nativeTradeHeader(state, runtime); err != nil {
		return err
	}
	p := state.NativeTradeRoutes
	units := map[string]Unit{}
	for _, unit := range state.Units {
		if _, duplicate := units[unit.ID]; duplicate {
			return fmt.Errorf("duplicate actual UnitPool object")
		}
		units[unit.ID] = unit
	}
	traders, err := nativeTraderMembership(state)
	if err != nil {
		return err
	}
	ordinary := map[string]string{}
	if state.NativePhysicalOrder == nil {
		return ErrNativePhysicalOrderUnknown
	}
	for _, row := range state.NativePhysicalOrder.Actors {
		for _, id := range row.UnitIDs {
			if _, duplicate := ordinary[id]; duplicate {
				return fmt.Errorf("duplicate actual ActorUNIT reference")
			}
			ordinary[id] = row.PlayerID
		}
	}
	actors := map[string]bool{}
	last := ""
	for _, row := range p.Actors {
		player, known := playerByIDValue(state, row.PlayerID)
		if !known || row.PlayerID <= last || row.UnitIDs == nil || row.UsedTransportPoints < 0 {
			return fmt.Errorf("invalid source trader actor record")
		}
		actors[row.PlayerID] = true
		last = row.PlayerID
		points := int64(0)
		for _, id := range row.UnitIDs {
			unit, known := units[id]
			if !known || unit.OwnerID != row.PlayerID || ordinary[id] != "" || unit.TileID != "" || unit.ArmyID != "" || unit.TransportID != "" || unit.InSpace || unit.CargoCapacity != 0 {
				return fmt.Errorf("actual trader pool partition/placement mismatch")
			}
			definition, known := runtime.Unit(unit.TypeID)
			if !known || !runtimeUnitDefinitionHasEffect(definition, EffectIsTrader) || definition.NativeMovement == nil {
				return fmt.Errorf("actual trader reference has invalid static record")
			}
			points += int64(definition.NativeMovement.Maximum)
			if points > math.MaxInt32 {
				return fmt.Errorf("source trader capacity overflow")
			}
		}
		nation := nationForID(&state, player.NationID)
		if nation == nil || points != int64(nation.TradeTransportPoints) {
			return fmt.Errorf("actual trader pool and sole capacity diverged")
		}
	}
	for _, player := range state.Players {
		if !actors[player.ID] {
			return fmt.Errorf("source trader actor construction missing")
		}
	}
	for _, unit := range state.Units {
		traderOwner, isTrader := traders[unit.ID]
		ordinaryOwner, isOrdinary := ordinary[unit.ID]
		if isTrader == isOrdinary || isTrader && traderOwner != unit.OwnerID || isOrdinary && ordinaryOwner != unit.OwnerID {
			return fmt.Errorf("UnitPool partition must be ActorUNIT XOR actual TraderIDs")
		}
		position := unit.NativeTraderPosition
		if position != nil {
			if !isTrader || position.Version != NativeTraderPositionVersion {
				return fmt.Errorf("source trader position class/version mismatch")
			}
			if _, known := tileByID(state, position.TileID); !known {
				return fmt.Errorf("invalid raw trader constructor position")
			}
		}
	}
	return nil
}
func SourceActorTraderRoster(state State, actor string) ([]string, error) {
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		return nil, err
	}
	if state.NativeSourcePreflight {
		return nil, ErrNativeSourceFrameUnavailable
	}
	if err := nativeTradeHeader(state, runtime); err != nil {
		return nil, err
	}
	if err := validateNativeTradePool(state, runtime); err != nil {
		return nil, err
	}
	n, known := nativeTraderActor(state.NativeTradeRoutes, actor)
	if !known {
		return nil, ErrNativeEconomyUnavailable
	}
	return append([]string{}, state.NativeTradeRoutes.Actors[n].UnitIDs...), nil
}

func validateNativeTradePoolState(state State, admitted ...*rules.RuntimeRules) error {
	runtime, err := nativeValidationRuntime(state, admitted)
	if err != nil {
		return err
	}
	read := participantValidationRead{state: &state, runtime: runtime}
	return read.validateNativeTradePoolState()
}

func (read *participantValidationRead) validateNativeTradePoolState() error {
	state, runtime := *read.state, read.runtime
	if err := validateNativeTradePool(state, runtime); err != nil {
		return err
	}
	if state.NativeTradeRoutes == nil && len(state.Units) == 0 && len(state.Cities) == 0 {
		return nil
	}
	if err := validateNativeRouteLifecycle(state, runtime); err != nil {
		return err
	}
	return read.validateNativeTradeEventOutcomes()
}
