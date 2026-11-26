package rules

import (
	"encoding/json"
	"reflect"
	"testing"
)

func retainedStrategyProgram(t *testing.T) *OriginalAIProgram {
	t.Helper()
	input := originalAIInputFixture()
	input.Files["strategies.txt"] = []byte(`BASE { SciencePercent 60 PublicWorksPercent 30 ReadinessLevel 1 } ATTACK { SciencePercent 10 ReadinessLevel 2 } RECOVER { PublicWorksPercent 58 }`)
	catalog, err := CompileOriginalAI(input)
	if err != nil {
		t.Fatal(err)
	}
	program, err := NewOriginalAIProgram(catalog)
	if err != nil {
		t.Fatal(err)
	}
	return program
}
func TestRepeatedRetainedCompositionOwnsVisibleResults(t *testing.T) {
	p := retainedStrategyProgram(t)
	key, e := p.NewRetainedStrategy("BASE")
	if e != nil {
		t.Fatal(e)
	}
	key.Overlays = []string{"ATTACK", "RECOVER"}
	want, e := p.Strategy(key.Base, key.Overlays)
	if e != nil {
		t.Fatal(e)
	}
	run := func() {
		next, r, e := p.AdvanceRetainedStrategy(key, nil)
		if e != nil {
			t.Fatal(e)
		}
		if s, _ := r.Scalar("SciencePercent"); s != "10" {
			t.Fatal(s)
		}
		next.Overlays[0] = "changed"
		*r = OriginalAIEffectiveRecord{}
	}
	run()
	if n := testing.AllocsPerRun(25, run); n > 16 {
		t.Fatalf("recomposed retained fields: %.0f allocations", n)
	}
	_, got, e := p.AdvanceRetainedStrategy(key, nil)
	if e != nil || !reflect.DeepEqual(got, want) {
		t.Fatal("cache corrupted")
	}
	key.Overlays[0] = "absent"
	if _, _, e := p.AdvanceRetainedStrategy(key, nil); e == nil {
		t.Fatal("same slice with foreign overlay accepted")
	}
}

func TestRetainedNativeStrategyMergesIntoPreviousNotReinitializedBase(t *testing.T) {
	p := retainedStrategyProgram(t)
	state, err := p.NewRetainedStrategy("BASE")
	if err != nil {
		t.Fatal(err)
	}
	state, first, err := p.AdvanceRetainedStrategy(state, []string{"ATTACK"})
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := first.Scalar("SciencePercent"); value != "10" {
		t.Fatal("source initial next merge missing", value)
	}
	state, second, err := p.AdvanceRetainedStrategy(state, []string{"RECOVER"})
	if err != nil {
		t.Fatal(err)
	}
	science, _ := second.Scalar("SciencePercent")
	pw, _ := second.Scalar("PublicWorksPercent")
	readiness, _ := second.Scalar("ReadinessLevel")
	if science != "10" || pw != "58" || readiness != "2" {
		t.Fatal("NextStrategicState erroneously reset previous effective values to default", science, pw, readiness)
	}
	state, unchanged, err := p.AdvanceRetainedStrategy(state, nil)
	if err != nil {
		t.Fatal(err)
	}
	if science, _ := unchanged.Scalar("SciencePercent"); science != "10" {
		t.Fatal("no current candidate erased past merge")
	}
	raw, err := EncodeRetainedStrategy(state)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := DecodeRetainedStrategy(raw)
	if err != nil {
		t.Fatal(err)
	}
	_, restored, err := p.AdvanceRetainedStrategy(loaded, nil)
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := restored.Scalar("PublicWorksPercent"); value != "58" {
		t.Fatal("persistent retained strategy lost actual overlay value")
	}
	// Repeated overlays are overwrite transforms; keep LAST occurrence, preserving
	// relative order. This bounds long-game history by distinct pinned records.
	for i := 0; i < 10000; i++ {
		state, _, err = p.AdvanceRetainedStrategy(state, []string{"ATTACK", "RECOVER"})
		if err != nil {
			t.Fatal(err)
		}
	}
	if !reflect.DeepEqual(state.Overlays, []string{"ATTACK", "RECOVER"}) {
		t.Fatal("retained source history grew with turn count", state.Overlays)
	}
	raw, _ = json.Marshal(state)
	var inspect map[string]any
	if err := json.Unmarshal(raw, &inspect); err != nil {
		t.Fatal(err)
	}
}
