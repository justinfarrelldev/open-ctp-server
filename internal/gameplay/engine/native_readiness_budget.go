package engine

import (
	"context"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"math"
)

type productionWriteScope uint8

const (
	productionOwnsWorld productionWriteScope = iota
	productionOwnsEconomy
)

func nativeReadinessIntegerCost(cost float64, epsilon bool) (int, error) {
	if epsilon {
		cost += .0000001
	}
	if !finiteNativeMaterial(cost) || cost < math.MinInt32 || cost > math.MaxInt32 {
		return 0, fmt.Errorf("native readiness cost exceeds signed32")
	}
	return int(cost), nil
}
func killNativeReadinessOverBudget(ctx context.Context, state *State, actor string, budget int) error {
	if ctx == nil || state == nil {
		return ErrNativeEconomyUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	next, err := cloneOwnedState(*state)
	if err != nil {
		return err
	}
	copyAIObservationTrace(&next, *state)
	runtime, err := runtimeRulesForState(next)
	if err != nil {
		return err
	}
	if err := killNativeReadinessOverBudgetInTrial(ctx, &next, actor, budget, runtime, productionOwnsWorld); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := ValidateState(next); err != nil {
		return err
	}
	*state = next
	return nil
}
func killNativeReadinessOverBudgetInTrial(ctx context.Context, state *State, actor string, budget int, runtime *rules.RuntimeRules, scope productionWriteScope) error {
	ledger, p, _, err := nativeMaterialForActor(*state, actor)
	if err != nil {
		return err
	}
	cost, err := nativeReadinessIntegerCost(ledger.Cost, false)
	if err != nil {
		return err
	}
	if budget < math.MinInt32 || budget > math.MaxInt32 {
		return fmt.Errorf("native readiness budget exceeds signed32")
	}
	if cost <= budget {
		return ctx.Err()
	}
	// The economy savepoint excludes physical departures. Discard it and
	// replay the entered event with full ownership before touching that graph.
	if scope == productionOwnsEconomy {
		return errEconomyPhysicalWrite
	}
	armies, err := SourceActorArmyRoster(*state, actor)
	if err != nil {
		return err
	}
	normal, professional := []readinessSupportCandidate{}, []readinessSupportCandidate{}
	for _, id := range armies {
		army, known := armyByID(state, id)
		if !known {
			return ErrNativeArmyRosterUnknown
		}
		for _, id := range army.UnitIDs {
			if err := ctx.Err(); err != nil {
				return err
			}
			unit, known := unitByID(*state, id)
			if !known {
				return ErrNativePhysicalOrderUnknown
			}
			row, known := runtime.NativeReadiness.Material.Unit(unit.TypeID)
			if !known {
				return ErrNativeEconomyUnavailable
			}
			if row.NeedsNoSupport {
				continue
			}
			wormhole, err := SourceUnitInWormhole(*state, id)
			if err != nil {
				return err
			}
			if wormhole {
				continue
			}
			isProfessional, err := SourceUnitProfessional(*state, id)
			if err != nil {
				return err
			}
			part, err := nativeSupportCost(*state, *unit, p.Level, runtime)
			if err != nil {
				return err
			}
			candidate := readinessSupportCandidate{unitID: id, cost: part}
			if isProfessional {
				professional = append(professional, candidate)
			} else {
				normal = append(normal, candidate)
			}
		}
	}
	// Preserve source nested EXCHANGES (not stable sort): unequal swaps can
	// legitimately change equal-cost historical ties. Each pass kills backwards.
	for i := 0; i < len(normal)-1; i++ {
		for j := i + 1; j < len(normal); j++ {
			if normal[i].cost > normal[j].cost {
				normal[i], normal[j] = normal[j], normal[i]
			}
		}
	}
	for i := 0; i < len(professional)-1; i++ {
		for j := i + 1; j < len(professional); j++ {
			if professional[i].cost < professional[j].cost {
				professional[i], professional[j] = professional[j], professional[i]
			}
		}
	}
	// Let the ordinary departure debit each actual member, including cargo.
	if ledger.IgnoreUnsupport {
		return ErrNativeEconomyUnavailable
	}
	for _, cohort := range [][]readinessSupportCandidate{normal, professional} {
		for n := len(cohort) - 1; n >= 0; n-- {
			if err := ctx.Err(); err != nil {
				return err
			}
			cost, err := nativeReadinessIntegerCost(ledger.Cost, false)
			if err != nil {
				return err
			}
			if cost <= budget {
				return nil
			}
			candidate := cohort[n]
			if err := killNativeUnitInTrial(ctx, state, candidate.unitID, NativeUnitDeathNoMaterialSupport, "", runtime); err != nil {
				return err
			}
		}
	}
	return nil
}
func applyNativeReadinessSupport(ctx context.Context, state *State, actor string, ids []string, runtime *rules.RuntimeRules, scope productionWriteScope) error {
	ledger, _, _, err := nativeMaterialForActor(*state, actor)
	if err != nil {
		return err
	}
	nation := nationForID(state, nationForPlayer(*state, actor))
	if nation == nil {
		return ErrNativeEconomyUnavailable
	}
	pastFirstCity := nation.MaxCityCount > 0 // Declared older compatibility model.
	if nativeSourceTurnSelected(runtime) {
		if nation.NativeEconomy == nil || nation.NativeEconomy.CapitalIdentity == nil {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		if err := validateNativePlayerCapital(*state, *nation, runtime); err != nil {
			return err
		}
		// Player::BeginTurnProduction tests m_first_city. A maximum-city
		// statistic or current census cannot establish that retained history.
		pastFirstCity = !nation.NativeEconomy.CapitalIdentity.FirstCity
	}
	total := int64(0)
	for _, id := range ids {
		city, known := cityByID(*state, id)
		if !known || city.OwnerID != actor {
			return ErrNativeEconomyUnavailable
		}
		total += int64(city.Yields.Production)
		if total < math.MinInt32 || total > math.MaxInt32 {
			return fmt.Errorf("native military production overflow")
		}
	}
	surplus := 0
	if float64(nation.FranchiseProduction) > ledger.Cost {
		surplus, err = nativeReadinessIntegerCost(float64(nation.FranchiseProduction)-ledger.Cost, false)
		if err != nil {
			return err
		}
	}
	if pastFirstCity {
		budget := total + int64(nation.FranchiseProduction)
		if budget < math.MinInt32 || budget > math.MaxInt32 {
			return fmt.Errorf("native readiness total budget overflow")
		}
		if err := killNativeReadinessOverBudgetInTrial(ctx, state, actor, int(budget), runtime, scope); err != nil {
			return err
		}
	}
	rounded := 0
	percent := 0.0
	if total >= 1 {
		rounded, err = nativeReadinessIntegerCost(ledger.Cost, true)
		if err != nil {
			return err
		}
		difference := int64(rounded) - int64(nation.FranchiseProduction)
		if difference < math.MinInt32 || difference > math.MaxInt32 {
			return fmt.Errorf("native franchise production overflow")
		}
		rounded = max(0, int(difference)) // surplus was credited to public works
		percent = float64(rounded) / float64(total)
	}
	ledger.PercentLastTurn = percent
	paid := 0
	for n, id := range ids {
		if err := ctx.Err(); err != nil {
			return err
		}
		city, _ := cityByID(*state, id)
		payment := rounded - paid
		if n < len(ids)-1 {
			raw := math.Ceil(float64(city.Yields.Production) * percent)
			if !finiteNativeMaterial(raw) || raw < math.MinInt32 || raw > math.MaxInt32 {
				return fmt.Errorf("native federal payment overflow")
			}
			payment = int(raw)
		}
		remaining := int64(city.Yields.Production) - int64(payment)
		if remaining < math.MinInt32 || remaining > math.MaxInt32 {
			return fmt.Errorf("native city federal production overflow")
		}
		city.Yields.Production = int(remaining)
		if n == len(ids)-1 && city.Yields.Production < 0 {
			city.Yields.Production = 0
		}
		paid += payment
	}
	if surplus > 0 {
		if nation.PublicWorks > math.MaxInt-surplus {
			return fmt.Errorf("native franchise materials overflow")
		}
		nation.PublicWorks += surplus
	}
	return nil
}
