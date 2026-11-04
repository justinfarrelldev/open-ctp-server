package visibility

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"

// Synchronous read-only preparation for legacy action generation only. Native
// route history/profile guards run BEFORE this is created. No verdicts, rule
// objects or world indexes are retained across projections or callbacks.
type legacyTradePreparation struct {
	state              *engine.State
	destinations       []CityProjection
	coefficient        int
	tiles              map[string]int
	outgoing, incoming map[string]int
}

func prepareLegacyTrade(state *engine.State, destinations []CityProjection, coefficient, maxOutgoing, maxIncoming int) *legacyTradePreparation {
	prepared := &legacyTradePreparation{state: state, destinations: destinations, coefficient: coefficient}
	if len(state.TradeRoutes) > 0 {
		if maxOutgoing > 0 {
			prepared.outgoing = make(map[string]int)
		}
		if maxIncoming > 0 {
			prepared.incoming = make(map[string]int)
		}
		for _, route := range state.TradeRoutes {
			if maxOutgoing > 0 {
				prepared.outgoing[route.SourceCityID]++
			}
			if maxIncoming > 0 {
				prepared.incoming[route.DestinationCityID]++
			}
		}
	}
	return prepared
}
func (prepared *legacyTradePreparation) transportAllows(projection Projection, source, destination CityProjection) bool {
	if projection.Diplomacy == nil {
		return true
	}
	cost := prepared.cost(source, destination)
	if cost <= 0 {
		return true
	}
	return projection.Diplomacy.UsedTradeTransportPoints+cost <= projection.Diplomacy.TradeTransportPoints
}
func (prepared *legacyTradePreparation) cost(source, destination CityProjection) int {
	if prepared.coefficient <= 0 {
		return 0
	}
	if prepared.tiles == nil {
		// Retain only referenced nonstale projected city identities. FIRST handles
		// and explicit missing slots preserve the old linear getter semantics.
		prepared.tiles = make(map[string]int, len(prepared.destinations))
		for _, city := range prepared.destinations {
			prepared.tiles[city.TileID] = -1
		}
		remaining := len(prepared.tiles)
		for n := 0; n < len(prepared.state.Tiles) && remaining > 0; n++ {
			id := prepared.state.Tiles[n].ID
			if slot, needed := prepared.tiles[id]; needed && slot < 0 {
				prepared.tiles[id] = n
				remaining--
			}
		}
	}
	s, sourceOK := prepared.tiles[source.TileID]
	d, destinationOK := prepared.tiles[destination.TileID]
	if !sourceOK || !destinationOK || s < 0 || d < 0 {
		return 0
	}
	return projectedTradeCostAtTiles(*prepared.state, prepared.state.Tiles[s], prepared.state.Tiles[d], prepared.coefficient)
}
func projectedTradeCostAtTiles(state engine.State, source, destination engine.Tile, coefficient int) int {
	distance := state.TileDistance(source, destination)
	if distance < 1 {
		distance = 1
	}
	// Preserve the existing signed integer arithmetic and half-up expression.
	return (distance*100*coefficient + 50) / 100
}
