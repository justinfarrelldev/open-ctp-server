package engine

import (
	"context"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Called only at a real canonical ownership transition. It is NOT a new city
// or player constructor: birth, population debt, physical crime and ecology
// survive. Owner-dependent current getters wait for a real first-pass callback.
func transferNativeCityEconomy(state *State, city *City, runtime *rules.RuntimeRules, conquest bool, oldOwner string) {
	if runtime == nil {
		var err error
		runtime, err = runtimeRulesForState(*state)
		if err != nil {
			return
		}
	}
	if !nativePipeline(runtime) {
		return
	}
	if runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion {
		invalidateNativeVisibilityHistories(state)
		invalidateNativePlayerContactHistory(state, oldOwner)
		invalidateNativePlayerContactHistory(state, city.OwnerID)
		// UnitData::ResetCityOwner destroys the old Capitol bits for conquest,
		// revolt AND diplomacy before the new player's first-city insertion.
		kept, err := nativeBuildingsWithoutCapitols(*city, runtime)
		if err != nil {
			noteNativePhysicalMutation(state, err)
			return
		}
		city.Buildings = kept
		if err := resetNativeCapturedCityTurn(city); err != nil {
			noteNativePhysicalMutation(state, err)
			return
		}
	}
	killer := ""
	if conquest {
		killer = city.OwnerID
	}
	removeNativeOwnedCity(state, oldOwner, city.ID, killer)
	appendNativeOwnedCity(state, city.OwnerID, city.ID)
	if state.NativePhysicalOrderError != nil {
		return
	}
	if runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion {
		recordNativeScoreCityTransfer(state, *city, oldOwner, conquest, runtime)
	}
	if city.NativeEconomy == nil {
		return
	}
	p := cloneNativeCityEconomy(city.NativeEconomy)
	if runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion {
		p.TurnState = nil
	}
	p.OwnerID = city.OwnerID
	p.SourcePreProduction = nil // old owner's first pass cannot fund the new owner
	p.SourceCollection = nil    // the new owner must perform actual collection
	p.Vision = nil              // ownership/reciprocal source DoVision remains unjoined
	p.OwnerTransition = true
	p.Evaluated = false
	p.ProductionKnown = false
	if p.Infection != nil {
		p.Infection.OwnerID = city.OwnerID
		p.Infection.BioTurns = 0
		p.Infection.NanoTurns = 0
		p.Infection.BioBy = -1
		p.Infection.NanoBy = -1
		p.Infection.Turn = state.Phase.Turn
	}
	p.Timed = 0
	if p.Capital != nil {
		p.Capital.OwnerID = city.OwnerID
	}
	if p.Ecology != nil {
		p.Ecology.OwnerID = city.OwnerID
	}
	if conquest {
		nation := nationForID(state, nationForPlayer(*state, city.OwnerID))
		if nation != nil {
			for _, g := range runtime.NativeEconomy.PipelineGovernments {
				if g.ID == nation.GovernmentID {
					p.ConquestDistress = g.ConquestDistress
					break
				}
			}
		}
	}
	city.NativeEconomy = p
	if p.Size != nil {
		// UnitData.cpp2019–2021 unconditionally AddUnitVision after changing
		// owner, even if the old owner's flag was off. Keep the actual cached
		// size; never reconstruct a missing record from current population.
		if err := validateNativeCitySize(*city, runtime); err != nil {
			noteNativePhysicalMutation(state, err)
			return
		}
		p.Size.VisionAdded = true
		p.Size.VisionRadius = runtime.NativeEconomy.Sizes[p.Size.Index].VisionRadius
		if err := addNativeCityVisionExploration(context.Background(), state, *city); err != nil {
			noteNativePhysicalMutation(state, err)
		}
	}
}

// CityData::ResetCityOwner calls BuildQueue::ResetOwner/Clear; the city itself
// is not reconstructed. Retire old-owner callback authority and keep fields
// that the capture does not reset. Live wonder and in-flight build tails need
// their own source transition and cannot be erased by capture.
func resetNativeCapturedCityTurn(city *City) error {
	for _, item := range city.Queue {
		if item.Kind == ProductionWonder {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	city.Queue = nil
	if city.NativeEconomy == nil || city.NativeEconomy.TurnState == nil {
		return nil
	}
	next := cloneNativeCityEconomy(city.NativeEconomy)
	p := next.TurnState
	if p.WonderStarted != 0 || p.WonderStopped != 0 || p.WonderComplete != 0 || p.BuildingBuild != nil || p.UnitBuild != nil || p.PendingAIRush != nil || p.BuyFrontEventSerial != 0 {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	p.Captured, p.UprisingPending, p.HappinessAttacked, p.WallsNullified = true, false, false, false
	p.WatchfulTurns, p.FranchiseTurns, p.LastCelebration = 0, 0, -1
	p.BuyFront = false
	p.LastBegin, p.LastEnd, p.LastBuildFront, p.LastGarrison, p.LastPopulationAssignment = nil, nil, nil, nil, nil
	city.NativeEconomy = next
	return nil
}
