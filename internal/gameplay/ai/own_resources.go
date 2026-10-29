package ai

import (
	"context"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

type OwnedResourceObservation struct {
	Armies       OwnedArmyObservation
	Fuel         OwnedFuelObservation
	Capabilities []OwnedArmyCapabilities
}
type ownedResourceFrame struct {
	roster      OwnedArmyObservation
	definitions map[string]rules.RuntimeUnitDefinition
	own         map[string]visibility.UnitProjection
	crashing    map[string]bool
}

func prepareOwnedResourceFrame(ctx context.Context, projection visibility.Projection) (ownedResourceFrame, error) {
	roster, err := ObserveOwnedArmies(ctx, projection)
	if err != nil {
		return ownedResourceFrame{}, err
	}
	frame := ownedResourceFrame{roster: roster, definitions: make(map[string]rules.RuntimeUnitDefinition, len(projection.Rules.Units)), own: make(map[string]visibility.UnitProjection), crashing: make(map[string]bool)}
	work := 0
	for _, definition := range projection.Rules.Units {
		if err := ctx.Err(); err != nil {
			return ownedResourceFrame{}, err
		}
		work++
		if work > retail.MaxAnalysisGridWork {
			return ownedResourceFrame{}, fmt.Errorf("own resource static capability work exceeds bound")
		}
		if err := rules.ValidateRuntimeUnitMobility(definition.Mobility); err != nil {
			return ownedResourceFrame{}, err
		}
		frame.definitions[definition.ID] = definition
		for _, effect := range definition.Effects {
			if err := ctx.Err(); err != nil {
				return ownedResourceFrame{}, err
			}
			work++
			if work > retail.MaxAnalysisGridWork {
				return ownedResourceFrame{}, fmt.Errorf("own resource static capability work exceeds bound")
			}
			if effect.Kind == engine.EffectNoFuelThenCrash {
				frame.crashing[definition.ID] = true
			}
		}
	}
	for _, unit := range projection.Units {
		if err := ctx.Err(); err != nil {
			return ownedResourceFrame{}, err
		}
		if unit.OwnerID != projection.ViewerPlayerID {
			continue
		}
		if err := validateOwnedFuel(unit, frame.definitions[unit.TypeID]); err != nil {
			return ownedResourceFrame{}, err
		}
		frame.own[unit.ID] = unit
	}
	return frame, nil
}

// ObserveOwnedResources establishes one admitted actor/revision/turn strength
// roster, then shares an owned type/unit index for derived fuel and bid facts.
// It has no canonical or independent resource authority.
func ObserveOwnedResources(ctx context.Context, projection visibility.Projection) (OwnedResourceObservation, error) {
	frame, err := prepareOwnedResourceFrame(ctx, projection)
	if err != nil {
		return OwnedResourceObservation{}, err
	}
	fuel, err := observeOwnedArmyFuel(ctx, frame)
	if err != nil {
		return OwnedResourceObservation{}, err
	}
	capabilities, err := observeOwnedCapabilities(ctx, frame)
	if err != nil {
		return OwnedResourceObservation{}, err
	}
	return OwnedResourceObservation{Armies: frame.roster, Fuel: fuel, Capabilities: capabilities}, nil
}
