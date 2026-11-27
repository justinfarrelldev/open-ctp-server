package engine

import (
	"context"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// NativeNationEconomyState retains PlayHap's source doubles, never shared centis.
// Constructor-only zero history is explicit; nil is unknown, not zero.
type NativeNationEconomyState struct {
	PlayerDeath          *NativePlayerDeath               `json:"player_death,omitempty"`
	TurnFlags            *NativePlayerTurnFlags           `json:"turn_flags,omitempty"`
	GovernmentTransition *NativeGovernmentTransitionState `json:"government_transition,omitempty"`
	LegacyAgreements     *NativeLegacyAgreementRoster     `json:"legacy_agreements,omitempty"`
	TerrainWork          *NativeTerrainWorkPool           `json:"terrain_work,omitempty"`
	Gaia                 *NativeGaiaControllerState       `json:"gaia,omitempty"`
	CapitalIdentity      *NativePlayerCapitalState        `json:"capital_identity,omitempty"`
	SourceRevolt         *NativeSourceRevoltState         `json:"source_revolt,omitempty"`
	SourceSupport        *NativeSourceSupportState        `json:"source_support,omitempty"`
	SourceProduction     *NativeSourceProductionState     `json:"source_production,omitempty"`
	AllCities            *NativeAllCitiesState            `json:"all_cities,omitempty"`
	PlayerHappiness      *NativePlayerHappinessState      `json:"player_happiness,omitempty"`
	Knowledge            *NativeAdvanceKnowledgeHistory   `json:"knowledge,omitempty"`
	GoldStats            *NativeGoldStatsState            `json:"gold_stats,omitempty"`
	Readiness            *NativeReadinessState            `json:"readiness,omitempty"`
	Year                 *NativePlayerYear                `json:"year,omitempty"`
	Ecology              *NativePlayerEcology             `json:"ecology,omitempty"`
	Income               *NativePlayerIncome              `json:"income,omitempty"`
	CityOrder            *NativeOwnedCityOrder            `json:"city_order,omitempty"`
	Peace                *NativePlayerPeaceState          `json:"peace,omitempty"`
	Version              string                           `json:"version"`
	OwnerID              string                           `json:"owner_id"`
	NationID             string                           `json:"nation_id"`
	RulesHash            string                           `json:"rules_hash"`
	CreatedTurn          int                              `json:"created_turn"`
	Turn                 int                              `json:"turn"`
	RawOverseasDefeat    float64                          `json:"raw_overseas_defeat"`
	RawHomeDefeat        float64                          `json:"raw_home_defeat"`
	Evaluated            bool                             `json:"evaluated"`
}

func (p *NativeNationEconomyState) UnmarshalJSON(raw []byte) error {
	type plain NativeNationEconomyState
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	*p = NativeNationEconomyState(next)
	return nil
}
func cloneNativeNationEconomy(p *NativeNationEconomyState) *NativeNationEconomyState {
	if p == nil {
		return nil
	}
	next := *p
	if p.PlayerDeath != nil {
		death := *p.PlayerDeath
		death.Removed = copyMapValue(death.Removed)
		next.PlayerDeath = &death
	}
	next.TurnFlags = cloneNativePlayerTurnFlags(p.TurnFlags)
	next.Gaia = copyMapValue(p.Gaia)
	next.TerrainWork = copyMapValue(p.TerrainWork)
	next.LegacyAgreements = cloneNativeLegacyAgreementRoster(p.LegacyAgreements)
	next.GovernmentTransition = cloneNativeGovernmentTransition(p.GovernmentTransition)
	next.CapitalIdentity = copyMapValue(p.CapitalIdentity)
	next.AllCities = copyMapValue(p.AllCities)
	next.SourceProduction = copyMapValue(p.SourceProduction)
	next.SourceSupport = copyMapValue(p.SourceSupport)
	next.SourceRevolt = copyMapValue(p.SourceRevolt)
	if p.PlayerHappiness != nil {
		h := *p.PlayerHappiness
		if h.LastTick != nil {
			ref := *h.LastTick
			h.LastTick = &ref
		}
		next.PlayerHappiness = &h
	}
	next.Knowledge = cloneNativeAdvanceKnowledge(p.Knowledge)
	next.GoldStats = cloneNativeGoldStats(p.GoldStats)
	next.Readiness = cloneNativeReadiness(p.Readiness)
	if p.Year != nil {
		year := *p.Year
		next.Year = &year
	}
	next.Ecology = cloneNativePlayerEcology(p.Ecology)
	if p.Income != nil {
		income := *p.Income
		income.CityIDs = append([]string{}, p.Income.CityIDs...)
		next.Income = &income
	}
	if p.CityOrder != nil {
		order := *p.CityOrder
		order.IDs = append([]string{}, p.CityOrder.IDs...)
		next.CityOrder = &order
	}
	if p.Peace != nil {
		peace := *p.Peace
		next.Peace = &peace
	}
	return &next
}

// InitializeNativeEconomyPlayer is ONLY a real fresh-player construction hook,
// including actual late neutral creation. Parent must call immediately after
// creating player+Nation, before cities/ordinary callbacks. It is not a loader,
// founding hook, or migration: no existing nil history is inferred from world
// age, current city census, legacy rounded values, or absence of casualties.
// PlayHap.cpp PlayerHappiness constructor initializes both raw doubles to0.
func InitializeNativeEconomyPlayer(state *State, actor string) error {
	if state == nil {
		return fmt.Errorf("native player constructor requires state")
	}
	runtime, err := runtimeRulesForState(*state)
	if err != nil {
		return err
	}
	if runtime == nil || runtime.NativeEconomy == nil || runtime.NativeEconomy.Version != rules.NativeEconomyVersionV2 {
		return nil
	}
	player, known := playerByIDValue(*state, actor)
	if !known {
		return fmt.Errorf("native player constructor requires actual player")
	}
	nation := nationForID(state, player.NationID)
	if nation == nil || nation.NativeEconomy != nil {
		return fmt.Errorf("native player constructor requires fresh nation")
	}
	for _, other := range state.Players {
		if other.ID != actor && other.NationID == player.NationID {
			return fmt.Errorf("native player cannot share nation history")
		}
	}
	for _, city := range state.Cities {
		if city.OwnerID == actor {
			return fmt.Errorf("native player constructor cannot backfill existing cities")
		}
	}
	if nation.PeaceMovement != nil && *nation.PeaceMovement != (PeaceMovementState{}) {
		return fmt.Errorf("native player constructor cannot reconstruct prior casualties/history")
	}
	nation.NativeEconomy = &NativeNationEconomyState{Version: rules.NativeEconomyVersionV2, OwnerID: actor, NationID: nation.ID, RulesHash: state.Rules.ContentHash, CreatedTurn: state.Phase.Turn, Turn: state.Phase.Turn}
	if runtime.NativeEconomy.PlayerHappiness != nil {
		// Player.cpp442/443, only actual birth; missing old history stays unknown.
		nation.NativeEconomy.PlayerHappiness = &NativePlayerHappinessState{Version: rules.NativePlayerHappinessVersion}
	}
	if nativeTradeEnabled(runtime) {
		if err := appendNativeTraderActorAtBirth(state, actor); err != nil {
			return err
		}
	}
	if runtime.NativeEconomy.GoldStatsVersion == rules.NativeGoldStatsVersion {
		nation.NativeEconomy.GoldStats = &NativeGoldStatsState{Version: rules.NativeGoldStatsVersion}
	}
	if nativeWorldEcologyEnabled(runtime) {
		nation.NativeEconomy.Ecology = &NativePlayerEcology{Version: NativePlayerEcologyVersion, OwnerID: actor, RulesHash: state.Rules.ContentHash, CreatedTurn: state.Phase.Turn, Turn: state.Phase.Turn, PollutionHistory: make([]int64, nativePollutionHistoryLength), EventHistory: make([]int64, nativeEventPollutionLength)}
	}
	if nativePipeline(runtime) {
		if runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion {
			nation.NativeEconomy.TurnFlags = &NativePlayerTurnFlags{Version: nativePlayerTurnFlagsVersion}
			nation.NativeEconomy.CapitalIdentity = &NativePlayerCapitalState{Version: NativePlayerCapitalVersion, FirstCity: true}
			if nativeGovernmentTransitionsEnabled(runtime) {
				nation.NativeEconomy.GovernmentTransition = &NativeGovernmentTransitionState{Version: rules.NativeGovernmentTransitionsVersion, OwnerID: actor, RulesHash: state.Rules.ContentHash, TargetGovernmentID: nation.GovernmentID, ChangeRound: -1}
			}
			if nativeModernAgreementProtocol(runtime) {
				nation.NativeEconomy.LegacyAgreements = &NativeLegacyAgreementRoster{Version: nativeLegacyAgreementRosterVersion, OwnerID: actor, RulesHash: state.Rules.ContentHash, IDs: []string{}}
			}
			if nativeTerrainWorkEnabled(runtime) {
				nation.NativeEconomy.TerrainWork = &NativeTerrainWorkPool{Version: rules.NativeTerrainWorkVersion, OwnerID: actor, RulesHash: state.Rules.ContentHash, NextSerial: 1}
			}
			// GaiaController::Initialize147–163. This is genuine birth,
			// never a loader/current-census reconstruction of launches.
			if nativeGaiaProfileEnabled(runtime) {
				nation.NativeEconomy.Gaia = &NativeGaiaControllerState{Version: NativeGaiaControllerStateVersion, CompletedTurn: -1}
			}
		}
		nation.NativeEconomy.CityOrder = &NativeOwnedCityOrder{Version: NativeOwnedCityOrderVersion, OwnerID: actor, RulesHash: state.Rules.ContentHash, IDs: []string{}}
		nation.NativeEconomy.Peace = &NativePlayerPeaceState{Version: NativePlayerPeaceVersion, OwnerID: actor, RulesHash: state.Rules.ContentHash, Turn: state.Phase.Turn}
	}
	return nil
}

func validateNativeNationEconomy(state State, nation Nation, runtime *rules.RuntimeRules) error {
	read := participantValidationRead{state: &state, runtime: runtime}
	return read.validateNativeNationEconomyPrepared(nation, nil)
}

func (read *participantValidationRead) validateNativeNationEconomyPrepared(nation Nation, prepared *stateValidationRules) error {
	state, runtime := *read.state, read.runtime
	p := nation.NativeEconomy
	if p == nil {
		return nil
	}
	if runtime == nil {
		var err error
		runtime, err = runtimeRulesForState(state)
		if err != nil {
			return err
		}
		read.runtime = runtime
	}
	if runtime == nil || runtime.NativeEconomy == nil || runtime.NativeEconomy.Version != rules.NativeEconomyVersionV2 || p.Version != rules.NativeEconomyVersionV2 || p.RulesHash != state.Rules.ContentHash || p.NationID != nation.ID || p.CreatedTurn < 0 || p.Turn < p.CreatedTurn || p.Turn > state.Phase.Turn {
		return fmt.Errorf("invalid/unpinned native player cache")
	}
	player, known := playerByIDValue(state, p.OwnerID)
	if !known || player.NationID != nation.ID {
		return fmt.Errorf("native player cache owner mismatch")
	}
	if err := read.validateNativePlayerTurnFlags(p.OwnerID, p.TurnFlags); err != nil {
		return err
	}
	for _, value := range []float64{p.RawHomeDefeat, p.RawOverseasDefeat} {
		if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 || value > 1<<53 {
			return fmt.Errorf("invalid native raw defeat history")
		}
	}
	if !p.Evaluated && (p.RawHomeDefeat != 0 || p.RawOverseasDefeat != 0 || p.Turn != p.CreatedTurn) {
		return fmt.Errorf("native constructor-only history is not source initial state")
	}
	if p.Peace != nil && !nativePipeline(runtime) {
		return fmt.Errorf("unbound native player peace cache")
	}
	if p.Year != nil && p.Year.Turn < p.CreatedTurn {
		return fmt.Errorf("native player year predates birth")
	}
	if p.Ecology != nil && p.Ecology.CreatedTurn != p.CreatedTurn {
		return fmt.Errorf("native ecology birth mismatch")
	}
	if p.Year != nil && !nativeWorldEcologyEnabled(runtime) {
		return fmt.Errorf("unbound native player year")
	}
	if err := validateNativePlayerHappinessState(state, nation, runtime); err != nil {
		return err
	}
	if err := validateNativeAdvanceKnowledge(nation, runtime); err != nil {
		return err
	}
	if err := read.validateNativeGoldStats(nation); err != nil {
		return err
	}
	if err := read.validateNativeReadinessState(nation); err != nil {
		return err
	}
	if p.Gaia != nil && !nativeGaiaProfileEnabled(runtime) {
		return fmt.Errorf("unbound native Gaia controller cache")
	}
	if err := validateNativeGaiaControllerState(p.Gaia); err != nil {
		return err
	}
	if err := read.validateNativeAllCitiesState(nation); err != nil {
		return err
	}
	if err := read.validateNativeGovernmentTransitionPrepared(nation, prepared); err != nil {
		return err
	}
	if err := validateNativeLegacyAgreementsPrepared(state, nation, prepared); err != nil {
		return err
	}
	if err := validateNativeTerrainWork(state, nation); err != nil {
		return err
	}
	if err := read.validateNativeSourceRevolt(nation); err != nil {
		return err
	}
	if err := read.validateNativeSourceSupport(nation); err != nil {
		return err
	}
	if err := read.validateNativeSourceProduction(nation); err != nil {
		return err
	}
	if err := validateNativePlayerCapital(state, nation, runtime); err != nil {
		return err
	}
	if err := validateNativePlayerYear(state, p.Year, p.OwnerID); err != nil {
		return err
	}
	if p.Ecology != nil && !nativeWorldEcologyEnabled(runtime) {
		return fmt.Errorf("unbound native player ecology")
	}
	if err := validateNativePlayerEcology(state, p.Ecology, p.OwnerID); err != nil {
		return err
	}
	if p.Income != nil && !nativePipeline(runtime) {
		return fmt.Errorf("unbound native actual income")
	}
	if err := validateNativePlayerIncome(state, p.Income, p.OwnerID); err != nil {
		return err
	}
	if p.CityOrder != nil && !nativePipeline(runtime) {
		return fmt.Errorf("unbound native city order")
	}
	if err := validateNativeOwnedCityOrder(state, p.CityOrder, p.OwnerID); err != nil {
		return err
	}
	return validateNativePlayerPeace(state, nation)
}

func advanceNativePlayerPeaceMovement(state *State, runtime *rules.RuntimeRules, actors ...string) error {
	return advanceNativePlayerPeaceMovementContext(context.Background(), state, runtime, actors...)
}

func advanceNativePlayerPeaceMovementContext(ctx context.Context, state *State, runtime *rules.RuntimeRules, actors ...string) error {
	if ctx == nil || state == nil {
		return ErrNativeEconomyUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	actor := ""
	if len(actors) > 0 {
		actor = actors[0]
	}
	type update struct {
		index int
		value NativeNationEconomyState
	}
	updates := []update{}
	var prepared *NativeEconomicInspector
	if nativePipeline(runtime) {
		var err error
		prepared, err = newNativeEconomicInspectorContext(ctx, *state, runtime, nil)
		if err != nil {
			return err
		}
	}
	owners := map[string]string{}
	for _, player := range state.Players {
		if _, duplicate := owners[player.NationID]; duplicate {
			return fmt.Errorf("native players cannot share nation history")
		}
		owners[player.NationID] = player.ID
	}
	for index, nation := range state.Nations {
		if err := ctx.Err(); err != nil {
			return err
		}
		if actor != "" && owners[nation.ID] != actor {
			continue
		}
		if _, assigned := owners[nation.ID]; !assigned {
			continue
		}
		if nation.NativeEconomy == nil {
			return ErrNativeEconomyUnavailable
		}
		if err := validateNativeNationEconomy(*state, nation, runtime); err != nil {
			return err
		}
		p := *nation.NativeEconomy
		if p.Evaluated && p.Turn == state.Phase.Turn && (!nativePipeline(runtime) || p.Peace != nil) {
			continue
		}
		if (p.Evaluated && state.Phase.Turn != p.Turn && state.Phase.Turn-p.Turn != 1) || (!p.Evaluated && state.Phase.Turn-p.CreatedTurn > 1) {
			return fmt.Errorf("native player callback history has missing years")
		}
		home, overseas := 0, 0
		if nation.PeaceMovement != nil {
			home = nation.PeaceMovement.UnitsLostHome
			overseas = nation.PeaceMovement.UnitsLostOverseas
		}
		if home < 0 || overseas < 0 {
			return fmt.Errorf("invalid native casualty counters")
		}
		var g map[string]float64
		for _, record := range runtime.NativeEconomy.Governments {
			if record.ID == nation.GovernmentID {
				g = record.Values
				break
			}
		}
		// Decay of exact zero with zero losses is independently known even for a
		// newly constructed city-less nation whose government is not selected yet.
		if g == nil && (home != 0 || overseas != 0 || p.RawHomeDefeat != 0 || p.RawOverseasDefeat != 0) {
			return ErrNativeEconomyUnavailable
		}
		newYear := !p.Evaluated || p.Turn != state.Phase.Turn
		if newYear {
			p.RawHomeDefeat = (1-g["HomeDefeatDecay"])*p.RawHomeDefeat + g["HomeDefeatCoef"]*float64(home)
			p.RawOverseasDefeat = (1-g["OverseasDefeatDecay"])*p.RawOverseasDefeat + g["OverseasDefeatCoef"]*float64(overseas)
		}
		if prepared != nil {
			var err error
			p.Peace, err = captureNativePlayerPeaceContext(ctx, prepared, p.OwnerID, g)
			if err != nil {
				return err
			}
		}
		if newYear && runtime.NativeEconomy.PlayerHappiness != nil {
			if p.PlayerHappiness == nil {
				return ErrNativeEconomyUnavailable
			}
			h := *p.PlayerHappiness
			if h.Timer > 0 {
				h.Timer--
				if h.Timer == 0 {
					h.Modifier = 0
				}
			}
			p.PlayerHappiness = &h
		}
		p.Turn = state.Phase.Turn
		p.Evaluated = true
		copy := nation
		copy.NativeEconomy = &p
		if err := validateNativeNationEconomy(*state, copy, runtime); err != nil {
			return err
		}
		updates = append(updates, update{index, p})
	}
	// Preflight all players before publishing any history/resetting any counters.
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, u := range updates {
		nation := &state.Nations[u.index]
		value := u.value
		nation.NativeEconomy = &value
		if actor == "" && nation.PeaceMovement != nil {
			nation.PeaceMovement.UnitsLostHome = 0
			nation.PeaceMovement.UnitsLostOverseas = 0
			if *nation.PeaceMovement == (PeaceMovementState{}) {
				nation.PeaceMovement = nil
			}
		}
	}
	return nil
}
