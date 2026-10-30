package engine

import "testing"

// Selected installation's entire source economic building/wonder cohort must
// be admitted before claiming full default-game support. Non-economic flags
// need an explicit exclusion; active economic fields must not disappear.
func TestNativePipelineSelectedInstallationAllEconomicAssetsClosed(t *testing.T) {
	_, runtime := nativePipelineState(t)
	for _, asset := range runtime.NativeEconomy.Buildings {
		if _, err := nativeAssetEffects(asset, false, true); err != nil {
			t.Errorf("building%s: %v", asset.ID, err)
		}
	}
	for _, asset := range runtime.NativeEconomy.Wonders {
		if _, err := nativeAssetEffects(asset, true, true); err != nil {
			t.Errorf("wonder%s: %v", asset.ID, err)
		}
	}
}
