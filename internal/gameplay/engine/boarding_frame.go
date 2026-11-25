package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

// Read-only preparation for one immutable inspection snapshot or one ordinary
// execution trial. No world/callback boundary may reuse an execution frame.
type boardingFrame struct {
	state                State
	runtime              *rules.RuntimeRules
	units, armies, tiles map[string]int
	cargo                map[string]int
	cities               map[string]bool
	carriers             map[string]map[[2]int][]string
}

func prepareBoardingFrame(state State, runtime *rules.RuntimeRules) (*boardingFrame, error) {
	native, err := nativeArmyRosterEnabledWithRuntime(&state, runtime)
	if err != nil {
		return nil, err
	}
	if native {
		if err := validateNativeArmyRoster(state); err != nil {
			return nil, err
		}
	}
	f := &boardingFrame{state: state, runtime: runtime, units: map[string]int{}, armies: map[string]int{}, tiles: map[string]int{}, cargo: map[string]int{}, carriers: map[string]map[[2]int][]string{}}
	for n, u := range state.Units {
		if _, known := f.units[u.ID]; !known {
			f.units[u.ID] = n
		}
		if u.TransportID != "" {
			f.cargo[u.TransportID]++
		}
	}
	hasCarrier := false
	for _, u := range state.Units {
		if f.freeBerths(u) > 0 && u.TransportID == "" && !u.InSpace {
			hasCarrier = true
			break
		}
	}
	if !hasCarrier {
		return f, nil
	}
	f.cities = make(map[string]bool, len(state.Cities))
	for _, city := range state.Cities {
		f.cities[city.TileID] = true
	}
	for n, a := range state.Armies {
		if _, known := f.armies[a.ID]; !known {
			f.armies[a.ID] = n
		}
	}
	for n, tile := range state.Tiles {
		if _, known := f.tiles[tile.ID]; !known {
			f.tiles[tile.ID] = n
		}
	}
	for _, u := range state.Units {
		if f.freeBerths(u) <= 0 || u.TransportID != "" || u.InSpace {
			continue
		}
		tile, known := f.tile(u.TileID)
		if !known {
			continue
		}
		if f.carriers[u.OwnerID] == nil {
			f.carriers[u.OwnerID] = map[[2]int][]string{}
		}
		point := [2]int{tile.X, tile.Y}
		f.carriers[u.OwnerID][point] = append(f.carriers[u.OwnerID][point], u.ID)
	}
	return f, nil
}
func (f *boardingFrame) freeBerths(unit Unit) int {
	capacity := unit.CargoCapacity
	if f.runtime != nil {
		if def, known := f.runtime.Unit(unit.TypeID); known && def.Mobility != nil {
			capacity = min(capacity, def.TransportCapacity)
		}
	}
	return capacity - f.cargo[unit.ID]
}

func (f *boardingFrame) unit(id string) (*Unit, bool) {
	n, known := f.units[id]
	if !known {
		return nil, false
	}
	return &f.state.Units[n], true
}
func (f *boardingFrame) army(id string) (*Army, bool) {
	n, known := f.armies[id]
	if !known {
		return nil, false
	}
	return &f.state.Armies[n], true
}
func (f *boardingFrame) tile(id string) (Tile, bool) {
	n, known := f.tiles[id]
	if !known {
		return Tile{}, false
	}
	return f.state.Tiles[n], true
}
