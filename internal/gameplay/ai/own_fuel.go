package ai

import (
	"context"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

type OwnedArmyFuel struct {
	AgentID           string
	Limited           retail.GoalDecision
	Remaining, ToHalf *int64
}
type OwnedFuelObservation struct {
	PlayerID string
	Revision int64
	Turn     int
	Armies   []OwnedArmyFuel
}

func validateOwnedFuel(unit visibility.UnitProjection, definition rules.RuntimeUnitDefinition) error {
	if definition.MaxFuel < 0 || int64(definition.MaxFuel) > math.MaxInt32 {
		return fmt.Errorf("invalid native own maximum fuel")
	}
	if unit.Fuel != nil && (unit.Fuel.Maximum <= 0 || int64(unit.Fuel.Maximum) > math.MaxInt32 || unit.Fuel.Remaining < 0 || unit.Fuel.Remaining > unit.Fuel.Maximum) {
		return fmt.Errorf("invalid current owner fuel observation")
	}
	return nil
}

// ObserveOwnedArmyFuel joins actual CURRENT owner fuel to the admitted complete
// own army/cargo graph. Native GetUsedFuel ignores non-crashing types and cargo;
// the half threshold uses the public BASE record, not instance capacity counters.
// Native million-point outputs are derived planning sentinels, not resource
// grants. Missing legacy current fuel never becomes zero/full/unlimited.
func ObserveOwnedArmyFuel(ctx context.Context, projection visibility.Projection) (OwnedFuelObservation, error) {
	frame, err := ObserveOwnedResources(ctx, projection)
	if err != nil {
		return OwnedFuelObservation{}, err
	}
	return frame.Fuel, nil
}
func observeOwnedArmyFuel(ctx context.Context, frame ownedResourceFrame) (OwnedFuelObservation, error) {
	roster, definitions, own, crashing := frame.roster, frame.definitions, frame.own, frame.crashing
	result := OwnedFuelObservation{PlayerID: roster.PlayerID, Revision: roster.Revision, Turn: roster.Turn}
	for _, agent := range roster.Agents {
		if err := ctx.Err(); err != nil {
			return OwnedFuelObservation{}, err
		}
		fuel := OwnedArmyFuel{AgentID: agent.Agent.ID}
		minimum := int64(math.MaxInt32)
		remaining, half := retail.NativeArmyFuelCeiling, retail.NativeArmyFuelCeiling
		missing := false
		for _, id := range agent.UnitIDs {
			if err := ctx.Err(); err != nil {
				return OwnedFuelObservation{}, err
			}
			unit := own[id]
			definition := definitions[unit.TypeID]
			if !crashing[definition.ID] {
				continue
			}
			if unit.Fuel == nil {
				missing = true
				continue
			}
			current := int64(unit.Fuel.Remaining)
			minimum = min(minimum, current)
			remaining = min(remaining, current)
			half = min(half, max(int64(0), current-int64(definition.MaxFuel)/2))
		}
		if minimum < math.MaxInt32 {
			fuel.Limited = retail.GoalDecision{Value: true, Known: true}
		} else if !missing {
			fuel.Limited = retail.GoalDecision{Known: true}
		}
		// A known zero is an independent minimum even if another own member's
		// legacy fuel was not recorded; positive partial minima remain unknown.
		if !missing || remaining == 0 {
			fuel.Remaining = &remaining
		}
		if !missing || half == 0 {
			fuel.ToHalf = &half
		}
		result.Armies = append(result.Armies, fuel)
	}
	return result, nil
}
