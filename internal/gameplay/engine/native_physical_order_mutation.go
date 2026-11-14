package engine

import "fmt"

func nativePhysicalMutationEnabled(state *State) (bool, error) {
	if state == nil {
		return false, ErrNativePhysicalOrderUnknown
	}
	if state.NativePhysicalOrder == nil {
		rt, err := runtimeRulesForState(*state)
		if err != nil {
			return false, err
		}
		if rt != nil && rt.NativePhysicalOrderVersion != "" {
			return false, ErrNativePhysicalOrderUnknown
		}
		return false, nil
	}
	if err := physicalOrderHeader(*state); err != nil {
		return false, err
	}
	return true, nil
}
func physicalOnMap(u Unit) bool { return u.TileID != "" && u.TransportID == "" && !u.InSpace }
func physicalStableDelete(ids []string, id string) []string {
	for n, value := range ids {
		if value == id {
			copy(ids[n:], ids[n+1:])
			ids[len(ids)-1] = ""
			return ids[:len(ids)-1]
		}
	}
	return ids
}
func physicalAppendCell(p *NativePhysicalOrderState, tile, id string) {
	n, known := physicalCellRow(p, tile)
	if !known {
		p.Cells = append(p.Cells, NativeCellUnitRoster{})
		copy(p.Cells[n+1:], p.Cells[n:])
		p.Cells[n] = NativeCellUnitRoster{TileID: tile, UnitIDs: []string{}}
	}
	p.Cells[n].UnitIDs = append(p.Cells[n].UnitIDs, id)
}
func physicalAppendCarrier(p *NativePhysicalOrderState, id string) {
	n, known := physicalCargoRow(p, id)
	if known {
		return
	}
	p.Cargo = append(p.Cargo, NativeCargoUnitRoster{})
	copy(p.Cargo[n+1:], p.Cargo[n:])
	p.Cargo[n] = NativeCargoUnitRoster{TransportUnitID: id, UnitIDs: []string{}}
}
func physicalCheckDestination(state State, u Unit, addCell, addCargo bool) error {
	p := state.NativePhysicalOrder
	if !physicalBodyToken(u.ID) || u.TransportID != "" && u.InSpace || u.InSpace && u.TileID != "" || u.TransportID == "" && !u.InSpace && u.TileID == "" {
		return fmt.Errorf("physical unit placement unavailable")
	}
	if _, known := physicalActorRow(p, u.OwnerID); !known {
		return fmt.Errorf("actual physical actor has not been born")
	}
	if physicalOnMap(u) {
		if _, known := tileByID(state, u.TileID); !known {
			return fmt.Errorf("actual physical cell unknown")
		}
		if n, known := physicalCellRow(p, u.TileID); addCell && known && (len(p.Cells[n].UnitIDs) >= maxArmySize || containsString(p.Cells[n].UnitIDs, u.ID)) {
			return fmt.Errorf("physical destination cell full/rebound")
		}
	}
	if u.TransportID != "" {
		carrier, known := unitByID(state, u.TransportID)
		n, recorded := physicalCargoRow(p, u.TransportID)
		if !known || !recorded || carrier.OwnerID != u.OwnerID || u.TileID != "" || carrier.ID == u.ID || addCargo && (len(p.Cargo[n].UnitIDs) >= carrier.CargoCapacity || containsString(p.Cargo[n].UnitIDs, u.ID)) {
			return fmt.Errorf("actual physical cargo/carrier unavailable")
		}
	}
	return nil
}

// Call ONLY immediately AFTER the actual shared unit append, before canonical
// sorting. The unit itself is read from ordinary state; no supplied birth DTO.
func NativePhysicalUnitAppended(state *State, id string, sourceSeed ...string) error {
	nativeArmy, err := nativeArmyRosterEnabled(state)
	if err != nil {
		return err
	}
	enabled, err := nativePhysicalMutationEnabled(state)
	if err != nil || !enabled {
		return err
	}
	u, known := unitByID(*state, id)
	if !known {
		return fmt.Errorf("actual appended unit absent")
	}
	runtime, lookupErr := runtimeRulesForState(*state)
	if lookupErr != nil {
		return lookupErr
	}
	if nativeTradeEnabled(runtime) {
		definition, known := runtime.Unit(u.TypeID)
		if !known || runtimeUnitDefinitionHasEffect(definition, EffectIsTrader) || nativeTraderPresent(*state, u.ID) {
			return fmt.Errorf("actual trader early birth requires trader branch")
		}
	}
	if err := initializeNativeUnitTransitAtAppend(state, u); err != nil {
		return err
	}
	seed := ""
	if nativeArmy && u.TransportID == "" {
		var err error
		seed, err = nativeArmyAppendSeed(state, *u, sourceSeed)
		if err != nil {
			return err
		}
	}
	p := state.NativePhysicalOrder
	n, _ := physicalActorRow(p, u.OwnerID)
	for _, row := range p.Actors {
		if containsString(row.UnitIDs, id) {
			return fmt.Errorf("physical unit birth already recorded")
		}
	}
	if err := physicalCheckDestination(*state, *u, physicalOnMap(*u), u.TransportID != ""); err != nil {
		return err
	}
	if err := initializeNativeUnitHealthAtBirth(state, u); err != nil {
		return err
	}
	if err := initializeNativeUnitMovementAtBirth(state, u); err != nil {
		return err
	}
	if err := supportNativeReadinessUnit(state, *u); err != nil {
		return err
	}
	p.Actors[n].UnitIDs = append(p.Actors[n].UnitIDs, id)
	if physicalOnMap(*u) {
		physicalAppendCell(p, u.TileID, id)
	}
	if u.TransportID != "" {
		n, _ := physicalCargoRow(p, u.TransportID)
		p.Cargo[n].UnitIDs = append(p.Cargo[n].UnitIDs, id)
	}
	if u.CargoCapacity > 0 {
		physicalAppendCarrier(p, id)
	}
	if err := recordNativeLifecycle(state, u.OwnerID, "unit-created", nil, u, nil, nil); err != nil {
		return err
	}
	if nativeArmy && u.TransportID == "" {
		return createNativeSingletonArmy(state, u.ID, "unit-append:"+seed)
	}
	return nil
}
func physicalCheckBefore(p *NativePhysicalOrderState, u Unit) error {
	n, known := physicalActorRow(p, u.OwnerID)
	if !known || !containsString(p.Actors[n].UnitIDs, u.ID) {
		return fmt.Errorf("physical before actor membership unknown")
	}
	if physicalOnMap(u) {
		n, known := physicalCellRow(p, u.TileID)
		if !known || !containsString(p.Cells[n].UnitIDs, u.ID) {
			return fmt.Errorf("physical before cell membership unknown")
		}
	}
	if u.TransportID != "" {
		n, known := physicalCargoRow(p, u.TransportID)
		if !known || !containsString(p.Cargo[n].UnitIDs, u.ID) {
			return fmt.Errorf("physical before cargo membership unknown")
		}
	}
	return nil
}

// before MUST be captured by the actual ordinary callback immediately before
// mutation. Current after facts are read from the SAME state, not caller flags.
// Actor transfer doesn't reorder a stationary cell; load/unload/space/move does.
func NativePhysicalUnitMutated(state *State, before Unit) error {
	enabled, err := nativePhysicalMutationEnabled(state)
	if err != nil || !enabled {
		return err
	}
	after, known := unitByID(*state, before.ID)
	if !known {
		return fmt.Errorf("actual mutated physical unit absent")
	}
	// Player::GiveUnit selects m_all_units, not m_traderUnits. A raw
	// owner/placement rewrite is not proof that unsupported network/editor
	// ResetUnitOwner made an ordinary gameplay trader transfer legitimate.
	if nativeTraderPresent(*state, before.ID) {
		return fmt.Errorf("actual trader is not an ordinary physical/GiveUnit mutation subject")
	}
	if before.OwnerID != after.OwnerID || before.TypeID != after.TypeID || before.InSpace != after.InSpace || before.TransportID != after.TransportID || before.ArmyID != after.ArmyID {
		invalidateNativeNuclearUnit(state, before.ID)
		invalidateNativeMapUnit(state, before.ID)
	}
	p := state.NativePhysicalOrder
	if err := physicalCheckBefore(p, before); err != nil {
		return err
	}
	cellChanged := physicalOnMap(before) != physicalOnMap(*after) || before.TileID != after.TileID
	cargoChanged := before.TransportID != after.TransportID
	if err := physicalCheckDestination(*state, *after, cellChanged && physicalOnMap(*after), cargoChanged && after.TransportID != ""); err != nil {
		return err
	}
	if before.CargoCapacity > 0 && after.CargoCapacity <= 0 {
		n, known := physicalCargoRow(p, before.ID)
		if !known || len(p.Cargo[n].UnitIDs) > 0 {
			return fmt.Errorf("cannot discard physical cargo authority")
		}
	}
	if after.NativeHealth != nil && (before.OwnerID != after.OwnerID || before.TypeID != after.TypeID) {
		runtime, err := runtimeRulesForState(*state)
		if err != nil {
			return err
		}
		maximum, err := nativeUnitMaximumHealth(*state, *after, runtime)
		if err != nil {
			return err
		}
		after.MaxHealth = int(maximum)
	}
	if after.NativeMovement != nil && (before.OwnerID != after.OwnerID || before.TypeID != after.TypeID) {
		runtime, err := runtimeRulesForState(*state)
		if err != nil {
			return err
		}
		maximum, err := nativeUnitMaximumMovement(*state, *after, runtime)
		if err != nil {
			return err
		}
		after.MaxMovement = int(maximum)
	}
	if before.OwnerID != after.OwnerID {
		if err := transferNativeReadinessUnit(state, before, *after); err != nil {
			return err
		}
		old, _ := physicalActorRow(p, before.OwnerID)
		next, known := physicalActorRow(p, after.OwnerID)
		if !known || containsString(p.Actors[next].UnitIDs, after.ID) {
			return fmt.Errorf("physical actor transfer unavailable")
		}
		p.Actors[old].UnitIDs = physicalStableDelete(p.Actors[old].UnitIDs, before.ID)
		p.Actors[next].UnitIDs = append(p.Actors[next].UnitIDs, after.ID)
	}
	if cellChanged {
		if physicalOnMap(before) {
			n, _ := physicalCellRow(p, before.TileID)
			p.Cells[n].UnitIDs = physicalStableDelete(p.Cells[n].UnitIDs, before.ID)
		}
		if physicalOnMap(*after) {
			physicalAppendCell(p, after.TileID, after.ID)
		}
	}
	if cargoChanged {
		if before.TransportID != "" {
			n, _ := physicalCargoRow(p, before.TransportID)
			p.Cargo[n].UnitIDs = physicalStableDelete(p.Cargo[n].UnitIDs, before.ID)
		}
		if after.TransportID != "" {
			n, _ := physicalCargoRow(p, after.TransportID)
			p.Cargo[n].UnitIDs = append(p.Cargo[n].UnitIDs, after.ID)
		}
	}
	if before.CargoCapacity <= 0 && after.CargoCapacity > 0 {
		physicalAppendCarrier(p, after.ID)
	}
	if before.CargoCapacity > 0 && after.CargoCapacity <= 0 {
		n, _ := physicalCargoRow(p, before.ID)
		p.Cargo = append(p.Cargo[:n], p.Cargo[n+1:]...)
	}
	if err := invalidateNativePhysicalQueue(state, before, after); err != nil {
		return err
	}
	if err := recordNativeLifecycleChange(state, before, *after); err != nil {
		return err
	}
	if enabled, err := nativeArmyRosterEnabled(state); err != nil {
		return err
	} else if enabled && after.TransportID == "" && after.ArmyID == "" {
		return createNativeSingletonArmy(state, after.ID, "unit-independent")
	}
	return nil
}

// Immediately BEFORE actual removal; shared recursive death must remove cargo
// children in actual source reverse-list order before removing their carrier.
func NativePhysicalUnitRemoving(state *State, id string) error {
	enabled, err := nativePhysicalMutationEnabled(state)
	if err != nil || !enabled {
		return err
	}
	u, known := unitByID(*state, id)
	if !known {
		return fmt.Errorf("actual removed physical unit absent")
	}
	invalidateNativeNuclearUnit(state, id)
	invalidateNativeMapUnit(state, id)
	if u.CargoCapacity > 0 {
		n, known := physicalCargoRow(state.NativePhysicalOrder, id)
		if !known || len(state.NativePhysicalOrder.Cargo[n].UnitIDs) > 0 {
			return fmt.Errorf("physical carrier removal precedes actual cargo callbacks")
		}
	}
	departure, err := nativePhysicalUnitDeparting(state, id)
	if err != nil {
		return err
	}
	return nativePhysicalUnitDepartureFinished(state, departure)
}

// Unit::RemoveAllReferences removes cell/owner/parent-cargo references BEFORE
// recursive reverse cargo death. Its own carrier row, army and UnitPool object
// still exist until AFTER children. These engine-only stages never publish an
// incomplete snapshot or relax a public complete-current roster validator.
type nativePhysicalUnitDeparture struct {
	state                                    *State
	id, typeID, owner, tile, transport, army string
	capacity                                 int
	inSpace, finished                        bool
}

func nativePhysicalUnitDeparting(state *State, id string) (*nativePhysicalUnitDeparture, error) {
	enabled, err := nativePhysicalMutationEnabled(state)
	if err != nil {
		return nil, err
	}
	if !enabled {
		return nil, ErrNativePhysicalOrderUnknown
	}
	u, known := unitByID(*state, id)
	if !known {
		return nil, fmt.Errorf("actual departing physical unit absent")
	}
	p := state.NativePhysicalOrder
	if err := physicalCheckBefore(p, *u); err != nil {
		return nil, err
	}
	if err := invalidateNativePhysicalQueue(state, *u, nil); err != nil {
		return nil, err
	}
	if err := unsupportNativeReadinessUnit(state, *u); err != nil {
		return nil, err
	}
	invalidateNativeNuclearUnit(state, id)
	invalidateNativeMapUnit(state, id)
	recordAIPhysicalRemoval(state, *u)
	departure := &nativePhysicalUnitDeparture{state: state, id: id, typeID: u.TypeID, owner: u.OwnerID, tile: u.TileID, transport: u.TransportID, army: u.ArmyID, capacity: u.CargoCapacity, inSpace: u.InSpace}
	n, _ := physicalActorRow(p, u.OwnerID)
	p.Actors[n].UnitIDs = physicalStableDelete(p.Actors[n].UnitIDs, id)
	if physicalOnMap(*u) {
		n, _ := physicalCellRow(p, u.TileID)
		p.Cells[n].UnitIDs = physicalStableDelete(p.Cells[n].UnitIDs, id)
	}
	if u.TransportID != "" {
		n, _ := physicalCargoRow(p, u.TransportID)
		p.Cargo[n].UnitIDs = physicalStableDelete(p.Cargo[n].UnitIDs, id)
	}
	if err := recordNativeLifecycle(state, u.OwnerID, "unit-removed", u, nil, nil, nil); err != nil {
		return nil, err
	}
	return departure, nil
}
func nativePhysicalUnitDepartureFinished(state *State, departure *nativePhysicalUnitDeparture) error {
	if departure == nil || departure.state != state || departure.finished {
		return fmt.Errorf("missing/reused/cross-trial physical departure")
	}
	enabled, err := nativePhysicalMutationEnabled(state)
	if err != nil {
		return err
	}
	if !enabled {
		return ErrNativePhysicalOrderUnknown
	}
	id := departure.id
	u, known := unitByID(*state, id)
	if !known || u.TypeID != departure.typeID || u.OwnerID != departure.owner || u.TileID != departure.tile || u.TransportID != departure.transport || u.ArmyID != departure.army || u.CargoCapacity != departure.capacity || u.InSpace != departure.inSpace {
		return fmt.Errorf("actual departing physical reference changed")
	}
	p := state.NativePhysicalOrder
	n, known := physicalActorRow(p, u.OwnerID)
	if !known || containsString(p.Actors[n].UnitIDs, id) {
		return fmt.Errorf("physical departure did not remove actual owner reference")
	}
	if physicalOnMap(*u) {
		n, known := physicalCellRow(p, u.TileID)
		if !known || containsString(p.Cells[n].UnitIDs, id) {
			return fmt.Errorf("physical departure did not remove actual cell reference")
		}
	}
	if u.TransportID != "" {
		n, known := physicalCargoRow(p, u.TransportID)
		if !known || containsString(p.Cargo[n].UnitIDs, id) {
			return fmt.Errorf("physical departure did not remove actual parent cargo reference")
		}
	}
	if u.CargoCapacity > 0 {
		n, known := physicalCargoRow(p, id)
		if !known || len(p.Cargo[n].UnitIDs) > 0 {
			return fmt.Errorf("physical departure finalizes before cargo deaths")
		}
		p.Cargo = append(p.Cargo[:n], p.Cargo[n+1:]...)
	}
	departure.finished = true
	return nil
}

// Existing ordinary lifecycle callbacks include void helpers. Never silently
// drop an invariant error or panic: taint this execution frame so normal final
// validation rejects the entire atomic command/turn instead of publishing it.
func noteNativePhysicalMutation(state *State, err error) {
	if err != nil && state.NativePhysicalOrderError == nil {
		state.NativePhysicalOrderError = err
	}
}

func nativePhysicalRemovalOrder(state State, id string) ([]string, error) {
	type frame struct {
		id       string
		children []string
		next     int
	}
	stack := []frame{}
	seen := map[string]bool{}
	order := []string{}
	push := func(id string) error {
		if seen[id] {
			return fmt.Errorf("cyclic/duplicate physical cargo death")
		}
		unit, exists := unitByID(state, id)
		if !exists {
			return fmt.Errorf("physical death unit absent")
		}
		seen[id] = true
		children := []string{}
		if n, known := physicalCargoRow(state.NativePhysicalOrder, id); known {
			children = state.NativePhysicalOrder.Cargo[n].UnitIDs
		} else if unit.CargoCapacity > 0 {
			return ErrNativePhysicalOrderUnknown
		}
		stack = append(stack, frame{id: id, children: children, next: len(children) - 1})
		return nil
	}
	if err := push(id); err != nil {
		return nil, err
	}
	for len(stack) > 0 {
		n := len(stack) - 1
		if stack[n].next >= 0 {
			child := stack[n].children[stack[n].next]
			stack[n].next--
			if err := push(child); err != nil {
				return nil, err
			}
			continue
		}
		order = append(order, stack[n].id)
		stack = stack[:n]
	}
	return order, nil
}
func removeNativePhysicalUnitAndCargo(state *State, id string) error {
	if _, exists := unitByID(*state, id); !exists {
		return nil
	}
	order, err := nativePhysicalRemovalOrder(*state, id)
	if err != nil {
		return err
	}
	for _, id := range order {
		_, known := unitByID(*state, id)
		if !known {
			return ErrNativePhysicalOrderUnknown
		}
		if err := NativePhysicalUnitRemoving(state, id); err != nil {
			return err
		}
		leaveUnitArmy(state, id)
		for n := range state.Units {
			if state.Units[n].ID == id {
				state.Units = append(state.Units[:n], state.Units[n+1:]...)
				break
			}
		}
	}
	return nil
}
