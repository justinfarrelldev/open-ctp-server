package engine

import (
	"errors"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

var ErrNativePublicWorksEffectUnknown = errors.New("native current terrain improvement effect unavailable")

// CURRENT terrain effect, shared by native physical consumers. A known source
// record with no applicable effect is known NONE; missing source is UNKNOWN.
// Neither a retained overlay identity nor its old flat snapshot grants effects.
func currentNativeImprovementEffect(runtime *rules.RuntimeRules, id, terrain string) (rules.NativePublicWorksEffect, bool, error) {
	if runtime == nil || runtime.NativePublicWorks == nil {
		return rules.NativePublicWorksEffect{}, false, ErrNativePublicWorksEffectUnknown
	}
	found := false
	for _, record := range runtime.NativePublicWorks.Records {
		if record.ID == id {
			found = true
			break
		}
	}
	if !found {
		return rules.NativePublicWorksEffect{}, false, ErrNativePublicWorksEffectUnknown
	}
	effect, applicable := runtime.NativePublicWorks.Effect(id, terrain)
	return effect, applicable, nil
}
