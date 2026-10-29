package ai

import (
	"context"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

type OwnedRallyObservation struct {
	Grid       retail.AnalysisGridConfig
	Agents     []retail.RallyAgent // caller-supplied reconciled commitment order, not ID sort
	Assessment retail.RallyAssessment
}

// ObserveOwnedRally admits current OWN committed actors through the shared
// resource frame. Cell fullness is proven by an observed count>=12; a smaller
// current observer count is explicitly an ESTIMATE, never a hidden army census.
// Position and current movement are owned output; space/missing geometry stays
// unavailable. Ordinary commands still decide capacity/movement legality.
func ObserveOwnedRally(ctx context.Context, projection visibility.Projection, committedIDs []string) (result OwnedRallyObservation, err error) {
	defer func() {
		if err == nil && ctx != nil {
			if cancelled := ctx.Err(); cancelled != nil {
				result = OwnedRallyObservation{}
				err = cancelled
			}
		}
	}()
	frame, err := prepareOwnedResourceFrame(ctx, projection)
	if err != nil {
		return OwnedRallyObservation{}, err
	}
	result, err = observeOwnedRallyAgents(ctx, projection, frame, committedIDs)
	if err != nil {
		return OwnedRallyObservation{}, err
	}
	result.Assessment, err = retail.AssessRallyCompletion(ctx, result.Grid, result.Agents)
	if err != nil {
		return OwnedRallyObservation{}, err
	}
	return result, nil
}

// Produces owned facts once; callers may reuse them across many goal queries.
func observeOwnedRallyAgents(ctx context.Context, projection visibility.Projection, frame ownedResourceFrame, committedIDs []string) (result OwnedRallyObservation, err error) {
	world := projection.World
	if world == nil || world.Width <= 0 || world.Height <= 0 || world.Width > retail.MaxAnalysisGridCells/world.Height || len(projection.Tiles) > retail.MaxAnalysisGridCells || len(committedIDs) > len(frame.roster.Agents) {
		return OwnedRallyObservation{}, fmt.Errorf("rally observation requires bounded public geometry/commitments")
	}
	result.Grid = retail.AnalysisGridConfig{Width: world.Width, Height: world.Height, Resolution: 1, WrapX: world.WrapX, WrapY: world.WrapY}
	byAgent := make(map[string]int, len(frame.roster.Agents))
	for index, agent := range frame.roster.Agents {
		if err := ctx.Err(); err != nil {
			return OwnedRallyObservation{}, err
		}
		byAgent[agent.Agent.ID] = index
	}
	selected := make([]int, 0, len(committedIDs))
	seen := make(map[string]bool, len(committedIDs))
	positions := make(map[string]retail.RallyPosition)
	occupants := make(map[string]int64)
	for _, id := range committedIDs {
		if err := ctx.Err(); err != nil {
			return OwnedRallyObservation{}, err
		}
		index, present := byAgent[id]
		if !present || seen[id] {
			return OwnedRallyObservation{}, fmt.Errorf("foreign/missing/duplicate committed rally actor")
		}
		seen[id] = true
		selected = append(selected, index)
		agent := frame.roster.Agents[index]
		if !agent.InSpace && agent.TileID != "" {
			positions[agent.TileID] = retail.RallyPosition{}
			occupants[agent.TileID] = 0
		}
	}
	for _, tile := range projection.Tiles {
		if err := ctx.Err(); err != nil {
			return OwnedRallyObservation{}, err
		}
		previous, wanted := positions[tile.ID]
		if !wanted {
			continue
		}
		x, okx := observerCoordinate(tile.X, world.MinX, world.Width)
		y, oky := observerCoordinate(tile.Y, world.MinY, world.Height)
		if !okx || !oky || previous.Known {
			return OwnedRallyObservation{}, fmt.Errorf("duplicate/out-of-bounds own rally coordinate")
		}
		positions[tile.ID] = retail.RallyPosition{X: x, Y: y, Known: true}
	}
	// Projection.Units contains authorized current objects; ignore cargo/space and
	// EVERY foreign private statistic/type capability. No canonical world lookup.
	counted := make(map[string]bool)
	for _, unit := range projection.Units {
		if err := ctx.Err(); err != nil {
			return OwnedRallyObservation{}, err
		}
		if unit.TransportID != "" || unit.InSpace {
			continue
		}
		if count, wanted := occupants[unit.TileID]; wanted {
			if !ownObservationID(unit.ID) || counted[unit.ID] {
				return OwnedRallyObservation{}, fmt.Errorf("invalid/duplicate observed rally cell occupant")
			}
			counted[unit.ID] = true
			occupants[unit.TileID] = count + 1
		}
	}
	for _, index := range selected {
		if err := ctx.Err(); err != nil {
			return OwnedRallyObservation{}, err
		}
		owned := frame.roster.Agents[index]
		agent := retail.RallyAgent{ID: owned.Agent.ID, Units: int64(len(owned.UnitIDs)), Position: positions[owned.TileID]}
		minimum := int64(math.MaxInt32)
		for _, id := range owned.UnitIDs {
			if err := ctx.Err(); err != nil {
				return OwnedRallyObservation{}, err
			}
			movement := int64(frame.own[id].Movement)
			if movement < 0 || movement > math.MaxInt32 {
				return OwnedRallyObservation{}, fmt.Errorf("invalid own current rally movement")
			}
			minimum = min(minimum, movement)
		}
		agent.MinimumMovement = &minimum
		if !owned.InSpace && owned.TileID != "" {
			full := occupants[owned.TileID] >= 12
			agent.PositionFilled = retail.RallyDecision{Value: full, Known: true, Estimated: !full}
		}
		result.Agents = append(result.Agents, agent)
	}
	return result, nil
}
