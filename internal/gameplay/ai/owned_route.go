package ai

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

type OwnedMovementDecision struct {
	Command        *Candidate
	Status         retail.TaskStatus
	Known, Arrives bool
	Path           []string // full owned forecast, not an executable future budget
}
type ownedRouteAgent struct {
	tile                    string
	space                   bool
	members                 []visibility.UnitProjection
	definitionFuel          []int
	capacityKnown, immobile bool
}

// OwnedRoutePlanner owns a current viewer snapshot. It emits only ordinary
// exact affordable prefix commands after full known-route fuel checks; it has
// no IO, canonical resource, task-memory or foreign-pool authority.
type OwnedRoutePlanner struct {
	navigation     *visibility.MovementPlanner
	agents         map[string]ownedRouteAgent
	tiles          map[string]visibility.TileProjection
	version        int
	planningStatus string
}

func NewOwnedRoutePlanner(ctx context.Context, projection visibility.Projection) (*OwnedRoutePlanner, error) {
	frame, err := prepareOwnedResourceFrame(ctx, projection)
	if err != nil {
		return nil, err
	}
	return newOwnedRoutePlanner(ctx, projection, frame)
}
func newOwnedRoutePlanner(ctx context.Context, projection visibility.Projection, frame ownedResourceFrame) (*OwnedRoutePlanner, error) {
	if projection.World == nil || projection.World.Width <= 0 || projection.World.Height <= 0 || projection.World.Width > visibility.MaxFutureRouteCells/projection.World.Height || projection.Rules.Movement == nil || !projection.Rules.Movement.Configured || projection.Rules.Movement.RetailMovementVersion != 1 || len(projection.Tiles) > visibility.MaxFutureRouteCells {
		return nil, fmt.Errorf("owned movement tasks require supported current native movement facts")
	}
	result := &OwnedRoutePlanner{agents: make(map[string]ownedRouteAgent, len(frame.roster.Agents)), tiles: make(map[string]visibility.TileProjection, len(projection.Tiles)), version: 1, planningStatus: projection.PlanningStatus}
	for _, tile := range projection.Tiles {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !ownObservationID(tile.ID) {
			return nil, fmt.Errorf("invalid owned route tile identity")
		}
		if _, duplicate := result.tiles[tile.ID]; duplicate {
			return nil, fmt.Errorf("duplicate owned route tile")
		}
		copy := visibility.TileProjection{ID: tile.ID, X: tile.X, Y: tile.Y, Stale: tile.Stale}
		if tile.Planning != nil {
			copy.Planning = &visibility.TilePlanning{Cost: tile.Planning.Cost}
		}
		result.tiles[tile.ID] = copy
	}
	for _, agent := range frame.roster.Agents {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		owned := ownedRouteAgent{tile: agent.TileID, space: agent.InSpace, capacityKnown: true}
		for _, id := range agent.UnitIDs {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			unit := frame.own[id]
			definition := frame.definitions[unit.TypeID]
			if unit.Movement < 0 || unit.MaxMovement < 0 || definition.Movement < 0 {
				return nil, fmt.Errorf("invalid owned movement capacity")
			}
			owned.capacityKnown = owned.capacityKnown && unit.MaxMovement > 0
			owned.immobile = owned.immobile || definition.Movement == 0
			copy := visibility.UnitProjection{ID: unit.ID, TypeID: unit.TypeID, OwnerID: unit.OwnerID, TileID: unit.TileID, ArmyID: unit.ArmyID, Domain: unit.Domain, Movement: unit.Movement, MaxMovement: unit.MaxMovement}
			if unit.FirstMove != nil {
				value := *unit.FirstMove
				copy.FirstMove = &value
			}
			if unit.Fuel != nil {
				fuel := *unit.Fuel
				copy.Fuel = &fuel
			}
			owned.members = append(owned.members, copy)
			owned.definitionFuel = append(owned.definitionFuel, frame.definitions[unit.TypeID].MaxFuel)
		}
		result.agents[agent.Agent.ID] = owned
	}
	result.navigation = visibility.NewMovementPlanner(projection)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return result, nil
}
func (p *OwnedRoutePlanner) fuelFeasible(ctx context.Context, agent ownedRouteAgent, path []string) (retail.GoalDecision, error) {
	unknown := false
	for index, member := range agent.members {
		if err := ctx.Err(); err != nil {
			return retail.GoalDecision{}, err
		}
		if member.Fuel == nil {
			unknown = unknown || agent.definitionFuel[index] > 0
			continue
		}
		remaining := int64(member.Fuel.Remaining)
		for _, id := range path {
			if err := ctx.Err(); err != nil {
				return retail.GoalDecision{}, err
			}
			cost := int64(engine.UnitStepCost(p.version, member.Domain, p.tiles[id].Planning.Cost))
			if cost < 1 {
				return retail.GoalDecision{}, fmt.Errorf("invalid owned path fuel step")
			}
			if remaining < cost {
				return retail.GoalDecision{Known: true}, nil
			}
			remaining -= cost
		}
	}
	if unknown {
		return retail.GoalDecision{}, nil
	}
	return retail.GoalDecision{Value: true, Known: true}, nil
}
func (p *OwnedRoutePlanner) currentPrefix(ctx context.Context, agent ownedRouteAgent, path []string) ([]string, error) {
	remaining := make([]int, len(agent.members))
	first := make([]*bool, len(agent.members))
	scratch := make([]int, len(agent.members))
	spent := false
	for index, member := range agent.members {
		remaining[index] = member.Movement
		first[index] = member.FirstMove
	}
	for step, id := range path {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for index, member := range agent.members {
			next, ok := engine.MovementRemaining(remaining[index], engine.UnitStepCost(p.version, member.Domain, p.tiles[id].Planning.Cost), first[index])
			if !ok {
				return path[:step], nil
			}
			scratch[index] = next
		}
		copy(remaining, scratch)
		for index := range first {
			first[index] = &spent
		}
	}
	return path, nil
}

// Plan is the movement portion of a source task, not complete goal execution.
// Caller persists source progress only with the returned ordinary command and
// reprojects at every accepted revision; missing current intelligence emits no
// command. Goal transport/rally/target actions stay with their own task phases.
func (p *OwnedRoutePlanner) Plan(ctx context.Context, agentID, targetID string) (decision OwnedMovementDecision, err error) {
	// Every pure early/complete/failed result must still honor cancellation;
	// no canceled task result may be checkpointed as successful progress.
	defer func() {
		if err == nil && ctx != nil {
			if cancelled := ctx.Err(); cancelled != nil {
				decision = OwnedMovementDecision{}
				err = cancelled
			}
		}
	}()
	if ctx == nil {
		return OwnedMovementDecision{}, fmt.Errorf("owned route query requires context")
	}
	if err := ctx.Err(); err != nil {
		return OwnedMovementDecision{}, err
	}
	if p == nil {
		return OwnedMovementDecision{}, fmt.Errorf("owned route context unavailable")
	}
	agent, owned := p.agents[agentID]
	if !owned {
		return OwnedMovementDecision{}, fmt.Errorf("movement requester is not an owned schedulable resource")
	}
	if agent.space {
		return OwnedMovementDecision{Known: true, Status: retail.TaskFailed}, nil
	}
	if agent.tile == targetID {
		return OwnedMovementDecision{Known: true, Status: retail.TaskComplete, Arrives: true}, nil
	}
	if p.planningStatus == visibility.PlanningStatusQueued || p.planningStatus == visibility.PlanningStatusClosed {
		return OwnedMovementDecision{Known: true, Status: retail.TaskAlreadyMoved}, nil
	}
	if agent.immobile {
		return OwnedMovementDecision{Known: true, Status: retail.TaskFailed}, nil
	}
	if !agent.capacityKnown {
		return OwnedMovementDecision{}, nil
	}
	target, known := p.tiles[targetID]
	origin, originKnown := p.tiles[agent.tile]
	if !known || !originKnown || target.Stale || origin.Stale || target.Planning == nil || origin.Planning == nil {
		return OwnedMovementDecision{}, nil
	}
	path, err := p.navigation.PlanRouteForAI(ctx, agent.members[0].ID, targetID)
	if err != nil {
		if ctx.Err() != nil {
			return OwnedMovementDecision{}, ctx.Err()
		}
		return OwnedMovementDecision{Known: true, Status: retail.TaskFailed}, nil
	}
	fuel, err := p.fuelFeasible(ctx, agent, path)
	if err != nil {
		return OwnedMovementDecision{}, err
	}
	if !fuel.Known {
		return OwnedMovementDecision{}, nil
	}
	if !fuel.Value {
		return OwnedMovementDecision{Known: true, Status: retail.TaskFailed, Path: path}, nil
	}
	prefix, err := p.currentPrefix(ctx, agent, path)
	if err != nil {
		return OwnedMovementDecision{}, err
	}
	if len(prefix) == 0 {
		return OwnedMovementDecision{Known: true, Status: retail.TaskAlreadyMoved, Path: path}, nil
	}
	payload, err := json.Marshal(struct {
		UnitID string   `json:"unit_id"`
		Path   []string `json:"path"`
	}{UnitID: agent.members[0].ID, Path: prefix})
	if err != nil {
		return OwnedMovementDecision{}, err
	}
	if err := ctx.Err(); err != nil {
		return OwnedMovementDecision{}, err
	}
	return OwnedMovementDecision{Known: true, Status: retail.TaskInProgress, Arrives: len(prefix) == len(path), Path: path, Command: &Candidate{Type: engine.CommandMoveUnit, EntityID: agent.members[0].ID, TargetID: prefix[len(prefix)-1], Payload: payload}}, nil
}
