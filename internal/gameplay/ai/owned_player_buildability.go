package ai

import (
	"context"
	"fmt"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// This binding consumes only the canonical-side OWNER player-eligibility frame,
// never guesses player false from missing ordinary city append/replacement rows.
// Unknown rows outside the compiled role references cannot influence demand;
// their internal unused boolean is not a certification of false availability.
func observedPlayerUnitBuildability(ctx context.Context, input ControllerInput, required map[string]bool) (map[string]bool, bool, error) {
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return nil, false, err
	}
	if input.Projection.Rules.UnitBuildPolicyVersion != rules.OriginalUnitBuildPolicyVersion {
		return nil, false, fmt.Errorf("unsupported source player unit build policy")
	}
	quote := input.Projection.UnitBuildability
	if quote == nil {
		return nil, false, nil
	}
	if quote.Schema != engine.PlayerUnitBuildabilityVersion || quote.PlayerID != input.Projection.ViewerPlayerID || quote.RulesHash != input.RulesHash || quote.Revision != input.Projection.Revision || quote.Turn != input.Projection.Turn || len(quote.Units) != len(input.Projection.Rules.Units) {
		return nil, false, fmt.Errorf("foreign/stale/incomplete player unit build quote")
	}
	expected := make(map[string]bool, len(quote.Units))
	for _, unit := range input.Projection.Rules.Units {
		if unit.Buildability == nil {
			return nil, false, fmt.Errorf("player unit build closure lacks raw DB profile")
		}
		expected[unit.ID] = true
	}
	result := make(map[string]bool, len(quote.Units))
	complete := true
	for _, unit := range quote.Units {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		if !expected[unit.ID] {
			return nil, false, fmt.Errorf("unknown/duplicate player unit build quote type")
		}
		delete(expected, unit.ID)
		if !unit.Known {
			if unit.CanBuild {
				return nil, false, fmt.Errorf("unknown player build decision claims positive permission")
			}
			if required[strings.ToLower(unit.ID)] {
				complete = false
			}
		}
		result[unit.ID] = unit.CanBuild
	}
	if !complete {
		return nil, false, nil
	}
	return result, true, nil
}
