package visibility

// Frozen exact source from 0989a04b322797f52b2d27fe4e334ee745f51263. Rename only; no optimized preparations.
import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"

// tradeRouteActions prechange SHA256 d0eb875946d31c3e3883478b0175f55d72eea110144402db9fe4d5a1aedf0acd
func frozenOriginalTradeRouteActions(state engine.State, projection Projection, playerID string) []ActionProjection {
	if state.NativeTradeRoutes != nil {
		return nil
	}
	if runtime, known := runtimeRules(state); known && runtime.NativeTradeRoutes != nil {
		// Neither missing source history nor a pure path quote permits the
		// legacy route body while native creation callbacks remain unavailable.
		return nil
	}
	existing := make(map[string]bool, len(state.TradeRoutes))
	for _, route := range state.TradeRoutes {
		source, ok := cityByID(state.Cities, route.SourceCityID)
		if ok && source.OwnerID == playerID {
			existing[route.SourceCityID+"\x00"+route.DestinationCityID] = true
		}
	}
	owned := make([]CityProjection, 0)
	destinations := make([]CityProjection, 0)
	for _, city := range projection.Cities {
		if city.ID == "" || city.Stale {
			continue
		}
		if city.OwnerID == playerID {
			owned = append(owned, city)
		}
		destinations = append(destinations, city)
	}
	maxOutgoing, maxIncoming := projectedTradeRouteCaps(projection)
	actions := make([]ActionProjection, 0)
	for _, source := range owned {
		if maxOutgoing > 0 && projectedTradeRouteOutgoingCount(state, source.ID) >= maxOutgoing {
			continue
		}
		for _, destination := range destinations {
			if source.ID == destination.ID || existing[source.ID+"\x00"+destination.ID] || !projectedTradeAgreementAllows(projection, playerID, destination.OwnerID) {
				continue
			}
			if maxIncoming > 0 && projectedTradeRouteIncomingCount(state, destination.ID) >= maxIncoming {
				continue
			}
			if !frozenOriginalProjectedTradeTransportAllows(state, projection, source, destination) {
				continue
			}
			actions = append(actions, action(engine.CommandCreateTradeRoute, "create-trade-route", source.ID, destination.ID, map[string]string{"source_city_id": source.ID, "destination_city_id": destination.ID}, []string{"source_city_id", "destination_city_id"}))
		}
	}
	return actions
}

// projectedTradeTransportAllows prechange SHA256 024cefda32a5af1e4155eaa6e500f62cd522aaaefcf2df7dd5e1c3a358ad91e7
func frozenOriginalProjectedTradeTransportAllows(state engine.State, projection Projection, source, destination CityProjection) bool {
	if projection.Diplomacy == nil {
		return true
	}
	cost := frozenOriginalProjectedTradeRouteTransportCost(state, source, destination)
	if cost <= 0 {
		return true
	}
	return projection.Diplomacy.UsedTradeTransportPoints+cost <= projection.Diplomacy.TradeTransportPoints
}

// projectedTradeRouteTransportCost prechange SHA256 cfa33a8f7c77e9848a1d7f0393cb2e64f5de5a28d4e0f3fcaa02b5326544ebb3
func frozenOriginalProjectedTradeRouteTransportCost(state engine.State, source, destination CityProjection) int {
	runtime, ok := runtimeRules(state)
	if !ok || runtime.Constants.CaravanCoefPercent <= 0 {
		return 0
	}
	sourceTile, sourceOK := tileByID(state.Tiles, source.TileID)
	destinationTile, destinationOK := tileByID(state.Tiles, destination.TileID)
	if !sourceOK || !destinationOK {
		return 0
	}
	distance := state.TileDistance(sourceTile, destinationTile)
	if distance < 1 {
		distance = 1
	}
	return (distance*100*runtime.Constants.CaravanCoefPercent + 50) / 100
}
