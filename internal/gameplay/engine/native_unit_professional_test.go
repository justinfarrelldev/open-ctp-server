package engine

import (
	"context"
	"errors"
	"testing"
)

func TestNativeUnitProfessionalActualConstructorSetterCloneAndUnknownHistory(t *testing.T) {
	state, rt := nativeExactHealthState(t)
	appendNativeHealthUnit(t, &state, "status", "player-a", state.Tiles[0].ID)
	professional, err := SourceUnitProfessional(state, "status")
	if err != nil || professional || state.Units[0].IsProfessional {
		t.Fatal("source m_flags=0 was not captured", professional, err)
	}
	if err := MarkNativeUnitProfessional(context.Background(), &state, "status"); err != nil {
		t.Fatal(err)
	}
	if professional, err := SourceUnitProfessional(state, "status"); err != nil || !professional || !state.Units[0].IsProfessional {
		t.Fatal("actual professional callback not retained", professional, err)
	}
	if err := SetNativeUnitHealth(&state.Units[0], .5); err != nil {
		t.Fatal(err)
	}
	clone, err := canonicalClone(state)
	if err != nil {
		t.Fatal(err)
	}
	*clone.Units[0].NativeHealth.Professional = false
	clone.Units[0].IsProfessional = false
	if professional, err := SourceUnitProfessional(state, "status"); err != nil || !professional {
		t.Fatal("HP set/clone erased or aliased source flag", professional, err)
	}
	clone.Units[0].NativeHealth.Professional = nil
	clone.Units[0].IsProfessional = true
	if _, err := SourceUnitProfessional(clone, "status"); !errors.Is(err, ErrNativeUnitHealthUnavailable) {
		t.Fatal("legacy flag laundered unknown history", err)
	}
	before := clone.Units[0].NativeHealth.Current
	if err := applyNativeUnitDamage(clone, &clone.Units[0], .25, rt); !errors.Is(err, ErrNativeUnitHealthUnavailable) || clone.Units[0].NativeHealth.Current != before {
		t.Fatal("unknown flag allowed damage bypass", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := MarkNativeUnitProfessional(ctx, &clone, "status"); !errors.Is(err, context.Canceled) || clone.Units[0].NativeHealth.Professional != nil {
		t.Fatal("cancelled flag mutation published", err)
	}
	clone.NativeSourcePreflight = true
	if err := MarkNativeUnitProfessional(context.Background(), &clone, "status"); !errors.Is(err, ErrNativeUnitHealthUnavailable) {
		t.Fatal("probe minted professional state", err)
	}
}
