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

// UsesNativeCellConnectivity selects retained Cell::CalcMovementType history
// instead of reconstructing a cleared canal bit from surviving installations.
func (i *Inspector) UsesNativeCellConnectivity() bool {
	return i != nil && i.runtime != nil && i.runtime.NativeCellObjectsVersion == rules.NativeCellObjectsVersion
}

// CurrentNativeConnectivity must only be called for a currently visible tile.
// Never project the object roster (including private trade membership).
func (i *Inspector) CurrentNativeConnectivity(tileID string) (*rules.NativeConnectivityCell, error) {
	if !i.UsesNativeCellConnectivity() {
		return nil, nil
	}
	tile, ok := i.inspectionTile(tileID)
	if !ok {
		return nil, ErrNativeEconomyUnavailable
	}
	if tile.NativeEnvironment == nil {
		// Older snapshots need not have a current environment observation.
		// Do not reconstruct one from a surviving historic improvement.
		return nil, nil
	}
	env, err := sourceCellEnvironmentPrepared(i.state, tile, i.runtime)
	if err != nil {
		return nil, err
	}
	if env.Categories == nil {
		return nil, nil
	}
	return &rules.NativeConnectivityCell{Version: rules.OriginalNativeConnectivityVersion, Movement: env.Movement &^ rules.NativeMoveTrade, CanalTunnel: env.Categories.CanalTunnel}, nil
}
