package engine

import (
	"context"
	"fmt"
)

const NativePlayerYearVersion = "ctp2-source-player-year-v1"

type NativePlayerYear struct {
	Version         string `json:"version"`
	OwnerID         string `json:"owner_id"`
	RulesHash       string `json:"rules_hash"`
	Turn            int    `json:"turn"`
	EconomyFinished bool   `json:"economy_finished"`
	BeginFinished   bool   `json:"begin_finished"`
}

func (p *NativePlayerYear) UnmarshalJSON(raw []byte) error {
	type plain NativePlayerYear
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	*p = NativePlayerYear(next)
	return nil
}
func validateNativePlayerYear(state State, p *NativePlayerYear, owner string) error {
	if p == nil {
		return nil
	}
	if p.Version != NativePlayerYearVersion || p.OwnerID != owner || p.RulesHash != state.Rules.ContentHash || p.Turn < 0 || p.Turn > state.Phase.Turn || !p.EconomyFinished {
		return fmt.Errorf("invalid native actual player year")
	}
	return nil
}

// AdvanceNativeEconomyPlayerYear is canonical-side ordinary engine authority,
// NEVER a controller operation. The versioned phase driver calls with the
// CURRENT actual source year, before advancing Phase.Turn. It covers source
// peace/event history and BeginTurnAllCities through post-wage happiness.
// Original BeginTurnWonders/Science and global Pollution::BeginTurn are later
// distinct source callbacks, not legacy all-player annual reexecution.
func AdvanceNativeEconomyPlayerYear(ctx context.Context, state *State, actor string) error {
	if ctx == nil || state == nil {
		return fmt.Errorf("native player year requires context/state")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	runtime, err := runtimeRulesForState(*state)
	if err != nil {
		return err
	}
	if !nativeWorldEcologyEnabled(runtime) {
		return ErrNativeEconomyUnavailable
	}
	if _, known := playerByIDValue(*state, actor); !known {
		return ErrNativeEconomyUnavailable
	}
	nation := nationForID(state, nationForPlayer(*state, actor))
	if nation == nil || nation.NativeEconomy == nil {
		return ErrNativeEconomyUnavailable
	}
	p := nation.NativeEconomy
	if p.Year != nil && p.Year.Turn >= state.Phase.Turn {
		return fmt.Errorf("native player year already executed")
	}
	if p.Income != nil && p.Income.Turn >= state.Phase.Turn {
		return fmt.Errorf("native player year has existing actual income callbacks")
	}
	if _, err := nativePipelineCityOrder(*state, actor); err != nil {
		return err
	}
	next, err := canonicalClone(*state)
	if err != nil {
		return err
	}
	copyAIObservationTrace(&next, *state)
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := advanceNativePlayerPeaceMovementContext(ctx, &next, runtime, actor); err != nil {
		return err
	}
	if err := BeginNativeEconomyPlayerEcology(ctx, &next, actor); err != nil {
		return err
	}
	if runtime.NativeReadiness != nil {
		if err := BeginNativeReadiness(&next, actor); err != nil {
			return err
		}
	}
	annual, err := newNativeAnnualContext(ctx, &next, runtime, actor)
	if err != nil {
		return err
	}
	ids, err := nativePipelineCityOrder(next, actor)
	if err != nil {
		return err
	}
	if err := annual.prepareProduction(ids); err != nil {
		return err
	}
	// Stable source temporary cohort: births do not join this year's city loop;
	// real deaths/captures are resolved against current canonical identity.
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return err
		}
		city, known := cityByID(next, id)
		if !known || city.OwnerID != actor {
			continue
		}
		if err := completeProduction(&next, city, runtime, annual); err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		city, known = cityByID(next, id)
		if !known || city.OwnerID != actor {
			continue
		}
		if err := advanceNativeCityEconomy(&next, city, runtime, annual); err != nil {
			return err
		}
	}
	// Franchise production pays this actor's pre-build readiness exactly once;
	// recipient nations keep their own receipts until THEIR actual player year.
	nation = nationForID(&next, nationForPlayer(next, actor))
	nation.FranchiseProduction = 0
	if err := normalizeNativePipelineWages(&next, runtime, actor); err != nil {
		return err
	}
	if err := annual.afterProduction(); err != nil {
		return err
	}
	if err := refreshNativePipelinePostCityHappiness(&next, annual.inspector, actor); err != nil {
		return err
	}
	nation = nationForID(&next, nationForPlayer(next, actor))
	if nation.NativeEconomy.Income == nil {
		return ErrNativeEconomyUnavailable
	}
	nation.NativeEconomy.Income.Settled = true
	nation.NativeEconomy.Year = &NativePlayerYear{Version: NativePlayerYearVersion, OwnerID: actor, RulesHash: next.Rules.ContentHash, Turn: next.Phase.Turn, EconomyFinished: true}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := ValidateState(next); err != nil {
		return err
	}
	*state = next
	return nil
}

// FinishNativeEconomyPlayerBegin is Player.cpp2474–2475, AFTER world pollution,
// improvements/enemy-unit/agreement/movement callbacks. It is NOT CtpAi's later
// build/garrison/population FinishBeginTurn. Once evidence protects later losses.
func FinishNativeEconomyPlayerBegin(state *State, actor string) error {
	if state == nil {
		return fmt.Errorf("native player finish requires state")
	}
	runtime, err := runtimeRulesForState(*state)
	if err != nil {
		return err
	}
	if !nativeWorldEcologyEnabled(runtime) {
		return ErrNativeEconomyUnavailable
	}
	nation := nationForID(state, nationForPlayer(*state, actor))
	if nation == nil || nation.NativeEconomy == nil || nation.NativeEconomy.Year == nil {
		return ErrNativeEconomyUnavailable
	}
	year := nation.NativeEconomy.Year
	if err := validateNativePlayerYear(*state, year, actor); err != nil {
		return err
	}
	if year.Turn != state.Phase.Turn || year.BeginFinished {
		return fmt.Errorf("native player begin finish repeated or stale")
	}
	if state.Pollution == nil || state.Pollution.Native == nil || state.Pollution.Native.BeginTurn != state.Phase.Turn {
		return ErrNativeEconomyUnavailable
	}
	worldDone := false
	for _, id := range state.Pollution.Native.BeginActors {
		worldDone = worldDone || id == actor
	}
	if !worldDone {
		return ErrNativeEconomyUnavailable
	}
	if nation.PeaceMovement != nil {
		nation.PeaceMovement.UnitsLostHome = 0
		nation.PeaceMovement.UnitsLostOverseas = 0
		if *nation.PeaceMovement == (PeaceMovementState{}) {
			nation.PeaceMovement = nil
		}
	}
	year.BeginFinished = true
	return nil
}
