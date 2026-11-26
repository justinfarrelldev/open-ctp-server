package engine

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestCapturedPolicyGenerationAdvance(t *testing.T) {
	dir := os.Getenv("CTP_POLICY_FRAME_CAPTURES")
	if dir == "" {
		t.Skip("requires captured policy callbacks")
	}
	for _, kind := range []NativeSourceEventKind{NativeSourceEventComputeMotivations, NativeSourceEventNextStrategicState} {
		t.Run(string(kind), func(t *testing.T) {
			raw, e := os.ReadFile(filepath.Join(dir, string(kind)+".json"))
			if e != nil {
				t.Fatal(e)
			}
			var s State
			if e = json.Unmarshal(raw, &s); e != nil {
				t.Fatal(e)
			}
			r, e := runtimeRulesForState(s)
			if e != nil {
				t.Fatal(e)
			}
			h := *s.NativeSourceTurn
			if h.Events.Current.Kind != kind {
				t.Fatal("bad capture")
			}
			h.Generation++
			candidate := s
			candidate.NativeSourceTurn = &h
			if e = validateNativeSourceTurn(candidate, r); e != nil {
				t.Fatal(e)
			}
			if !generationOnlyCallbackAdvance(s, &h) {
				t.Fatal("rechecking unchanged history at policy generation advance")
			}
			if e = enterNativeSourceFrameContext(context.Background(), &s, h.Stage, h.Actor, r); e != nil || *s.NativeSourceTurn != h {
				t.Fatal("different from full validator", e)
			}
		})
	}
}
