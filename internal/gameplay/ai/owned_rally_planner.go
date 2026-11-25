package ai

import (
	"context"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

type ownedRallyAgentFacts struct {
	agent    retail.RallyAgent
	strength retail.Strength
}

// OwnedRallyPlanner prepares own facts and current OBSERVED connectivity once
// per immutable viewer snapshot, rather than a whole-map scan per goal/query.
// Neither canonical continent IDs nor unknown cells/foreign private stats exist
// in this read-only prepared object. Query outputs own all mutable fields.
type rallyContinents interface {
	Continent(int, int) (retail.ObservedContinent, bool)
}
type OwnedRallyPlanner struct {
	grid      retail.AnalysisGridConfig
	agents    map[string]ownedRallyAgentFacts
	positions map[string]retail.RallyPosition
	geography rallyContinents
}
type OwnedRallyEligibility struct {
	Observation           OwnedRallyObservation
	Allowed, TooExpensive retail.RallyDecision
	Current               retail.Strength
}

func cloneRallyAgent(agent retail.RallyAgent) retail.RallyAgent {
	if agent.MinimumMovement != nil {
		value := *agent.MinimumMovement
		agent.MinimumMovement = &value
	}
	return agent
}
func NewOwnedRallyPlanner(ctx context.Context, projection visibility.Projection) (*OwnedRallyPlanner, error) {
	frame, err := prepareOwnedResourceFrame(ctx, projection)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(frame.roster.Agents))
	for _, agent := range frame.roster.Agents {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		ids = append(ids, agent.Agent.ID)
	}
	observed, err := observeOwnedRallyAgents(ctx, projection, frame, ids)
	if err != nil {
		return nil, err
	}
	var geography rallyContinents
	if projection.Rules.NativeConnectivity != nil {
		geography, err = ObserveStrategicGeography(ctx, projection)
	} else {
		snapshot, e := ObserveAnalysisGeography(ctx, projection, 1)
		if e != nil {
			return nil, e
		}
		geography, err = retail.NewObservedGeography(ctx, snapshot.Grid, snapshot.Cells)
	}
	if err != nil {
		return nil, err
	}
	planner := &OwnedRallyPlanner{grid: observed.Grid, agents: make(map[string]ownedRallyAgentFacts, len(observed.Agents)), positions: make(map[string]retail.RallyPosition, len(projection.Tiles)), geography: geography}
	for index, agent := range observed.Agents {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if agent.ID != frame.roster.Agents[index].Agent.ID {
			return nil, fmt.Errorf("prepared rally resource/strength identity mismatch")
		}
		planner.agents[agent.ID] = ownedRallyAgentFacts{agent: cloneRallyAgent(agent), strength: frame.roster.Agents[index].Agent.Strength}
	}
	for _, tile := range projection.Tiles {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		x, okx := observerCoordinate(tile.X, projection.World.MinX, projection.World.Width)
		y, oky := observerCoordinate(tile.Y, projection.World.MinY, projection.World.Height)
		if !okx || !oky {
			return nil, fmt.Errorf("rally target coordinate outside pinned geometry")
		}
		planner.positions[tile.ID] = retail.RallyPosition{X: x, Y: y, Known: true}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return planner, nil
}

// Assess retains exact historical commitment order and actual summed native
// strength, not a foreign/global strategic fallback. A connecting observed path
// proves same continent; separate partial components do NOT prove different.
func (p *OwnedRallyPlanner) Assess(ctx context.Context, committedIDs []string, targetTileID string, needed retail.GoalStrengthObservation) (result OwnedRallyEligibility, err error) {
	defer func() {
		if err == nil && ctx != nil {
			if cancelled := ctx.Err(); cancelled != nil {
				result = OwnedRallyEligibility{}
				err = cancelled
			}
		}
	}()
	if ctx == nil || p == nil {
		return OwnedRallyEligibility{}, fmt.Errorf("rally eligibility requires context/prepared snapshot")
	}
	if err := ctx.Err(); err != nil {
		return OwnedRallyEligibility{}, err
	}
	if !ownObservationID(targetTileID) || len(committedIDs) > len(p.agents) {
		return OwnedRallyEligibility{}, fmt.Errorf("invalid/oversized rally goal query")
	}
	result.Observation.Grid = p.grid
	terrain := make([]retail.RallyTerrainAgent, 0, len(committedIDs))
	seen := make(map[string]bool, len(committedIDs))
	target := p.positions[targetTileID]
	var targetLand *bool
	var destination retail.ObservedContinent
	destinationKnown := false
	if target.Known {
		destination, destinationKnown = p.geography.Continent(target.X, target.Y)
		if destinationKnown {
			value := destination.Land
			targetLand = &value
		}
	}
	for _, id := range committedIDs {
		if err := ctx.Err(); err != nil {
			return OwnedRallyEligibility{}, err
		}
		fact, present := p.agents[id]
		if !present || seen[id] {
			return OwnedRallyEligibility{}, fmt.Errorf("foreign/missing/duplicate rally query actor")
		}
		seen[id] = true
		agent := cloneRallyAgent(fact.agent)
		result.Observation.Agents = append(result.Observation.Agents, agent)
		result.Current, err = result.Current.Add(fact.strength)
		if err != nil {
			return OwnedRallyEligibility{}, err
		}
		current := retail.RallyTerrainAgent{}
		if agent.Position.Known {
			continent, known := p.geography.Continent(agent.Position.X, agent.Position.Y)
			if known {
				value := continent.Land
				current.Land = &value
				if destinationKnown {
					if continent.ID == destination.ID {
						current.SameContinent = retail.RallyDecision{Value: true, Known: true}
					} else if continent.Complete && destination.Complete {
						current.SameContinent = retail.RallyDecision{Known: true}
					}
				}
			}
		}
		terrain = append(terrain, current)
	}
	result.Observation.Assessment, err = retail.AssessRallyCompletion(ctx, p.grid, result.Observation.Agents)
	if err != nil {
		return OwnedRallyEligibility{}, err
	}
	result.Allowed, err = retail.AssessRallyPermission(ctx, targetLand, terrain)
	if err != nil {
		return OwnedRallyEligibility{}, err
	}
	result.TooExpensive, err = retail.AssessRallyCost(ctx, result.Current.Agents, result.Current.Value, needed)
	if err != nil {
		return OwnedRallyEligibility{}, err
	}
	return result, nil
}
