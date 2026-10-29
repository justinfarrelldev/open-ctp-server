package ai

import (
	"context"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

// ObserveOwnedCityGarrisons implements ComputeCityGarrisons for a fixed actual
// owner snapshot and explicitly observed threat frame. It constructs facts,
// never an independently mutable canonical city cache. Native source resets
// current values, ignores armies with orders/positive transport capacity, then
// adds each army's OWN defense with compound truncation before the city sum.
func ObserveOwnedCityGarrisons(ctx context.Context, input ControllerInput, policy *retail.CityGarrisonPolicy, threats map[string]retail.GarrisonThreatObservation) (result []OwnedCityGarrison, err error) {
	defer func() {
		if err == nil && ctx != nil {
			if cancelled := ctx.Err(); cancelled != nil {
				result = nil
				err = cancelled
			}
		}
	}()
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return nil, err
	}
	if len(input.Projection.Cities) > retail.MaxAnalysisGridCells || len(input.Projection.MovementOrders) > retail.MaxAnalysisGridCells || len(threats) > retail.MaxAnalysisGridCells {
		return nil, fmt.Errorf("own garrison observation frame exceeds bound")
	}
	if _, err := retail.ComputeNeededCityGarrison(ctx, policy, 0, retail.GarrisonThreatObservation{}); err != nil {
		return nil, err
	}
	frame, err := prepareOwnedResourceFrame(ctx, input.Projection)
	if err != nil {
		return nil, err
	}
	byCity := make(map[string]int)
	byTile := make(map[string]int)
	for _, city := range input.Projection.Cities {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if city.OwnerID != input.Projection.ViewerPlayerID {
			continue
		}
		if city.Stale || !ownObservationID(city.ID) || !ownObservationID(city.TileID) || city.Population <= 0 || int64(city.Population) > math.MaxInt32 {
			return nil, fmt.Errorf("incomplete current owned city garrison facts")
		}
		if _, duplicate := byCity[city.ID]; duplicate {
			return nil, fmt.Errorf("duplicate own garrison city")
		}
		if _, duplicate := byTile[city.TileID]; duplicate {
			return nil, fmt.Errorf("duplicate own garrison city position")
		}
		slaves := int64(city.Specialists["POP_SLAVE"])
		if slaves < 0 || slaves > int64(city.Population) {
			return nil, fmt.Errorf("invalid actual owned slave population")
		}
		needed, err := retail.ComputeNeededCityGarrison(ctx, policy, slaves, threats[city.ID])
		if err != nil {
			return nil, err
		}
		entry := OwnedCityGarrison{Identity: input.Identity(), Revision: input.Projection.Revision, Turn: input.Projection.Turn, CityID: city.ID, Current: retail.GarrisonObservation{Known: true}, Needed: needed}
		if city.DefenderBonus != nil {
			bonus := *city.DefenderBonus
			if math.IsNaN(bonus) || math.IsInf(bonus, 0) {
				return nil, fmt.Errorf("invalid current native own city defender bonus")
			}
			entry.DefenderBonus = &bonus
		}
		byCity[city.ID] = len(result)
		byTile[city.TileID] = len(result)
		result = append(result, entry)
	}
	for id := range threats {
		if _, own := byCity[id]; !own {
			return nil, fmt.Errorf("garrison threat is not bound to a current own city")
		}
	}
	ordered := make(map[string]bool)
	for _, order := range input.Projection.MovementOrders {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if order.PlayerID != input.Projection.ViewerPlayerID {
			continue
		}
		ordered[order.UnitID] = true
		for _, id := range order.UnitIDs {
			ordered[id] = true
		}
	}
	for _, agent := range frame.roster.Agents {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		index, ownCity := byTile[agent.TileID]
		if !ownCity || agent.InSpace {
			continue
		}
		skip := false
		for _, id := range agent.UnitIDs {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			unit := frame.own[id]
			skip = skip || ordered[id] || frame.definitions[unit.TypeID].TransportCapacity > 0
		}
		if skip {
			continue
		}
		entry := &result[index]
		if !entry.Current.Known {
			continue
		}
		if entry.DefenderBonus == nil {
			entry.Current = retail.GarrisonObservation{}
			continue
		}
		defense := agent.Agent.Strength.Defense
		if !finiteOwnedGoalDefense(defense) {
			return nil, fmt.Errorf("invalid current own garrison army strength")
		}
		contribution, err := retail.NativeGarrisonDefense(agent.Agent.Strength.Defenders, int64(defense), *entry.DefenderBonus)
		if err != nil {
			return nil, err
		}
		entry.Current.State.Count += agent.Agent.Strength.Defenders
		entry.Current.State.Strength += float64(contribution)
		if entry.Current.State.Count > math.MaxInt32 || math.IsNaN(entry.Current.State.Strength) || math.IsInf(entry.Current.State.Strength, 0) {
			return nil, fmt.Errorf("current own garrison sum exceeds safe range")
		}
	}
	return result, nil
}
