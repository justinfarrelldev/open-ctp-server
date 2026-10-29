package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

type OwnedGovernorProductionDecision struct {
	Command *Candidate
	Known   bool
}

// PlanOwnedGovernorProduction admits a native typed choice through the ACTUAL
// current owned city's ordinary eligible catalog. This is the normal empty-queue
// branch only: first-turn-of-war clear/replacement requires explicit orchestration.
// Preparing a command does not debit source demand, insert a queue or build units.
func PlanOwnedGovernorProduction(ctx context.Context, input ControllerInput, cityID string, decision OriginalGovernorBuildDecision) (result OwnedGovernorProductionDecision, err error) {
	defer func() {
		if err == nil && ctx != nil {
			if canceled := ctx.Err(); canceled != nil {
				result = OwnedGovernorProductionDecision{}
				err = canceled
			}
		}
	}()
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return result, err
	}
	if decision.CatalogHash != input.CatalogHash || !ownObservationID(cityID) {
		return result, fmt.Errorf("foreign/unbound governor choice or city")
	}
	var city *visibility.CityProjection
	for i := range input.Projection.Cities {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		candidate := &input.Projection.Cities[i]
		if candidate.ID == cityID {
			if city != nil {
				return result, fmt.Errorf("duplicate governor city")
			}
			city = candidate
		}
	}
	if city == nil || city.OwnerID != input.Projection.ViewerPlayerID || city.Stale {
		return result, fmt.Errorf("governor command requires a current owned city")
	}
	if len(city.Queue) > 0 {
		return OwnedGovernorProductionDecision{Known: true}, nil
	}
	choice := decision.Choice
	if choice.Kind == "" {
		return OwnedGovernorProductionDecision{Known: true}, nil
	}
	conversion := false
	switch choice.Kind {
	case engine.ProductionUnit:
		if choice.Role < 0 || choice.Role >= retail.UnitRoleCount || choice.ItemID == "" {
			return result, fmt.Errorf("governor unit choice lacks source role/type")
		}
	case engine.ProductionBuilding, engine.ProductionWonder:
		if choice.ItemID == "" {
			return result, fmt.Errorf("governor city item unavailable")
		}
	case engine.ProductionInfrastructure, engine.ProductionCapitalization:
		conversion = true
	default:
		return result, fmt.Errorf("unsupported native governor production kind")
	}
	options := city.ProductionOptions
	if options == nil || options.Status != "complete" {
		return result, nil
	}
	if options.Revision != input.Projection.Revision || options.CityID != cityID || options.ContentHash != input.RulesHash || options.Operation != "append" {
		return result, fmt.Errorf("stale/foreign/incompatible governor eligibility")
	}
	var selected *engine.ProductionItem
	for i := range options.Items {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		item := &options.Items[i]
		if item.Kind != choice.Kind || !conversion && !strings.EqualFold(item.ID, choice.ItemID) {
			continue
		}
		if selected != nil {
			return result, fmt.Errorf("ambiguous native production identity/conversion")
		}
		selected = item
	}
	if selected == nil {
		return OwnedGovernorProductionDecision{Known: true}, nil
	}
	payload, err := json.Marshal(engine.QueueProductionPayload{CityID: cityID, Item: *selected})
	if err != nil {
		return result, err
	}
	return OwnedGovernorProductionDecision{Known: true, Command: &Candidate{Type: engine.CommandQueueProduction, EntityID: cityID, TargetID: selected.ID, Payload: payload}}, nil
}
