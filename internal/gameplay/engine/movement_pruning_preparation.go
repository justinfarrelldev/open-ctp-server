package engine

// A synchronous view of the actual post-command entities, not a cached verdict.
// Entity membership/order/IDs stay fixed while pruning: the only mutations in
// that loop are order compaction and notifications. Never retain across bodies.
// Maps store FIRST-ID handles, matching the legacy getters even for aliases.
// Small cohorts keep linear getters and allocate no preparation.
type movementOrderValidator struct {
	state                  *State
	players, units, armies map[string]int
}

func prepareMovementOrderValidator(state *State) movementOrderValidator {
	view := movementOrderValidator{state: state}
	// Work heuristic only: small cohorts preserve the allocation-free old path.
	if len(state.MovementOrders) < 8 {
		return view
	}
	view.players = make(map[string]int)
	view.units = make(map[string]int, len(state.MovementOrders))
	view.armies = make(map[string]int)
	for _, order := range state.MovementOrders {
		view.players[order.PlayerID] = -1
		view.units[order.UnitID] = -1
		for _, id := range order.UnitIDs {
			view.units[id] = -1
		}
		if order.ArmyID != "" {
			view.armies[order.ArmyID] = -1
		}
	}
	remaining := len(view.players)
	for n := 0; n < len(state.Players) && remaining > 0; n++ {
		id := state.Players[n].ID
		if index, needed := view.players[id]; needed && index < 0 {
			view.players[id] = n
			remaining--
		}
	}
	remaining = len(view.armies)
	for n := 0; n < len(state.Armies) && remaining > 0; n++ {
		id := state.Armies[n].ID
		if index, needed := view.armies[id]; needed && index < 0 {
			view.armies[id] = n
			remaining--
			// Include the ACTUAL first army cohort, even when an order is stale.
			for _, member := range state.Armies[n].UnitIDs {
				view.units[member] = -1
			}
		}
	}
	remaining = len(view.units)
	for n := 0; n < len(state.Units) && remaining > 0; n++ {
		id := state.Units[n].ID
		if index, needed := view.units[id]; needed && index < 0 {
			view.units[id] = n
			remaining--
		}
	}
	return view
}
func (view *movementOrderValidator) player(id string) (Player, bool) {
	if view.players == nil {
		return playerByIDValue(*view.state, id)
	}
	n, ok := view.players[id]
	if !ok || n < 0 {
		return Player{}, false
	}
	return view.state.Players[n], true
}
func (view *movementOrderValidator) unit(id string) (*Unit, bool) {
	if view.units == nil {
		return unitByID(*view.state, id)
	}
	n, ok := view.units[id]
	if !ok || n < 0 {
		return nil, false
	}
	return &view.state.Units[n], true
}
func (view *movementOrderValidator) army(id string) (*Army, bool) {
	if view.armies == nil {
		return armyByID(view.state, id)
	}
	n, ok := view.armies[id]
	if !ok || n < 0 {
		return nil, false
	}
	return &view.state.Armies[n], true
}
func (view *movementOrderValidator) valid(order MovementOrder) bool {
	player, ok := view.player(order.PlayerID)
	if !ok || player.Lifecycle != PlayerActive {
		return false
	}
	unit, ok := view.unit(order.UnitID)
	if !ok || unit.ArmyID != order.ArmyID {
		return false
	}
	ids := []string{unit.ID}
	if order.ArmyID != "" {
		army, ok := view.army(order.ArmyID)
		if !ok {
			return false
		}
		ids = army.UnitIDs
	}
	if len(ids) != len(order.UnitIDs) {
		return false
	}
	for _, id := range ids {
		member, ok := view.unit(id)
		if !ok || !containsString(order.UnitIDs, id) || member.OwnerID != order.PlayerID || member.TileID != order.TileID || member.TransportID != "" || member.InSpace || member.Asleep || member.Fortified {
			return false
		}
	}
	return true
}
