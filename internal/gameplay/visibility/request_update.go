package visibility

import (
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

// UpdateAfterCommand completes a gateway observation boundary. before MUST be
// the result of Update immediately before the command; it is not an arbitrary
// old save or projection. The gateway keeps that pre-transition boundary even
// for local commands, preserving legacy fog upgrades and disappearing sight.
//
// Command class is not evidence of unchanged observations: policy resolution or
// source callbacks may have changed the world. Exact comparison of ALL other state
// (including fog, rules, units, nations, native roots and turn/resolver state)
// decides reuse at EVERY boundary. New State/City fields automatically participate.
// Only already-proven nonobservational queue/receipt/retained-intent metadata may differ; rename
// additionally patches visible names. Projection is never reused. This is derived
// work reuse, never command authorization or a validation waiver.
func UpdateAfterCommand(before, after engine.State, kind string) (engine.State, error) {
	if err := engine.ValidateState(after); err != nil {
		return engine.State{}, err
	}
	return updateCommandFog(before, after, kind, nil)
}

func updateCommandFog(before, after engine.State, kind string, inspector *engine.Inspector) (engine.State, error) {
	if unchangedLocalObservationInputs(before, after, kind) {
		// Geometry itself is unchanged. Patch current river revision stamps
		// and (for rename) city names with copy-on-write. A same-turn/revision
		// hidden row is never evidence of current visibility.
		return refreshLocalFogMetadata(after, kind == engine.CommandRenameCity), nil
	}
	if inspector == nil {
		var err error
		inspector, err = engine.NewInspector(after)
		if err != nil {
			return engine.State{}, err
		}
	}
	return updateFog(after, inspector)
}
func unchangedLocalObservationInputs(before, after engine.State, kind string) bool {
	// Cheap rejection only, never a permission to reuse: physical movement and
	// phase transitions normally differ here, before comparing whole-world tiles.
	// The complete comparison below still covers every field/new dependency.
	if !reflect.DeepEqual(before.Phase, after.Phase) || !reflect.DeepEqual(before.Units, after.Units) {
		return false
	}
	if len(before.Cities) != len(after.Cities) {
		return false
	}
	left, right := before, after
	// These are receipt metadata, never inputs to tile/city observation.
	left.Revision = right.Revision
	left.EventSequence = right.EventSequence
	left.Audit = right.Audit
	// Retained journeys are future intent, not current tile/city observations.
	// Issuing them may ALSO wake or move units: the complete Units/Phase/source
	// comparison still rejects those changes. Full projection reads fresh orders
	// independently, and UpdateAfterCommand still validates all order invariants.
	left.MovementOrders = nil
	right.MovementOrders = nil
	left.Cities = nil
	right.Cities = nil
	if !reflect.DeepEqual(left, right) {
		return false
	}
	for i := range before.Cities {
		a, b := before.Cities[i], after.Cities[i]
		// Queue contents/occurrence allocator and head-removal production loss
		// affect fresh queue forecasts/actions, not tile inspection, sight,
		// city identity/population/art or fog memory. Projection is NOT reused.
		a.Queue = nil
		b.Queue = nil
		a.QueueSequence = b.QueueSequence
		a.StoredProduction = b.StoredProduction
		if kind == engine.CommandRenameCity {
			// Only currently observing viewers receive this identity change.
			a.Name = b.Name
		}
		if !reflect.DeepEqual(a, b) {
			return false
		}
	}
	return true
}

func refreshLocalFogMetadata(state engine.State, updateCityNames bool) engine.State {
	var sight map[string]map[string]bool
	var cities map[string]engine.City
	if updateCityNames {
		cities = make(map[string]engine.City, len(state.Cities))
		for _, city := range state.Cities {
			cities[city.ID] = city
		}
	}
	copied := false
	for index, row := range state.Fog {
		riverChanged := row.Inspection != nil && row.Inspection.RiverGeometry != nil && row.Inspection.RiverGeometry.ObservedRevision != state.Revision
		city, currentCity := cities[row.CityID]
		nameChanged := currentCity && city.TileID == row.TileID && city.Name != row.CityName
		if !riverChanged && !nameChanged {
			continue
		}
		// Match Update's actual player-roster gate for legacy foreign fog rows.
		playerKnown := false
		for _, player := range state.Players {
			if player.ID == row.PlayerID {
				playerKnown = true
				break
			}
		}
		if !playerKnown {
			continue
		}
		if sight == nil {
			sight = map[string]map[string]bool{}
		}
		visible, known := sight[row.PlayerID]
		if !known {
			visible = engine.MovementSight(state, row.PlayerID, true)
			sight[row.PlayerID] = visible
		}
		if !visible[row.TileID] {
			continue
		}
		if !copied {
			state.Fog = append([]engine.FogObservation(nil), state.Fog...)
			copied = true
		}
		if riverChanged {
			inspection := *row.Inspection
			geometry := *inspection.RiverGeometry
			geometry.ObservedRevision = state.Revision
			inspection.RiverGeometry = &geometry
			state.Fog[index].Inspection = &inspection
		}
		if nameChanged {
			state.Fog[index].CityName = city.Name
		}
	}
	return state
}
