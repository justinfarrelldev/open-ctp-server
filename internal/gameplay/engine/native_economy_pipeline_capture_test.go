package engine

import (
	"context"
	"testing"
)

func TestNativePipelineActualCapturePreservesBirthDebtAndChangesOnlyCityNamespace(t *testing.T) {
	state, runtime := nativePipelineState(t)
	state.Cities[0].NativeEconomy.PartialPopulation = -100
	priorBirth := state.Cities[0].NativeEconomy.CreatedTurn
	newOwnerHistory := *state.Nations[1].NativeEconomy
	if got, err := captureCityAt(&state, "player-b", "a", runtime); err != nil || got != "home" {
		t.Fatal("actual capture callback failed")
	}
	p := state.Cities[0].NativeEconomy
	if p == nil || p.OwnerID != "player-b" || p.CreatedTurn != priorBirth || p.PartialPopulation != -100 || p.Evaluated {
		t.Fatalf("capture rebound citybirth/lost physical debt/retained foreign current metrics: %+v", p)
	}
	if state.Nations[1].NativeEconomy.RawHomeDefeat != newOwnerHistory.RawHomeDefeat || state.Nations[1].NativeEconomy.CreatedTurn != newOwnerHistory.CreatedTurn {
		t.Fatal("capture reset existing receiving-player history")
	}
	inspector, err := NewInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	if old, err := inspector.OwnNativeCityMetrics(context.Background(), "home", "player-a"); err != nil || old != nil {
		t.Fatal("oldowner retained private getter", err)
	}
	if current, err := inspector.OwnNativeCityMetrics(context.Background(), "home", "player-b"); err != nil || current != nil {
		t.Fatal("newowner fabricated current callback facts", err)
	}
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeCanonicalStateJSON(raw); err != nil {
		t.Fatal(err)
	}
}
