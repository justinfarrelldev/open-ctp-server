package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/governorpolicy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Use the ordinary switch operation: validate the owner-begin baseline,
// apply stock retention once, and preserve the identities of later orders.
func nativeGovernorChangeCurrent(city City, itemID string) EditProductionPayload {
	entries := []QueueSelection{{ItemID: itemID}}
	for i := 1; i < len(city.Queue); i++ {
		entries = append(entries, QueueSelection{EntryID: city.Queue[i].EntryID})
	}
	return EditProductionPayload{CityID: city.ID, Operation: "change-current", QueueVersion: rules.ProductionQueuePolicyVersion, Entries: entries}
}

// Compute demand before wartime queue replacement; preserve already paid fronts.
func (s *nativeSourceResolutionSession) fillNativeSourceEmptyQueues(input retail.GovernorDemandInput, demand *retail.GovernorDemand, ranks map[string]retail.CityRanks) error {
	player, _ := playerByIDValue(*s.state, s.actor)
	if len(input.Cities) == 0 {
		return nil
	}
	if player.Controller == ControllerHuman {
		for _, facts := range input.Cities {
			c, _ := cityByID(*s.state, facts.ID)
			if err := fillGovernorQueue(s.state, c, s.runtime); err != nil {
				return err
			}
		}
		return nil
	}
	first, err := nativeSourceFirstTurnOfWar(*s.state, s.actor, s.runtime)
	if err != nil {
		return err
	}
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
		replace := len(city.Queue) > 0 && first && sourceProductionQueuePolicy(s.runtime) && city.PaidRush == nil && city.NativeEconomy.TurnState.PendingAIRush == nil
		if len(city.Queue) > 0 && !replace {
			continue
		}
		inspector := &Inspector{state: *s.state, runtime: s.runtime}
		options := inspector.productionOptions(city.ID, s.actor, true, replace)
		if options == nil || options.Status != "complete" {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		allowed := map[string]ProductionItem{}
		for _, item := range options.Items {
			allowed[item.ID] = item
		}
		if replace {
			for _, queued := range city.Queue[1:] {
				if queued.Kind != ProductionUnit {
					delete(allowed, queued.ID)
				}
			}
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
		decision, err := policy.ChooseCityBuild(build, ranks[city.ID])
		if err != nil {
			return err
		}

		choice := decision.Choice
		if choice.Kind == "" {
			continue
		} // AI-012: no legal choice, not invalid record0
		item, known := allowed[choice.ItemID]
		if choice.Kind == ProductionInfrastructure || choice.Kind == ProductionCapitalization {
			for _, candidate := range options.Items {
				if _, legal := allowed[candidate.ID]; legal && candidate.Kind == choice.Kind {
					item, known = candidate, true
					break
				}
			}
		}
		if !known || item.Kind != choice.Kind {
			return ErrNativeSourceFrameUnavailable
		}
		if replace {
			if city.Queue[0].ID == item.ID {
				continue
			}
			if err = editProduction(s.state, s.actor, nativeGovernorChangeCurrent(*city, item.ID), s.runtime); err != nil {
				return err
			}
		} else if err = queueProduction(s.state, s.actor, QueueProductionPayload{CityID: city.ID, Item: item}, s.runtime); err != nil {
			return err
		}
		if choice.Kind == ProductionUnit && choice.Role < retail.UnitRoleCount {
			demand.Roles[choice.Role].Desired--
			// Settler selection consumes Maximum rather than Desired. The next
			// city's pass must not allocate the same remaining site again.
			if choice.Role == retail.RoleSettler && demand.Roles[choice.Role].Maximum > 0 {
				demand.Roles[choice.Role].Maximum--
			}
		}
	}
	return nil
}
