package engine

import (
	"context"
	"testing"
)

func TestNativeNuclearPreparedAdmissionOwnsMutableInputs(t *testing.T) {
	state := nativeNuclearState(t)
	prepared, err := PrepareNativeNuclearAttack(context.Background(), state, "player-a")
	if err != nil {
		t.Fatal(err)
	}
	if err := prepared.Check(context.Background(), nativeNuclearRequest()); err != nil {
		t.Fatal(err)
	}
	state.Units[0].Effects[0].Kind = EffectSpecialTerraform
	if err := prepared.Check(context.Background(), nativeNuclearRequest()); err != nil {
		t.Fatal("prepared native admission borrowed mutable unit effects", err)
	}
}
