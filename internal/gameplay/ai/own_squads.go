package ai

import (
	"context"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

// ObserveOwnedSquads keeps source scheduler grouping separate from canonical
// gameplay armies. Prior MUST come from the admitted actor/game/pin-bound
// schedule; ReconcileSchedule remains the identity/graph/strength gate. This
// pure observation adapter is not independent durable grouping authority.
// Reset execution only at the declared source Reset_Squad_Execution boundary.
func ObserveOwnedSquads(ctx context.Context, snapshot OwnedArmyObservation, prior []retail.AllocationSquad, resetExecution bool) ([]retail.AllocationSquad, error) {
	if ctx == nil {
		return nil, fmt.Errorf("owned squad observation requires context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !ownObservationID(snapshot.PlayerID) || snapshot.Revision < 0 || snapshot.Turn < 0 || len(snapshot.Agents) > retail.MaxAnalysisGridCells || len(prior) > retail.MaxAnalysisGridCells {
		return nil, fmt.Errorf("invalid owned squad observation frame")
	}
	agents := make(map[string]retail.AllocationAgent, len(snapshot.Agents))
	members := make(map[string]bool)
	for _, observed := range snapshot.Agents {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		agent := observed.Agent
		if observed.Kind != "unit" && observed.Kind != "army" || !ownObservationID(observed.EntityID) || agent.ID != observed.Kind+":"+observed.EntityID || agent.Dead || len(observed.UnitIDs) == 0 || agent.Strength.Agents != int64(len(observed.UnitIDs)) || observed.Kind == "unit" && (len(observed.UnitIDs) != 1 || observed.UnitIDs[0] != observed.EntityID) {
			return nil, fmt.Errorf("invalid observed own army resource")
		}
		if _, duplicate := agents[agent.ID]; duplicate {
			return nil, fmt.Errorf("duplicate observed own army resource")
		}
		agents[agent.ID] = agent
		for _, id := range observed.UnitIDs {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if !ownObservationID(id) || members[id] {
				return nil, fmt.Errorf("missing/repeated owned member reference")
			}
			members[id] = true
		}
		for _, id := range observed.CargoIDs {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if !ownObservationID(id) || members[id] {
				return nil, fmt.Errorf("missing/repeated owned cargo reference")
			}
			members[id] = true
		}
	}
	seenSquads := make(map[string]bool, len(prior))
	seenAgents := make(map[string]bool)
	placed := make(map[string]bool)
	result := make([]retail.AllocationSquad, 0, len(prior))
	for _, squad := range prior {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !ownObservationID(squad.ID) || seenSquads[squad.ID] {
			return nil, fmt.Errorf("invalid/duplicate prior owned squad")
		}
		seenSquads[squad.ID] = true
		current := retail.AllocationSquad{ID: squad.ID}
		for _, old := range squad.Agents {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if !ownObservationID(old.ID) || seenAgents[old.ID] {
				return nil, fmt.Errorf("invalid/duplicate prior owned army reference")
			}
			seenAgents[old.ID] = true
			agent, alive := agents[old.ID]
			if !alive {
				continue
			}
			if !resetExecution {
				agent.Executable = old.Executable
			}
			current.Agents = append(current.Agents, agent)
			placed[agent.ID] = true
		}
		if len(current.Agents) > 0 {
			result = append(result, current)
		}
	}
	for _, observed := range snapshot.Agents {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		agent := observed.Agent
		if placed[agent.ID] {
			continue
		}
		id := "squad:" + agent.ID
		if seenSquads[id] {
			return nil, fmt.Errorf("new owned squad ID collides with prior grouping")
		}
		seenSquads[id] = true
		placed[agent.ID] = true
		result = append(result, retail.AllocationSquad{ID: id, Agents: []retail.AllocationAgent{agent}})
	}
	return result, nil
}
