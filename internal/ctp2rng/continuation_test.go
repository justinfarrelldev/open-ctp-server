package ctp2rng

import (
	"context"
	"testing"
)

func TestVerifyContinuationRejectsForkAndAcceptsActualDraws(t *testing.T) {
	before := New(7)
	before.Next(4)
	after := before
	after.Next(1)
	after.Next(100)
	if err := VerifyContinuation(context.Background(), before, after); err != nil {
		t.Fatalf("real continuation rejected: %v", err)
	}
	fork := after
	fork.Buffer[17] = (fork.Buffer[17] + 1) % big
	if err := fork.Validate(); err != nil {
		t.Fatalf("fixture must be a well-shaped but unrelated state: %v", err)
	}
	for _, invalid := range []State{fork, New(7), New(21)} {
		if err := VerifyContinuation(context.Background(), before, invalid); err == nil {
			t.Fatal("accepted a forged, rewound or reset stream")
		}
	}
}
