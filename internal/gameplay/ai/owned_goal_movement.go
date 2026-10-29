package ai

import (
	"context"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// OwnedCityGarrison is an explicitly observed/derived source-cache frame, not a
// second city authority. The actual producer must bind it to this own snapshot;
// missing native current/needed/bonus data remains unavailable, never inferred
// from lossy combat percentages or a foreign city's private state.
type OwnedCityGarrison struct {
	Identity        ControllerIdentity
	Revision        int64
	Turn            int
	CityID          string
	Current, Needed retail.GarrisonObservation
	DefenderBonus   *float64
}
type ownedGarrisonAgent struct {
	tile               string
	class              retail.Class
	ground             *bool
	defenders, defense int64
}
type OwnedGoalMovementPlanner struct {
	identity ControllerIdentity
	revision int64
	turn     int
	cities   map[string]string
	bonuses  map[string]float64
	agents   map[string]ownedGarrisonAgent
	route    *OwnedRoutePlanner
}
type OwnedGoalMovementDecision struct {
	OwnedMovementDecision
	Identity ControllerIdentity
	Revision int64
	Turn     int
	CityID   string
	Garrison retail.GarrisonDeparture // proposed update ONLY when a real move is emitted
}

func NewOwnedGoalMovementPlanner(ctx context.Context, input ControllerInput) (*OwnedGoalMovementPlanner, error) {
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return nil, err
	}
	if len(input.Projection.Cities) > retail.MaxAnalysisGridCells {
		return nil, fmt.Errorf("own garrison city roster exceeds bound")
	}
	frame, err := prepareOwnedResourceFrame(ctx, input.Projection)
	if err != nil {
		return nil, err
	}
	route, err := newOwnedRoutePlanner(ctx, input.Projection, frame)
	if err != nil {
		return nil, err
	}
	planner := &OwnedGoalMovementPlanner{identity: input.Identity(), revision: input.Projection.Revision, turn: input.Projection.Turn, cities: make(map[string]string), bonuses: make(map[string]float64), agents: make(map[string]ownedGarrisonAgent, len(frame.roster.Agents)), route: route}
	seenCities := make(map[string]bool)
	for _, city := range input.Projection.Cities {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if city.OwnerID != input.Projection.ViewerPlayerID {
			continue
		}
		if city.Stale || !ownObservationID(city.ID) || !ownObservationID(city.TileID) || seenCities[city.ID] || planner.cities[city.TileID] != "" {
			return nil, fmt.Errorf("incomplete/duplicate current own garrison city")
		}
		seenCities[city.ID] = true
		planner.cities[city.TileID] = city.ID
		if city.DefenderBonus != nil {
			if math.IsNaN(*city.DefenderBonus) || math.IsInf(*city.DefenderBonus, 0) {
				return nil, fmt.Errorf("invalid current own native defender bonus")
			}
			planner.bonuses[city.ID] = *city.DefenderBonus
		}
	}
	for _, agent := range frame.roster.Agents {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		defense := agent.Agent.Strength.Defense
		if !finiteOwnedGoalDefense(defense) {
			return nil, fmt.Errorf("invalid nonintegral own garrison army defense")
		}
		fact := ownedGarrisonAgent{tile: agent.TileID, class: agent.Agent.Class, defenders: agent.Agent.Strength.Defenders, defense: int64(defense)}
		possible := rules.NativeMoveLand | rules.NativeMoveMountain
		known := true
		// ArmyData::GetMovementType is TOP-LEVEL INTERSECTION, not cargo BID OR,
		// public gameplay Domain, guessed Land or a type's optional default profile.
		for _, id := range agent.UnitIDs {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			profile := frame.definitions[frame.own[id].TypeID].Mobility
			if profile == nil {
				known = false
				continue
			}
			possible &= profile.Movement
		}
		if known || possible == 0 {
			value := possible != 0
			fact.ground = &value
		}
		planner.agents[agent.Agent.ID] = fact
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return planner, nil
}
func finiteOwnedGoalDefense(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0) && value >= 0 && value <= float64(maxExactOwnedStrength) && math.Trunc(value) == value
}

// Plan supplies ACTUAL admitted own class/base defense/current HP/native ground
// facts, gates NeededForGarrison, then delegates full-route fuel/current budget
// execution to the existing ordinary movement adapter. Preparing a proposal is
// not accepting it: only the next accepted ordinary command/work may commit it.
func (p *OwnedGoalMovementPlanner) Plan(ctx context.Context, agentID, targetID string, cache *OwnedCityGarrison) (result OwnedGoalMovementDecision, err error) {
	defer func() {
		if err == nil && ctx != nil {
			if cancelled := ctx.Err(); cancelled != nil {
				result = OwnedGoalMovementDecision{}
				err = cancelled
			}
		}
	}()
	if ctx == nil || p == nil {
		return OwnedGoalMovementDecision{}, fmt.Errorf("goal movement requires context/prepared own snapshot")
	}
	if err := ctx.Err(); err != nil {
		return OwnedGoalMovementDecision{}, err
	}
	agent, present := p.agents[agentID]
	if !present || !ownObservationID(targetID) {
		return OwnedGoalMovementDecision{}, fmt.Errorf("goal movement requester/target is not admitted")
	}
	cityID := p.cities[agent.tile]
	if cache != nil && (cache.Identity != p.identity || cache.Revision != p.revision || cache.Turn != p.turn || cache.CityID != cityID || cityID == "") {
		return OwnedGoalMovementDecision{}, fmt.Errorf("foreign/stale/mismatched own garrison cache frame")
	}
	city, same := cityID != "", agent.tile == targetID
	class := agent.class
	count, defense := agent.defenders, agent.defense
	facts := retail.GarrisonDepartureFacts{CityPresent: &city, GroundMovement: agent.ground, SamePosition: &same, Class: &class, DefenseCount: &count, DefenseStrength: &defense}
	bonus, nativeBonusKnown := p.bonuses[cityID]
	if nativeBonusKnown {
		facts.CityDefenderBonus = &bonus
	}
	if cache != nil {
		facts.Current = cache.Current
		facts.Needed = cache.Needed
		if cache.DefenderBonus != nil {
			if nativeBonusKnown && *cache.DefenderBonus != bonus {
				return OwnedGoalMovementDecision{}, fmt.Errorf("cached garrison bonus contradicts actual current native city fact")
			}
			bonus := *cache.DefenderBonus
			facts.CityDefenderBonus = &bonus
		}
	}
	departure, err := retail.AssessGarrisonDeparture(ctx, facts)
	if err != nil {
		return OwnedGoalMovementDecision{}, err
	}
	result = OwnedGoalMovementDecision{Identity: p.identity, Revision: p.revision, Turn: p.turn, CityID: cityID, Garrison: departure}
	if !departure.Required.Known {
		return result, nil
	}
	if departure.Required.Value {
		result.OwnedMovementDecision = OwnedMovementDecision{Known: true, Status: retail.TaskFailed}
		return result, nil
	}
	result.OwnedMovementDecision, err = p.route.Plan(ctx, agentID, targetID)
	if err != nil {
		return OwnedGoalMovementDecision{}, err
	}
	if result.Command == nil {
		result.Garrison.Update = nil
	}
	return result, nil
}
