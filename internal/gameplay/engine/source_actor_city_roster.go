package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

// SourceActorCityRoster returns the actual complete owned physical city array.
// Empty initialized order is known; absent history never becomes sorted census.
func SourceActorCityRoster(state State, actor string) ([]string, error) {
	player, known := playerByIDValue(state, actor)
	if !known {
		return nil, ErrNativeEconomyUnavailable
	}
	nation := nationForID(&state, player.NationID)
	if nation == nil || nation.NativeEconomy == nil {
		return nil, ErrNativeEconomyUnavailable
	}
	p := nation.NativeEconomy
	if p.Version != rules.NativeEconomyVersionV2 || p.OwnerID != actor || p.NationID != nation.ID || p.RulesHash != state.Rules.ContentHash {
		return nil, ErrNativeEconomyUnavailable
	}
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		return nil, err
	}
	if !nativePipeline(runtime) {
		return nil, ErrNativeEconomyUnavailable
	}
	return nativePipelineCityOrder(state, actor)
}
