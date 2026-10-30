package visibility

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestCurrentCityProjectionRedactsCanonicalNativeTimerMetadata(t *testing.T) {
	city := engine.City{ID: "city", OwnerID: "owner", Effects: []engine.Effect{{ID: "native", Kind: engine.EffectHappiness, Value: -3, NativeTimer: &engine.NativeHappinessTimer{Version: engine.NativeHappinessTimerVersion, Remaining: 7}}, {ID: "legacy", Kind: engine.EffectHappiness, Value: 2, Turns: 5}}}
	for _, viewer := range []string{"owner", "observer"} {
		projected := projectCity(city, viewer, 4)
		if len(projected.Effects) != 2 || projected.Effects[0].NativeTimer != nil {
			t.Fatal("current view leaked canonical timer", viewer, projected.Effects)
		}
		if projected.Effects[0].Value != -3 || projected.Effects[1].Turns != 5 {
			t.Fatal("redaction changed public legacy effect data")
		}
		projected.Effects[0].Value = 999
		if city.Effects[0].Value != -3 || city.Effects[0].NativeTimer.Remaining != 7 {
			t.Fatal("projection mutated authority")
		}
	}
}
