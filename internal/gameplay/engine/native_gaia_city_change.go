package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

// Prepare every counter change against owned nation slots. Publishing only the
// economic pointers preserves callers' retained Nation/City slice identities.
// Launched satellites are absent from Buildings and therefore never transferred
// or destroyed with the city that launched them.
func recordNativeGaiaCityBuildingsChange(s *State, city *City, delta int32, r *rules.RuntimeRules) error {
	if s == nil || city == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if !nativeGaiaProfileEnabled(r) {
		return nil
	}
	trial := *s
	trial.Nations = append([]Nation(nil), s.Nations...)
	actual := *city
	actual.Buildings = append([]Building(nil), city.Buildings...)
	for _, building := range city.Buildings {
		if err := recordNativeGaiaBuildingChange(&trial, &actual, building.ID, delta, r); err != nil {
			return err
		}
	}
	for i := range s.Nations {
		s.Nations[i].NativeEconomy = trial.Nations[i].NativeEconomy
	}
	city.Buildings = actual.Buildings
	return nil
}

func recordNativeGaiaCityTransfer(s *State, old City, incoming *City, r *rules.RuntimeRules) error {
	if s == nil || incoming == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if !nativeGaiaProfileEnabled(r) {
		return nil
	}
	trial := *s
	trial.Nations = append([]Nation(nil), s.Nations...)
	prepared := *incoming
	prepared.Buildings = append([]Building(nil), incoming.Buildings...)
	if err := recordNativeGaiaCityBuildingsChange(&trial, &prepared, 1, r); err != nil {
		return err
	}
	if err := recordNativeGaiaCityBuildingsChange(&trial, &old, -1, r); err != nil {
		return err
	}
	for i := range s.Nations {
		s.Nations[i].NativeEconomy = trial.Nations[i].NativeEconomy
	}
	incoming.Buildings = prepared.Buildings
	return nil
}
