package engine

import (
	"bytes"
	"context"
	"errors"
	"testing"
)

func TestNativeNuclearActualBodyUsesExecutionContext(t *testing.T) {
	state := nativeNuclearState(t)
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		t.Fatal(err)
	}
	before, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := executeNativeNuclearAttackContext(ctx, &state, "player-a", nativeNuclearRequest(), runtime); !errors.Is(err, context.Canceled) {
		t.Fatal("actual nuclear body replaced cancelled context", err)
	}
	after, _ := CanonicalStateJSON(state)
	if !bytes.Equal(before, after) {
		t.Fatal("cancelled native nuclear body changed canonical resources")
	}
}
