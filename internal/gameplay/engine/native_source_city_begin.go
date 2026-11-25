package engine

import (
	"fmt"
	"math"
	"strconv"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeSourceCityBeginInputs(s State, event NativeSourceEvent, r *rules.RuntimeRules) error {
	if event.Kind != NativeSourceEventCityBegin || !nativePipeline(r) || !sourceProductionQueuePolicy(r) || !nativeSourceScriptsExcludeEvent(r, "CityBeginTurn") {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	city, ok := cityByID(s, event.SubjectID)
	if !ok || city.OwnerID != event.Actor || city.NativeEconomy == nil || city.NativeEconomy.TurnState == nil || city.NativeEconomy.SourceCollection == nil || city.NativeEconomy.SourcePreProduction == nil || city.NativeEconomy.Infection == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if err := validateNativeCityEconomy(s, *city, r); err != nil {
		return err
	}
	ref := city.NativeEconomy.SourceCollection.Callback
	if ref.Actor != event.Actor || ref.PlayerRound != event.PlayerRound || ref.FrameTurn != event.Turn || ref.EventSerial >= event.Serial {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	// These positive branches need their actual SLIC/encounter/removal writers.
	// Refusing them does not invent a successful false outcome or new history.
	if city.NativeEconomy.Infection.BioTurns > 0 || city.NativeEconomy.Infection.NanoTurns > 0 || cityFranchiseOwnerID(*city) != "" || city.NativeEconomy.TurnState.FranchiseTurns >= 0 || hasEffect(city.Effects, EffectInjunction) || city.Specialists["POP_SLAVE"] != 0 || city.NativeEconomy.Happiness >= float64(r.NativeEconomy.Constants.VeryHappyThreshold) || len(s.Wonders) != 0 || !nativeSourcePlainWorldImprovements(s, r) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	// CityData::ImprovementHealUnitsInCity2743 and Refuel2764 are
	// compiled out (#if 0) in the released source. An actual occupied city
	// must not be rejected or healed/refuelled by invented active loops.
	if _, err := SourceCellUnitRoster(s, city.TileID); err != nil {
		return err
	}
	ids, err := SourceActorCityRoster(s, event.Actor)
	if err != nil {
		return err
	}
	if !containsString(ids, city.ID) {
		return ErrNativeSourceFrameUnavailable
	}
	if city.StoredProduction < 0 || city.StoredProduction > math.MaxInt32 {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if len(city.Queue) == 0 {
		return nil
	}
	head := city.Queue[0]
	if (head.Kind != ProductionUnit && head.Kind != ProductionBuilding && head.Kind != ProductionWonder) || head.Cost <= 0 || head.Cost > math.MaxInt32 {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	return nil
}

func (s *nativeSourceResolutionSession) runCityBeginEvent() error {
	trial, check, err := s.ownedCallbackTrial()
	if err != nil {
		return err
	}
	if !s.processing || trial.state.NativeSourceTurn.Events.Current == nil {
		return ErrNativeSourceFrameUnavailable
	}
	event := *trial.state.NativeSourceTurn.Events.Current
	ref, err := CurrentNativeSourceCallbackReference(*trial.state, trial.actor, NativeSourceCallbackCityBegin)
	if err != nil {
		return err
	}
	if err = ValidateNativeSourceCallbackReference(*s.state, ref, ref.Callback, s.actor); err != nil {
		return err
	}
	if err = nativeSourceCityBeginInputs(*trial.state, event, trial.runtime); err != nil {
		return err
	}
	city, _ := cityByID(*trial.state, event.SubjectID)
	p := city.NativeEconomy.TurnState
	if p.LastBegin != nil && p.LastBegin.EventSerial == ref.EventSerial {
		return fmt.Errorf("source CityBegin replayed")
	}
	// CityData::InitBeginTurnVariables/DoTurnCounters2065. Inactive infection
	// sentinels are retained, not ticked/reinitialized or turned into guessed0.
	p.Captured, p.TerrainPolluted, p.HappinessAttacked, p.TerrainImprovementBuilt, p.ImprovementBuilt, p.AlreadySoldBuilding, p.WallsNullified = false, false, false, false, false, false, false
	if p.SpiedUpon > 0 {
		p.SpiedUpon--
	}
	if p.WatchfulTurns > 0 {
		p.WatchfulTurns--
	}
	p.CapitalizationGold, p.InfrastructurePW = 0, 0
	// Retained last governor receipts remain historical. Rebind the current
	// Begin entry BEFORE inserting its new child, so validating the owned trial
	// cannot mistake last round's garrison for this round's completed work.
	p.LastBegin = &ref
	p.LastBuildFront = nil
	// TryToBuild uses the ACTUAL previously federal-paid shields; do not call
	// completeProduction (which would collect/tax again and build too early).
	addition := max(0, city.Yields.Production)
	if city.Rioting {
		addition = 0
	}
	if addition > math.MaxInt32-city.StoredProduction {
		return productionFailure("production_range", "source city stock would overflow")
	}
	city.StoredProduction += addition
	if err = recordProductionTurnBaseline(trial.state, city, trial.runtime); err != nil {
		return err
	}
	if err = trial.insert(nativeSourceAfterCurrent, NativeSourceEvent{Kind: NativeSourceEventBuildFront, Actor: trial.actor, SubjectID: city.ID}); err != nil {
		return err
	}
	inspector, err := newNativeEconomicInspectorContext(trial.ctx, *trial.state, trial.runtime, nil)
	if err != nil {
		return err
	}
	collected := city.NativeEconomy.SourceCollection
	inspector.collected = map[string]Yield{city.ID: {Food: int(collected.Food), Production: int(collected.Production), Gold: int(collected.Gold)}}
	if err = advanceNativeCityEcology(trial.state, city, inspector); err != nil {
		return err
	}
	result, err := inspector.City(trial.ctx, city.ID, city.OwnerID, nil, nil)
	if err != nil {
		return err
	}
	if result == nil || !result.ProductionKnown {
		return ErrNativeEconomyUnavailable
	}
	// Source unsupported automatic-sale/message branches are not replaced by
	// arbitrary annual side effects. Ordinary affordable support is real.
	owner := nationForID(trial.state, nationForPlayer(*trial.state, city.OwnerID))
	if owner == nil || int64(result.GrossGold)+int64(owner.Gold) < int64(result.Wages)+int64(result.Upkeep) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	beforeFood := *result
	support, err := applyNativePipelineSupport(trial.state, city, trial.runtime, result.GrossGold, result.Wages, result.Upkeep)
	if err != nil {
		return err
	}
	inspector.actualSupport = map[string]nativeSupportResult{city.ID: support}
	inspector.state = *trial.state
	result, err = inspector.City(trial.ctx, city.ID, city.OwnerID, nil, nil)
	if err != nil {
		return err
	}
	if result == nil || !result.ProductionKnown {
		return ErrNativeEconomyUnavailable
	}
	if err = trial.queueUnsupportedCityExports(city, ref); err != nil {
		return err
	}
	result.ProducedFood, result.FoodConsumed, result.FoodDelta, result.GrowthRate = beforeFood.ProducedFood, beforeFood.FoodConsumed, beforeFood.FoodDelta, beforeFood.GrowthRate
	// CityBegin does not run the unrelated second annual happiness/crime pass.
	result.Happiness, result.NextCrime = city.NativeEconomy.Happiness, city.NativeEconomy.Crime
	result.HappinessKnown = true // the actual earlier first-pass receipt, not a fallback estimate
	result.cache = *city.NativeEconomy
	result.NetProduction = city.Yields.Production
	result.GrossProduction = city.NativeEconomy.GrossProduction
	partial := int64(city.NativeEconomy.PartialPopulation) + int64(result.GrowthRate)
	if result.FoodDelta < 0 || partial < 0 {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if partial > math.MaxInt32 {
		return ErrNativeEconomyUnavailable
	}
	if partial >= 10000 {
		// GrowOrStarve1639 queues exactly ONE global TAIL MakePop. Physical
		// size, vision, goods and origin changes belong to that real handler.
		if err = trial.insert(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventMakePop, Actor: trial.actor, SubjectID: city.ID}); err != nil {
			return err
		}
		partial -= 10000
	}
	effects, err := inspector.cityEffects(*city, *owner)
	if err != nil {
		return err
	}
	protection := trial.runtime.NativeEconomy.PipelineConstants.BaseStarvationProtection + effects.starvationProtection
	if protection < 0 || protection > math.MaxInt32 {
		return ErrNativeEconomyUnavailable
	}
	city.StarvationTurns = protection
	city.Yields = result.Yield()
	city.NativeEconomy = result.State()
	value, err := SourceOwnedCityAnalysisValue(trial.ctx, *trial.state, trial.actor, city.ID, trial.runtime)
	if err != nil {
		return err
	}
	result.Value, city.NativeEconomy.Value = int(value), int(value)
	city.NativeEconomy.PartialPopulation = int(partial)
	maxFood := float64(trial.runtime.NativeEconomy.Sizes[nativeSizeIndex(trial.runtime.NativeEconomy, city.Population)].MaxSurplusFood)
	city.NativeEconomy.FoodDelta = math.Max(-maxFood, math.Min(result.FoodDelta, maxFood))
	if err = creditNativeCityIncome(trial.state, city, result); err != nil {
		return err
	}
	// No slaves/celebration/empty queue/physical improvements: the actual source
	// conditions above prove those loops/branches empty. No SLIC was skipped.
	p = city.NativeEconomy.TurnState
	p.SentInefficient = false
	p.DefensiveBonus, err = nativeSourceCityDefensiveBonus(trial, city.ID)
	if err != nil {
		return err
	}
	if err = trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err = validateNativeCityTurnState(*trial.state, *city, trial.runtime); err != nil {
		return err
	}
	if err = check(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}

func nativeSourceCityDefensiveBonus(s *nativeSourceResolutionSession, cityID string) (float64, error) {
	mask, err := nativeSourceEffectiveBuildingMask(s.ctx, *s.state, s.actor, cityID, s.runtime)
	if err != nil {
		return 0, err
	}
	bonus := 0.0
	for i, asset := range s.runtime.NativeEconomy.Buildings {
		if mask&(uint64(1)<<uint(i)) == 0 {
			continue
		}
		fields, err := asset.Fields()
		if err != nil {
			return 0, err
		}
		seen := false
		for _, field := range fields {
			if field.Key != "DefendersPercent" {
				continue
			}
			if seen || len(field.Values) != 1 || len(field.Fields) != 0 {
				return 0, ErrNativeEconomyUnavailable
			}
			seen = true
			value, err := strconv.ParseFloat(field.Values[0], 64)
			if err != nil {
				return 0, err
			}
			bonus += value
			if math.IsNaN(bonus) || math.IsInf(bonus, 0) {
				return 0, ErrNativeEconomyUnavailable
			}
		}
	}
	return bonus, nil
}

func nativeSourceUnfundedOrEmptyBuildFrontInputs(s State, event NativeSourceEvent, r *rules.RuntimeRules) error {
	if event.Kind != NativeSourceEventBuildFront || !sourceProductionQueuePolicy(r) || !nativeSourceScriptsExcludeEvent(r, "BuildFront") {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	city, ok := cityByID(s, event.SubjectID)
	if !ok || city.OwnerID != event.Actor || city.NativeEconomy == nil || city.NativeEconomy.TurnState == nil || city.NativeEconomy.TurnState.LastBegin == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	p := city.NativeEconomy.TurnState.LastBegin
	if p.Actor != event.Actor || p.PlayerRound != event.PlayerRound || p.FrameTurn != event.Turn || p.EventSerial >= event.Serial {
		return ErrNativeSourceFrameUnavailable
	}
	if city.StoredProduction < 0 || city.StoredProduction > math.MaxInt32 {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if len(city.Queue) > 0 {
		head := city.Queue[0]
		if (head.Kind != ProductionUnit && head.Kind != ProductionBuilding && head.Kind != ProductionWonder) || head.Cost <= 0 {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		if city.StoredProduction >= head.Cost {
			if head.Kind == ProductionBuilding {
				if err := nativeSourceFundedBuildingInputs(s, event, r); err != nil {
					return err
				}
			} else if !nativeSourceFundedSettlerWaitsForCitizen(s, *city, r) {
				if err := nativeSourceFundedUnitInputs(s, event, r); err != nil {
					return err
				}
			}
		}
	}
	player, known := playerByIDValue(s, event.Actor)
	if !known || (player.Controller != ControllerAI && player.Controller != ControllerHuman) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	return validateNativeCityTurnState(s, *city, r)
}

// BuildUnit defers a paid-in-shields settler that would remove the last
// citizen. Apply the original human safeguard to robots as well, without
// clearing stock or using the separate paid-rush path.
func nativeSourceFundedSettlerWaitsForCitizen(state State, city City, r *rules.RuntimeRules) bool {
	if r == nil || city.Population != 1 || len(city.Queue) == 0 || city.PaidRush != nil || city.NativeEconomy == nil || city.NativeEconomy.TurnState == nil || city.NativeEconomy.TurnState.PendingAIRush != nil || stackCount(state, city.TileID) >= maxArmySize {
		return false
	}
	head := city.Queue[0]
	if head.Kind != ProductionUnit || head.Cost < 1 || city.StoredProduction < head.Cost || !physicalBodyToken(head.EntryID) {
		return false
	}
	d, known := r.Unit(head.ID)
	return known && d.Domain == DomainLand && d.NativeSettlement != nil && d.NativeSettlement.Land && runtimeUnitDefinitionHasEffect(d, EffectBuildingRemovesPopulation) && !runtimeUnitDefinitionHasEffect(d, EffectIsTrader)
}

func (s *nativeSourceResolutionSession) runUnfundedOrEmptyBuildFrontEvent() error {
	trial, check, err := s.ownedCallbackTrial()
	if err != nil {
		return err
	}
	if !s.processing || trial.state.NativeSourceTurn.Events.Current == nil {
		return ErrNativeSourceFrameUnavailable
	}
	event := *trial.state.NativeSourceTurn.Events.Current
	ref, err := CurrentNativeSourceCallbackReference(*trial.state, trial.actor, NativeSourceCallbackBuildFront)
	if err != nil {
		return err
	}
	if err = ValidateNativeSourceCallbackReference(*s.state, ref, ref.Callback, s.actor); err != nil {
		return err
	}
	if err = nativeSourceUnfundedOrEmptyBuildFrontInputs(*trial.state, event, trial.runtime); err != nil {
		return err
	}
	city, _ := cityByID(*trial.state, event.SubjectID)
	settlerPending := nativeSourceFundedSettlerWaitsForCitizen(*trial.state, *city, trial.runtime)
	city.NativeEconomy.TurnState.SettlerPending = settlerPending
	// BuildQueue::BuildFront600: an empty human queue clears shields. Robot
	// queues retain stock; emptiness does NOT authorize governor fill or any
	// production creation, nor bypass the later real AI governor callbacks.
	player, _ := playerByIDValue(*trial.state, event.Actor)
	if len(city.Queue) == 0 && player.Controller == ControllerHuman {
		city.StoredProduction = 0
	}
	city.NativeEconomy.TurnState.LastBuildFront = &ref
	if !settlerPending && len(city.Queue) > 0 && city.StoredProduction >= city.Queue[0].Cost {
		if city.Queue[0].Kind == ProductionBuilding {
			err = trial.queueNativeSourceBuildingBuild(ref, city)
		} else {
			err = trial.queueNativeSourceUnitBuild(ref, city)
		}
		if err != nil {
			return err
		}
	}
	if err = recordProductionTurnBaseline(trial.state, city, trial.runtime); err != nil {
		return err
	}
	if err = trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err = check(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}
