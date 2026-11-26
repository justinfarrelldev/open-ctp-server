package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

// NativeSourceMatchOptions contains only the first available observer result.
// It carries no admission that can be supplied to command execution.
type NativeSourceMatchOptions struct {
	Refuel    *NativeSourceRefuelOpportunity
	Bombard   *NativeSourceBombardOpportunity
	Strategic *NativeStrategicOpportunity
	Task      *NativeSourceMatchingTask
}

// OwnNativeSourceMatchOptions binds the current frame once for the ordered
// controller projection. There are no writes, caller hooks or borrowed
// contexts between these getters. Stop at the original first result or error.
func OwnNativeSourceMatchOptions(s State, actor string) (NativeSourceMatchOptions, error) {
	ref, r, err := currentSourceReferenceAndRules(s, actor, NativeSourceCallbackMatchResources)
	if err != nil {
		return NativeSourceMatchOptions{}, err
	}
	return matchOptionsAtReference(s, ref, r)
}
func matchOptionsAtReference(s State, ref NativeSourceCallbackReference, r *rules.RuntimeRules) (NativeSourceMatchOptions, error) {
	var out NativeSourceMatchOptions
	fuel, err := nativeSourceRefuelOfferAtCallback(s, ref, r)
	if err != nil {
		return out, err
	}
	if fuel != nil {
		out.Refuel = &fuel.NativeSourceRefuelOpportunity
		return out, nil
	}
	bomb, _, err := nativeSourceBombardOfferAtCallback(s, ref, r)
	if err != nil {
		return out, err
	}
	if bomb != nil {
		out.Bombard = &bomb.NativeSourceBombardOpportunity
		return out, nil
	}
	out.Strategic, err = strategicOpportunityAtCallback(s, ref, r)
	if err == nil && out.Strategic == nil {
		out.Task, err = matchingTaskAtCallback(s, ref, r)
	}
	return out, err
}
