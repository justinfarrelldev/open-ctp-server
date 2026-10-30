package engine

import (
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeImprovementConnectivity(runtime *rules.RuntimeRules, id string) *rules.NativeConnectivityImprovement {
	if runtime == nil || runtime.NativeConnectivity == nil {
		return nil
	}
	for _, profile := range runtime.NativeConnectivity.Improvements {
		if profile.ID == id && (profile.AddsLand || profile.CanalTunnel) {
			copy := profile
			return &copy
		}
	}
	return nil
}
func validateNativeConnectivityOverlays(state State) error {
	any := false
	for _, o := range state.Overlays {
		any = any || o.NativeConnectivity != nil
	}
	if !any && len(state.Overlays) == 0 {
		return nil
	}
	rt, err := runtimeRulesForState(state)
	if err != nil {
		return err
	}
	profiles := make(map[string]rules.NativeConnectivityImprovement)
	if rt != nil && rt.NativeConnectivity != nil {
		for _, p := range rt.NativeConnectivity.Improvements {
			if p.AddsLand || p.CanalTunnel {
				profiles[p.ID] = p
			}
		}
	}
	for _, o := range state.Overlays {
		want, known := profiles[o.ImprovementID]
		if o.NativeConnectivity == nil {
			if o.Kind == "improvement" && known {
				return fmt.Errorf("native improvement lost pinned connectivity")
			}
			continue
		}
		if o.Kind != "improvement" || !known || *o.NativeConnectivity != want {
			return fmt.Errorf("unsupported/substituted native improvement connectivity")
		}
	}
	return nil
}
