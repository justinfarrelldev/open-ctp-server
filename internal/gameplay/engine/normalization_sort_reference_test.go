package engine

import "sort"

// Frozen pre-guard normalizer: keep its original reflective sort preparation.
func normalizeStateBeforeTrivialSortGuards(state *State) error {
	if err := normalizeNativeLifecycleRules(state); err != nil {
		return err
	}
	if state.AIControl != nil {
		sort.Slice(state.AIControl.Players, func(i, j int) bool { return state.AIControl.Players[i].PlayerID < state.AIControl.Players[j].PlayerID })
	}
	sort.Slice(state.Overlays, func(i, j int) bool { return state.Overlays[i].ID < state.Overlays[j].ID })
	sort.Slice(state.Tiles, func(i, j int) bool { return state.Tiles[i].ID < state.Tiles[j].ID })
	sort.Slice(state.Units, func(i, j int) bool { return state.Units[i].ID < state.Units[j].ID })
	sort.Slice(state.Cities, func(i, j int) bool { return state.Cities[i].ID < state.Cities[j].ID })
	sort.Slice(state.Armies, func(i, j int) bool { return state.Armies[i].ID < state.Armies[j].ID })
	sort.Slice(state.MovementOrders, func(i, j int) bool { return state.MovementOrders[i].UnitID < state.MovementOrders[j].UnitID })
	for index := range state.MovementOrders {
		sort.Strings(state.MovementOrders[index].UnitIDs)
	}
	sort.Slice(state.Nations, func(i, j int) bool { return state.Nations[i].ID < state.Nations[j].ID })
	sort.Slice(state.Wonders, func(i, j int) bool { return state.Wonders[i].ID < state.Wonders[j].ID })
	sort.Slice(state.Diplomacy, func(i, j int) bool { return state.Diplomacy[i].ID < state.Diplomacy[j].ID })
	sort.Slice(state.TradeRoutes, func(i, j int) bool { return state.TradeRoutes[i].ID < state.TradeRoutes[j].ID })
	sort.Slice(state.Proposals, func(i, j int) bool { return state.Proposals[i].ID < state.Proposals[j].ID })
	sort.Slice(state.Players, func(i, j int) bool { return state.Players[i].ID < state.Players[j].ID })
	sort.Slice(state.Fog, func(i, j int) bool {
		if state.Fog[i].PlayerID == state.Fog[j].PlayerID {
			return state.Fog[i].TileID < state.Fog[j].TileID
		}
		return state.Fog[i].PlayerID < state.Fog[j].PlayerID
	})
	sort.Slice(state.RNG, func(i, j int) bool { return state.RNG[i].Domain < state.RNG[j].Domain })
	sort.Slice(state.Deadlines, func(i, j int) bool { return state.Deadlines[i].ID < state.Deadlines[j].ID })
	sort.Strings(state.Policy.EarlyEnds)
	sort.Slice(state.Policy.Queue, func(i, j int) bool {
		left, right := state.Policy.Queue[i], state.Policy.Queue[j]
		if left.ReceiptSequence != right.ReceiptSequence {
			return left.ReceiptSequence < right.ReceiptSequence
		}
		if left.ActorID != right.ActorID {
			return left.ActorID < right.ActorID
		}
		if left.Kind != right.Kind {
			return left.Kind < right.Kind
		}
		return left.UnitOrArmyID < right.UnitOrArmyID
	})
	for index := range state.Policy.Components {
		sort.Strings(state.Policy.Components[index])
	}
	for index := range state.Policy.Wars {
		if state.Policy.Wars[index].B < state.Policy.Wars[index].A {
			state.Policy.Wars[index].A, state.Policy.Wars[index].B = state.Policy.Wars[index].B, state.Policy.Wars[index].A
		}
	}
	sort.Slice(state.Policy.Wars, func(i, j int) bool {
		if state.Policy.Wars[i].A != state.Policy.Wars[j].A {
			return state.Policy.Wars[i].A < state.Policy.Wars[j].A
		}
		return state.Policy.Wars[i].B < state.Policy.Wars[j].B
	})
	for i := range state.Units {
		normalizeEffects(state.Units[i].Effects)
		sort.Strings(state.Units[i].CargoDomains)
		sort.Strings(state.Units[i].CargoClasses)
	}
	for i := range state.Cities {
		normalizeEffects(state.Cities[i].Effects)
		sort.Strings(state.Cities[i].WorkedTileIDs)
		sort.Strings(state.Cities[i].Obsolete)
		for item := range state.Cities[i].Queue {
			normalizeEffects(state.Cities[i].Queue[item].Effects)
		}
		for building := range state.Cities[i].Buildings {
			normalizeEffects(state.Cities[i].Buildings[building].Effects)
		}
	}
	for i := range state.Wonders {
		normalizeEffects(state.Wonders[i].Effects)
	}
	for i := range state.Fog {
		normalizeEffects(state.Fog[i].CityEffects)
	}
	for i := range state.Nations {
		normalizeEffects(state.Nations[i].Effects)
		sort.Strings(state.Nations[i].Advances)
		sort.Strings(state.Nations[i].Embassies)
		for report := range state.Nations[i].CityReports {
			normalizeEffects(state.Nations[i].CityReports[report].Effects)
			sort.Strings(state.Nations[i].CityReports[report].Buildings)
		}
		sort.Slice(state.Nations[i].CityReports, func(left, right int) bool {
			return state.Nations[i].CityReports[left].CityID < state.Nations[i].CityReports[right].CityID
		})
	}
	for i := range state.Armies {
		if state.Armies[i].MemberOrderVersion == "" {
			sort.Strings(state.Armies[i].UnitIDs)
		}
	}
	return nil
}
