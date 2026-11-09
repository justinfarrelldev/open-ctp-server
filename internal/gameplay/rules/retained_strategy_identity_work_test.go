package rules

import (
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
)

// Frozen pre-preparation NewRetainedStrategy. Never replace with the optimized
// implementation in differential checks: this intentionally clones/composes.
func originalRetainedStrategyIdentityReference(p *OriginalAIProgram, base string) (OriginalAIRetainedStrategy, error) {
	record, known := p.Record("Strategy", base)
	if !known {
		return OriginalAIRetainedStrategy{}, fmt.Errorf("retained source base unavailable")
	}
	state := OriginalAIRetainedStrategy{Version: OriginalAIRetainedStrategyVersion, CatalogHash: p.ContentHash(), Base: record.Record.ID, Overlays: []string{}}
	if _, err := p.Strategy(state.Base, nil); err != nil {
		return OriginalAIRetainedStrategy{}, err
	}
	return state, nil
}

func TestRetainedStrategyIdentityPreparationAvoidsDiscardedComposition(t *testing.T) {
	p := originalAIProgramFixture(t)
	if _, err := p.NewRetainedStrategy("STRATEGY_CHILD"); err != nil {
		t.Fatal(err)
	}
	allocs := testing.AllocsPerRun(100, func() {
		if _, err := p.NewRetainedStrategy("STRATEGY_CHILD"); err != nil {
			panic(err)
		}
	})
	if allocs > 12 {
		t.Fatalf("static retained identity needlessly clones/composes discarded fields: %.0f allocations >12", allocs)
	}
	t.Logf("retained identity: %.0f allocations", allocs)
}

func TestRetainedStrategyIdentityPreparationMatchesOriginalErrorsAndOwnedIdentity(t *testing.T) {
	p := originalAIProgramFixture(t)
	for _, base := range []string{"STRATEGY_ROOT", "STRATEGY_CHILD", "strategy_child", "StRaTeGy_Child", "STRATEGY_OVERLAY", "STRATEGY_GOVERNMENTS", "STRATEGY_NO_FLAGS", "", " ", "missing", "DIPLOMACY_ROOT"} {
		got, err := p.NewRetainedStrategy(base)
		want, refErr := originalRetainedStrategyIdentityReference(p, base)
		if !reflect.DeepEqual(got, want) || fmt.Sprint(err) != fmt.Sprint(refErr) {
			t.Fatal("state/error changed", base, got, want, err, refErr)
		}
		if err == nil {
			a, e := EncodeRetainedStrategy(got)
			b, f := EncodeRetainedStrategy(want)
			if e != nil || f != nil || string(a) != string(b) {
				t.Fatal("serialized retained identity changed", e, f)
			}
			got.Base = "mutated"
			got.Overlays = append(got.Overlays, "STRATEGY_OVERLAY")
			again, e := p.NewRetainedStrategy(base)
			if e != nil || !reflect.DeepEqual(again, want) {
				t.Fatal("caller retained state mutated immutable program", e)
			}
		}
	}
	var nilProgram *OriginalAIProgram
	if got, err := nilProgram.NewRetainedStrategy("STRATEGY_ROOT"); !reflect.DeepEqual(got, OriginalAIRetainedStrategy{}) || err == nil {
		t.Fatal("nil program no longer rejected", got, err)
	}
}

func TestRetainedStrategyIdentityPreparationKeepsDefensiveInheritanceAndOrdinalChecks(t *testing.T) {
	for _, mutation := range []string{"missing-parent", "cycle", "missing-ordinal"} {
		t.Run(mutation, func(t *testing.T) {
			p := originalAIProgramFixture(t)
			key := strings.ToLower("STRATEGY_CHILD")
			record := p.records["Strategy"][key]
			switch mutation {
			case "missing-parent":
				record.Fields = []RetailRawField{{Key: "Inherit", Values: []string{"STRATEGY_MISSING"}}}
			case "cycle":
				record.Fields = []RetailRawField{{Key: "Inherit", Values: []string{"STRATEGY_CHILD"}}}
			case "missing-ordinal":
				delete(p.ordinals["Strategy"], key)
			}
			p.records["Strategy"][key] = record
			got, err := p.NewRetainedStrategy("STRATEGY_CHILD")
			want, refErr := originalRetainedStrategyIdentityReference(p, "STRATEGY_CHILD")
			if err == nil || !reflect.DeepEqual(got, want) || fmt.Sprint(err) != fmt.Sprint(refErr) {
				t.Fatal("static corruption guard changed", got, want, err, refErr)
			}
		})
	}
}

func TestRetainedStrategyIdentityPreparationConcurrentOwnedStates(t *testing.T) {
	p := originalAIProgramFixture(t)
	want, err := originalRetainedStrategyIdentityReference(p, "STRATEGY_CHILD")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for n := 0; n < 16; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for k := 0; k < 64; k++ {
				got, err := p.NewRetainedStrategy("strategy_child")
				if err != nil || !reflect.DeepEqual(got, want) {
					t.Error("concurrent retained identity changed", err)
					return
				}
				got.Overlays = append(got.Overlays, "STRATEGY_OVERLAY")
			}
		}()
	}
	wg.Wait()
}

func BenchmarkRetainedStrategyIdentityPreparation(b *testing.B) {
	input := originalAIInputFixture()
	input.Files["strategies.txt"] = append(input.Files["strategies.txt"], []byte("\nSTRATEGY_CHILD { Inherit STRATEGY_ROOT SciencePercent 20 GoalElement { Goal GOAL_ROOT Priority 70 } }\n")...)
	catalog, err := CompileOriginalAI(input)
	if err != nil {
		b.Fatal(err)
	}
	p, err := NewOriginalAIProgram(catalog)
	if err != nil {
		b.Fatal(err)
	}
	for _, prepared := range []bool{false, true} {
		name := "reference"
		if prepared {
			name = "prepared"
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for n := 0; n < b.N; n++ {
				var err error
				if prepared {
					_, err = p.NewRetainedStrategy("STRATEGY_CHILD")
				} else {
					_, err = originalRetainedStrategyIdentityReference(p, "STRATEGY_CHILD")
				}
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
