package engine

import (
	"reflect"
	"slices"
)

// Governor's ordinary queue, garrison and population loops write only the
// actor's city records, its nation cursor, FIFO completion and (for a human)
// production notifications. Notifications use the normal detached codec. MakeRoom can
// invoke physical movement at a full stack: take the ordinary world there.
func (s *nativeSourceResolutionSession) copyGovernorFields(state State) (State, error) {
	if !s.canUseActorSavepoint() {
		return copyOwnedStateFields(state)
	}
	w := s.sources.actorWriter
	rest := state
	rest.Cities, rest.Nations = nil, nil
	next, err := w.savepoint(rest, actorCities|actorNations)
	if err != nil {
		return copyOwnedStateFields(state)
	}
	player, ok := playerByIDValue(next, s.actor)
	if !ok {
		return copyOwnedStateFields(state)
	}
	next.Cities, err = governorRecords(w, actorCities, state.Cities, &w.base.Cities, func(c City) bool { return c.OwnerID == s.actor })
	if err != nil {
		return copyOwnedStateFields(state)
	}
	next.Nations, err = governorRecords(w, actorNations, state.Nations, &w.base.Nations, func(n Nation) bool { return n.ID == player.NationID })
	if err != nil {
		return copyOwnedStateFields(state)
	}
	// The body resolves cities by ID. Never lend a foreign record when a
	// duplicate ID could make that lookup ambiguous after codec normalization.
	seen := make(map[string]bool, len(next.Cities))
	for _, city := range next.Cities {
		if seen[city.ID] {
			return copyOwnedStateFields(state)
		}
		seen[city.ID] = true
		if player.Controller == ControllerAI && len(next.Units) >= maxArmySize && city.OwnerID == s.actor && nativeSourceUnitWaitsForStack(next, city, s.runtime) {
			return copyOwnedStateFields(state)
		}
	}
	return next, nil
}

// Even if another record has changed since ingress, an exact match with an
// independently held codec fixed point can be lent to this read-only loop.
// Cities and Nations are required (not omitempty) State fields.
func governorRecords[T any](w *LockedActorWriter, bit actorBranches, live []T, base *[]T, writes func(T) bool) ([]T, error) {
	if w.fixed&bit == 0 {
		v, err := copyJSONValue(reflect.ValueOf(live))
		if err != nil {
			return nil, err
		}
		if !samePhysicalValue(reflect.ValueOf(live), v) {
			return v.Interface().([]T), nil
		}
		*base = v.Interface().([]T)
		w.fixed |= bit
	}
	next := slices.Clip(slices.Clone(live)) // the field codec allocates len elements, with no spare capacity
	for i, item := range live {
		if !writes(item) && i < len(*base) && samePhysicalValue(reflect.ValueOf(item), reflect.ValueOf((*base)[i])) {
			continue
		}
		v, err := copyJSONValue(reflect.ValueOf(item))
		if err != nil {
			return nil, err
		}
		next[i] = v.Interface().(T)
	}
	return next, nil
}
