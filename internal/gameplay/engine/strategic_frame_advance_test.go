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

func TestCapturedBeginTurnFrameCandidate(t *testing.T) {
	dir := os.Getenv("CTP_ECONOMIC_FRAME_CAPTURES")
	if dir == "" {
		t.Skip("requires established BeginTurn callback")
	}
	raw, err := os.ReadFile(filepath.Join(dir, "begin-readiness.json"))
	if err != nil {
		t.Fatal(err)
	}
	var s State
	if err = json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	r, err := readOnlyRuntimeForState(s)
	if err != nil {
		t.Fatal(err)
	}
	h := *s.NativeSourceTurn
	if err = validateNativeSourceTurn(s, r); err != nil {
		t.Fatal(err)
	}
	h.Generation++
	h.EnteredRevision, h.EnteredSequence = s.Revision, s.EventSequence
	next := s
	next.NativeSourceTurn = &h
	full := testing.AllocsPerRun(2, func() {
		if e := validateNativeSourceTurn(next, r); e != nil {
			t.Fatal(e)
		}
	})
	got := testing.AllocsPerRun(2, func() {
		v := s
		if e := enterValidatedNativeSourceFrame(context.Background(), &v, h.Stage, h.Actor, r); e != nil || *v.NativeSourceTurn != h {
			t.Fatalf("frame differs: %v", e)
		}
	})
	t.Logf("BeginTurn candidate allocations: %.0f full vs %.0f actual", full, got)
	if got >= full*.80 {
		t.Fatal("generation advance reopened unrelated slot history")
	}
}
