package engine

import (
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const nativeCityTurnVersion = "ctp2-source-city-turn-state-v1"

// Actual CityData construction/turn fields. Optional historical absence is
// unknown, not evidence that a flag, timer or message was never set.
type NativeCityTurnState struct {
	StarvationSerial         uint64                         `json:"starvation_serial,omitempty"`
	BuildingBuild            *NativeSourceBuildingBuild     `json:"building_build,omitempty"`
	UnitBuild                *NativeSourceUnitBuild         `json:"unit_build,omitempty"`
	PendingAIRush            *NativeSourceAIRushBuy         `json:"pending_ai_rush,omitempty"`
	PendingSaleIndex         int32                          `json:"pending_sale_index"`
	BuyFrontEventSerial      uint64                         `json:"buy_front_event_serial"`
	BuyFront                 bool                           `json:"buy_front"`
	WonderStarted            int32                          `json:"wonder_started"`
	WonderStopped            int32                          `json:"wonder_stopped"`
	WonderComplete           int32                          `json:"wonder_complete"`
	LastEnd                  *NativeSourceCallbackReference `json:"last_end,omitempty"`
	UprisingPending          bool                           `json:"uprising_pending"`
	UseGovernor              bool                           `json:"use_governor"`
	GarrisonComplete         bool                           `json:"garrison_complete"`
	CurrentGarrison          int32                          `json:"current_garrison"`
	NeededGarrison           int32                          `json:"needed_garrison"`
	CurrentGarrisonStrength  float64                        `json:"current_garrison_strength"`
	NeededGarrisonStrength   float64                        `json:"needed_garrison_strength"`
	DefensiveBonus           float64                        `json:"defensive_bonus"`
	Version                  string                         `json:"version"`
	CityID                   string                         `json:"city_id"`
	SettlerPending           bool                           `json:"settler_pending"`
	CapitalizationGold       int32                          `json:"capitalization_gold"`
	InfrastructurePW         int32                          `json:"infrastructure_pw"`
	Captured                 bool                           `json:"captured"`
	TerrainPolluted          bool                           `json:"terrain_polluted"`
	HappinessAttacked        bool                           `json:"happiness_attacked"`
	TerrainImprovementBuilt  bool                           `json:"terrain_improvement_built"`
	ImprovementBuilt         bool                           `json:"improvement_built"`
	AlreadySoldBuilding      bool                           `json:"already_sold_building"`
	WallsNullified           bool                           `json:"walls_nullified"`
	SpiedUpon                int32                          `json:"spied_upon"`
	WatchfulTurns            int32                          `json:"watchful_turns"`
	FranchiseTurns           int32                          `json:"franchise_turns"`
	SentInefficient          bool                           `json:"sent_inefficient"`
	LastCelebration          int32                          `json:"last_celebration"`
	LastBegin                *NativeSourceCallbackReference `json:"last_begin,omitempty"`
	LastBuildFront           *NativeSourceCallbackReference `json:"last_build_front,omitempty"`
	LastGarrison             *NativeSourceCallbackReference `json:"last_garrison,omitempty"`
	LastPopulationAssignment *NativeSourceCallbackReference `json:"last_population_assignment,omitempty"`
}

func newNativeCityTurnState(cityID string) *NativeCityTurnState {
	return &NativeCityTurnState{PendingSaleIndex: -1, Version: nativeCityTurnVersion, CityID: cityID, WatchfulTurns: -1, FranchiseTurns: -1, LastCelebration: -1}
}
func (p *NativeCityTurnState) UnmarshalJSON(raw []byte) error {
	type plain NativeCityTurnState
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	if next.Version != nativeCityTurnVersion || next.CityID == "" || next.PendingSaleIndex < -1 || next.WonderStarted < 0 || next.WonderStopped < 0 || next.WonderComplete < 0 || math.IsNaN(next.DefensiveBonus) || math.IsInf(next.DefensiveBonus, 0) || next.CurrentGarrison < 0 || next.NeededGarrison < 0 || next.CurrentGarrisonStrength < 0 || next.NeededGarrisonStrength < 0 || math.IsNaN(next.CurrentGarrisonStrength) || math.IsInf(next.CurrentGarrisonStrength, 0) || math.IsNaN(next.NeededGarrisonStrength) || math.IsInf(next.NeededGarrisonStrength, 0) {
		return ErrNativeEconomyUnavailable
	}
	*p = NativeCityTurnState(next)
	return nil
}
func cloneNativeCityTurnState(p *NativeCityTurnState) *NativeCityTurnState {
	if p == nil {
		return nil
	}
	out := *p
	out.BuildingBuild = copyMapValue(p.BuildingBuild)
	if p.UnitBuild != nil {
		b := *p.UnitBuild
		out.UnitBuild = &b
	}
	if p.PendingAIRush != nil {
		copy := *p.PendingAIRush
		out.PendingAIRush = &copy
	}
	out.LastBegin = copyMapValue(p.LastBegin)
	out.LastBuildFront = copyMapValue(p.LastBuildFront)
	out.LastGarrison = copyMapValue(p.LastGarrison)
	out.LastPopulationAssignment = copyMapValue(p.LastPopulationAssignment)
	out.LastEnd = copyMapValue(p.LastEnd)
	return &out
}
func validateNativeCityTurnState(s State, city City, r *rules.RuntimeRules) error {
	read := participantValidationRead{state: &s, runtime: r}
	return read.validateNativeCityTurnState(city)
}

func (read *participantValidationRead) validateNativeCityTurnState(city City) error {
	s, r := *read.state, read.runtime
	if city.NativeEconomy == nil || city.NativeEconomy.TurnState == nil {
		return nil
	}
	p := city.NativeEconomy.TurnState
	if r == nil || r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || p.Version != nativeCityTurnVersion || p.CityID != city.ID || p.PendingSaleIndex < -1 || p.WonderStarted < 0 || p.WonderStopped < 0 || p.WonderComplete < 0 || math.IsNaN(p.DefensiveBonus) || math.IsInf(p.DefensiveBonus, 0) || p.CurrentGarrison < 0 || p.NeededGarrison < 0 || p.CurrentGarrisonStrength < 0 || p.NeededGarrisonStrength < 0 || math.IsNaN(p.CurrentGarrisonStrength) || math.IsInf(p.CurrentGarrisonStrength, 0) || math.IsNaN(p.NeededGarrisonStrength) || math.IsInf(p.NeededGarrisonStrength, 0) {
		return ErrNativeEconomyUnavailable
	}
	if p.StarvationSerial != 0 && (s.NativeSourceTurn == nil || s.NativeSourceTurn.Events == nil || p.LastBegin == nil || !nativeSourceBuildingEventPending(s, city, p.StarvationSerial, NativeSourceEventKillPop, *p.LastBegin)) {
		return ErrNativeSourceFrameUnavailable
	}
	if b, u := p.BuildingBuild, p.UnitBuild; b != nil && u != nil {
		for _, serial := range []uint64{u.CreateSerial, u.CreatedArmySerial, u.ZeroSerials[0], u.ZeroSerials[1]} {
			if serial != 0 && (serial == b.CreateSerial || serial == b.ZeroSerial) {
				return ErrNativeSourceFrameUnavailable
			}
		}
	}
	if err := read.validateNativeSourceBuildingBuild(city); err != nil {
		return err
	}
	if err := read.validateNativeSourceUnitBuild(city); err != nil {
		return err
	}
	if err := read.validateNativeSourceAIRush(city); err != nil {
		return err
	}
	if p.BuyFront && p.BuyFrontEventSerial != 0 {
		return fmt.Errorf("source rush is both pending and queued")
	}
	if p.BuyFront || p.BuyFrontEventSerial != 0 {
		if city.PaidRush == nil || city.PaidRush.Version != rules.NativeSourceRushBuyVersion {
			return fmt.Errorf("source buy flag lacks exact paid front")
		}
	}
	for _, item := range []struct {
		ref  *NativeSourceCallbackReference
		kind NativeSourceEventKind
		cb   NativeSourceCallbackKind
	}{{p.LastBegin, NativeSourceEventCityBegin, NativeSourceCallbackCityBegin}, {p.LastBuildFront, NativeSourceEventBuildFront, NativeSourceCallbackBuildFront}, {p.LastGarrison, NativeSourceEventAIFinishBegin, NativeSourceCallbackAIFinishBegin}, {p.LastPopulationAssignment, NativeSourceEventAIFinishBegin, NativeSourceCallbackAIFinishBegin}, {p.LastEnd, NativeSourceEventEndTurn, NativeSourceCallbackPlayerEnd}} {
		if item.ref == nil {
			continue
		}
		ref := *item.ref
		if ref.Version != rules.NativeSourceEventsVersion || ref.RulesHash != s.Rules.ContentHash || ref.Actor != city.OwnerID || ref.EventActor != ref.Actor || ref.EventKind != item.kind || ref.Callback != item.cb || ref.FrameStage != NativeSourceStageCallback || ref.SubjectID != "" || ref.FrameTurn < city.NativeEconomy.CreatedTurn || ref.FrameTurn > s.Phase.Turn || ref.PlayerRound < 1 || ref.EventSerial == 0 || ref.FrameGeneration == 0 || ref.ParticipantInvocation == 0 {
			return fmt.Errorf("unbound source city turn history")
		}
		cursor, err := read.cursor(ref.Actor)
		if err != nil {
			return err
		}
		if cursor == nil || cursor.SourceRound == nil || ref.PlayerRound > *cursor.SourceRound {
			return ErrNativeSourceFrameUnavailable
		}
		if err = validateNativeAllCitiesReferenceHistory(s.NativeSourceTurn, r, cursor, &ref); err != nil {
			return err
		}
	}
	if p.LastBuildFront != nil && (p.LastBegin == nil || p.LastBuildFront.EventSerial <= p.LastBegin.EventSerial || p.LastBuildFront.PlayerRound != p.LastBegin.PlayerRound) {
		return fmt.Errorf("source BuildFront lost actual city begin")
	}
	if p.LastPopulationAssignment != nil && (p.LastGarrison == nil || p.LastPopulationAssignment.PlayerRound > p.LastGarrison.PlayerRound || (p.LastPopulationAssignment.PlayerRound == p.LastGarrison.PlayerRound && *p.LastPopulationAssignment != *p.LastGarrison)) {
		return fmt.Errorf("source population assignment overtook garrison")
	}
	if p.LastGarrison != nil {
		if p.LastBegin == nil || p.LastGarrison.PlayerRound > p.LastBegin.PlayerRound {
			return fmt.Errorf("source garrison lost actual city begin")
		}
		if p.LastGarrison.PlayerRound == p.LastBegin.PlayerRound && (p.LastBuildFront == nil || p.LastGarrison.EventSerial <= p.LastBuildFront.EventSerial) {
			return fmt.Errorf("source garrison overtook city build front")
		}
	}
	return nil
}
