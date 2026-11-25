package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/governorpolicy"
)

// Actual FillEmptyBuildQueues after ComputeDesiredUnits. Currently the rank
// reader is joined for the actual OWN singleton only (AI-001/016 corrected),
// not an inferred foreign/global maximum. Busy queues remain untouched.
// Use the owner's Map snapshot for this Begin, never a global city census.
// Old singleton snapshots attest tied ranges without storing absolute metrics.
func nativeSourceProductionRanks(cursor *NativeParticipantCursor, cityID string) (retail.CityRanks, bool) {
	if cursor == nil || cursor.SourceRound == nil || cursor.MapAnalysis == nil || cityID == "" {
		return retail.CityRanks{}, false
	}
	m := cursor.MapAnalysis
	if m.Callback.Actor != cursor.PlayerID || m.Callback.PlayerRound != *cursor.SourceRound || m.Callback.ParticipantInvocation != cursor.Invocation {
		return retail.CityRanks{}, false
	}
	if m.OwnCityRanks == nil {
		return retail.CityRanks{}, m.SingletonRankCityID == cityID
	}
	return m.ObservedOwnCityRanks(cityID)
}

func (s *nativeSourceResolutionSession) fillNativeSourceEmptyQueues(input retail.GovernorDemandInput, demand *retail.GovernorDemand) error {
	empty := false
	for _, facts := range input.Cities {
		c, known := cityByID(*s.state, facts.ID)
		if !known {
			return ErrNativeSourceFrameUnavailable
		}
		empty = empty || len(c.Queue) == 0
	}
	if !empty {
		return nil
	}
	player, _ := playerByIDValue(*s.state, s.actor)
	cursor, err := nativeParticipantCursorFor(*s.state, s.actor, s.runtime)
	if err != nil {
		return err
	}
	program, err := s.runtime.NativeController.Program()
	if err != nil {
		return err
	}
	_, strategy, err := program.AdvanceRetainedStrategy(cursor.CurrentStrategy, nil)
	if err != nil {
		return err
	}
	policy, err := governorpolicy.CompileOriginalGovernorBuildPolicy(s.ctx, program, strategy)
	if err != nil {
		return err
	}
	for _, facts := range input.Cities {
		city, known := cityByID(*s.state, facts.ID)
		if !known {
			return ErrNativeSourceFrameUnavailable
		}
		if len(city.Queue) > 0 {
			continue
		}
		ranks, ok := nativeSourceProductionRanks(cursor, city.ID)
		if !ok {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		inspector := &Inspector{state: *s.state, runtime: s.runtime}
		options := inspector.productionOptions(city.ID, s.actor, true, false)
		if options == nil || options.Status != "complete" {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		allowed := map[string]ProductionItem{}
		for _, item := range options.Items {
			allowed[item.ID] = item
		}
		build := retail.CityBuildInput{Inventory: input, Demand: *demand, City: retail.GovernorBuildContext{Robot: player.Controller == ControllerAI, AdjacentOcean: cityIsCoastal(*s.state, *city, s.runtime), GarrisonComplete: demand.GarrisonComplete[city.ID], GarrisonUnitTypeIDs: facts.GarrisonUnitTypeIDs}, Full: stackCount(*s.state, city.TileID) >= maxArmySize}
		for _, unit := range input.Units {
			_, legal := allowed[unit.ID]
			build.City.Availability = append(build.City.Availability, retail.BuildAvailability{ID: unit.ID, Player: unit.PlayerCanBuild, City: legal})
		}
		for _, p := range s.runtime.Production {
			_, legal := allowed[p.ID]
			availability := retail.BuildAvailability{ID: p.ID, Player: legal, City: legal}
			switch p.Kind {
			case ProductionBuilding:
				build.Buildings = append(build.Buildings, availability)
			case ProductionWonder:
				build.Wonders = append(build.Wonders, availability)
			case ProductionInfrastructure:
				build.CanInfrastructure = legal
			case ProductionCapitalization:
				build.CanCapitalization = legal
			}
		}
		decision, err := policy.ChooseCityBuild(build, ranks)
		if err != nil {
			return err
		}
		if player.Controller != ControllerAI && !city.NativeEconomy.TurnState.UseGovernor {
			continue
		}
		choice := decision.Choice
		if choice.Kind == "" {
			continue
		} // AI-012: no legal choice, not invalid record0
		item, known := allowed[choice.ItemID]
		if choice.Kind == ProductionInfrastructure || choice.Kind == ProductionCapitalization {
			for _, candidate := range options.Items {
				if candidate.Kind == choice.Kind {
					item, known = candidate, true
					break
				}
			}
		}
		if !known || item.Kind != choice.Kind {
			return ErrNativeSourceFrameUnavailable
		}
		if err = queueProduction(s.state, s.actor, QueueProductionPayload{CityID: city.ID, Item: item}, s.runtime); err != nil {
			return err
		}
		if choice.Kind == ProductionUnit && choice.Role < retail.UnitRoleCount {
			demand.Roles[choice.Role].Desired--
		}
	}
	return nil
}
