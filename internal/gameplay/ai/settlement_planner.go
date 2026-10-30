package ai

import (
	"context"
	"fmt"
	"slices"
	"sort"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type ObservedSettlementPlan struct {
	Memory     SettlementMemory
	Selection  retail.SettlementSelection
	Candidates []retail.SettlementCandidate
}

// PlanObservedSettlement combines actor-bound observation history, source
// empire query cadence, own viewer scoring and safe target selection. It neither
// submits commands nor opts old games into a new controller. The complete goal/
// task/controller producer must atomically save returned memory with its next
// ordinary command, not mutate a second AI authority independently.
func PlanObservedSettlement(ctx context.Context, input ControllerInput, prior *SettlementMemory, policy retail.SettlementPolicy) (ObservedSettlementPlan, error) {
	if ctx == nil {
		return ObservedSettlementPlan{}, fmt.Errorf("settlement planning requires context")
	}
	if err := ctx.Err(); err != nil {
		return ObservedSettlementPlan{}, err
	}
	projection := input.Projection
	identity := SettlementIdentity{GameID: input.GameID, PlayerID: projection.ViewerPlayerID, RulesHash: input.RulesHash, AIHash: input.CatalogHash}
	if err := validateSettlementIdentity(identity); err != nil {
		return ObservedSettlementPlan{}, err
	}
	if input.Version != engine.AIControllerVersion || projection.Rules == nil || projection.Rules.ContentHash != input.RulesHash || projection.Rules.Movement == nil || projection.Rules.Movement.SettlementScoreVersion != rules.CellSettlementScoreVersion || projection.Rules.CityTerritory == nil || projection.Revision < 0 || projection.Turn < 0 {
		return ObservedSettlementPlan{}, fmt.Errorf("settlement controller pin/facts are unsupported")
	}
	if len(projection.Units) > retail.MaxAnalysisGridCells {
		return ObservedSettlementPlan{}, fmt.Errorf("settlement unit roster exceeds bound")
	}
	frame, err := ObserveSettlement(ctx, projection, 1)
	if err != nil {
		return ObservedSettlementPlan{}, err
	}
	memory := SettlementMemory{Version: SettlementMemoryVersion, Identity: identity, Grid: frame.Grid, OriginX: projection.World.MinX, OriginY: projection.World.MinY, LastRevision: projection.Revision, LastTurn: projection.Turn, Bounds: (*retail.EmpireBounds)(nil).Checkpoint()}
	previousCities := make(map[string]SettlementCityHistory)
	var bounds *retail.EmpireBounds
	if prior != nil {
		if err := validateSettlementMemory(ctx, *prior, identity); err != nil {
			return ObservedSettlementPlan{}, err
		}
		if prior.Grid != frame.Grid || prior.OriginX != memory.OriginX || prior.OriginY != memory.OriginY || prior.LastRevision > projection.Revision || prior.LastTurn > projection.Turn {
			return ObservedSettlementPlan{}, fmt.Errorf("stale/foreign settlement observation geometry/revision")
		}
		bounds, err = retail.RestoreEmpireBounds(prior.Bounds)
		if err != nil {
			return ObservedSettlementPlan{}, err
		}
		for _, city := range prior.Cities {
			previousCities[city.ID] = city
		}
	}
	observedCities := make(map[string]retail.SettlementObservedCity, len(frame.Cities))
	for _, city := range frame.Cities {
		observedCities[city.ID] = city
	}
	// City create/capture/growth observations correspond to the source callbacks
	// that update this owner's bbox. Foreign observed cities affect site scores/
	// exclusions, but can never expand or seed the actor's own historical extent.
	for _, city := range projection.Cities {
		if err := ctx.Err(); err != nil {
			return ObservedSettlementPlan{}, err
		}
		if city.OwnerID != identity.PlayerID {
			continue
		}
		observed := observedCities[city.ID]
		if city.Stale || city.Population <= 0 || observed.InfluenceRadius == nil {
			return ObservedSettlementPlan{}, fmt.Errorf("own settlement city history is incomplete")
		}
		current := SettlementCityHistory{ID: city.ID, TileID: city.TileID, X: observed.X, Y: observed.Y, Population: city.Population, InfluenceRadius: *observed.InfluenceRadius}
		memory.Cities = append(memory.Cities, current)
		previous, exists := previousCities[city.ID]
		if exists && previous == current {
			continue
		}
		radius := int64(current.InfluenceRadius)
		if radius%2 != 0 {
			radius++
		}
		update, err := retail.NewEmpireBounds(frame.Grid, current.X, current.Y, radius)
		if err != nil {
			return ObservedSettlementPlan{}, err
		}
		if bounds == nil {
			bounds = update
		} else {
			bounds, err = bounds.Union(update)
			if err != nil {
				return ObservedSettlementPlan{}, err
			}
		}
	}
	sort.Slice(memory.Cities, func(i, j int) bool { return memory.Cities[i].ID < memory.Cities[j].ID })
	if prior != nil && prior.LastRevision == projection.Revision && !slices.Equal(prior.Cities, memory.Cities) {
		return ObservedSettlementPlan{}, fmt.Errorf("own city facts changed within an immutable observation revision")
	}
	if bounds == nil {
		cells := make(map[string]retail.SettlementObservedCell, len(frame.Cells))
		for _, cell := range frame.Cells {
			cells[cell.ID] = cell
		}
		// Source BeginTurn initializes from its first army only while bounds are
		// invalid. Existing army movement does not continually recenter the empire.
		// Supplied viewer order is explicit; no map/pointer iteration chooses a seed.
		for _, unit := range projection.Units {
			if err := ctx.Err(); err != nil {
				return ObservedSettlementPlan{}, err
			}
			if unit.OwnerID != identity.PlayerID || unit.InSpace || unit.TransportID != "" {
				continue
			}
			cell, known := cells[unit.TileID]
			if !known {
				return ObservedSettlementPlan{}, fmt.Errorf("own initial army position is unavailable")
			}
			bounds, err = retail.NewEmpireBounds(frame.Grid, cell.X, cell.Y, 2)
			if err != nil {
				return ObservedSettlementPlan{}, err
			}
			break
		}
	}
	memory.Bounds = bounds.Checkpoint()
	if err := validateSettlementMemory(ctx, memory, identity); err != nil {
		return ObservedSettlementPlan{}, err
	}
	plan := ObservedSettlementPlan{Memory: memory}
	if bounds == nil {
		return plan, nil
	}
	// GetSettleTargets expands a temporary rectangle by10. Persisting that copy
	// would incorrectly grow the search area on every repeated action/restart.
	search, err := bounds.Expand(10)
	if err != nil {
		return ObservedSettlementPlan{}, err
	}
	candidates, err := retail.EvaluateSettlementCandidates(ctx, frame, search, policy.MinimumDistance)
	if err != nil {
		return ObservedSettlementPlan{}, err
	}
	plan.Candidates = candidates
	plan.Selection, err = retail.SelectSettlementTargets(ctx, frame.Grid, candidates, policy)
	if err != nil {
		return ObservedSettlementPlan{}, err
	}
	return plan, nil
}
