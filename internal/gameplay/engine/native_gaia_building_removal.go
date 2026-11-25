package engine

// removeBuildingByIDInState is the shared physical removal boundary. Gaia's
// PRE callback sees the old owner/building; unknown history rejects the write.
// Callers with a legacy void API must retain the error in the existing private
// physical-error channel so the ordinary trial cannot publish a partial body.
func removeBuildingByIDInState(state *State, city *City, id string) (bool, error) {
	if state == nil || city == nil {
		return false, ErrNativeSourceFrameUnavailable
	}
	if !cityHasBuilding(*city, id) {
		return false, nil
	}
	runtime, err := runtimeRulesForState(*state)
	if err != nil {
		return false, err
	}
	if err := recordNativeGaiaBuildingChange(state, city, id, -1, runtime); err != nil {
		return false, err
	}
	return removeBuildingByID(city, id), nil
}
