package engine

import "testing"

// The real initial and late participant constructors share this literal birth
// factory. Its selected material child must be present before any later identity,
// physical append or diplomatic callback; the strict exported initializer is not
// a substitute that can be rerun after those callbacks.
func TestNativeReadinessLiteralBirthFactoryIncludesSelectedMaterial(t *testing.T) {
	state, runtime := nativeMaterialState(t)
	player, ok := playerByIDValue(state, "player-a")
	if !ok {
		t.Fatal("fixture actor missing")
	}
	born := nativeReadinessConstructorState(state, player.ID, player.NationID, runtime)
	if born.Material == nil || born.Material.Cost != 0 || born.Material.IgnoreUnsupport || born.Material.PercentLastTurn != 0 {
		t.Fatalf("genuine constructor factory omitted selected material: %+v", born.Material)
	}
	if born.HPModifier != 1 || born.Level != "war" || born.Delta != 0 || born.TurnStarted != -1 {
		t.Fatalf("source readiness constructor changed: %+v", born)
	}
}
