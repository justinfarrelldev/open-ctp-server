package engine

import (
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"math"
	"reflect"
	"strings"
	"testing"
)

// Include both optional subject keys, the null overlay representation, false,
// and 32 bytes per number (larger than float64/int64/uint64 JSON spellings).
func TestExploreEvaluationFixedWireBudget(t *testing.T) {
	e := NativeSourceGoalEvaluation{Explore: &NativeSourceExploreDecision{}}
	numbers := 0
	var fill func(reflect.Value)
	fill = func(v reflect.Value) {
		switch v.Kind() {
		case reflect.Pointer:
			if !v.IsNil() {
				fill(v.Elem())
			}
		case reflect.Struct:
			for i := 0; i < v.NumField(); i++ {
				fill(v.Field(i))
			}
		case reflect.String:
			v.SetString("x")
		case reflect.Bool, reflect.Slice:
		case reflect.Int, reflect.Int32, reflect.Uint64, reflect.Int64, reflect.Float64:
			numbers++
		default:
			t.Fatal("unaudited field", v.Type())
		}
	}
	fill(reflect.ValueOf(&e))
	raw, err := json.Marshal(e)
	if err != nil || len(raw)+31*numbers > 2<<10 {
		t.Fatalf("fixed wire budget %d: %v", len(raw)+31*numbers, err)
	}
}

func TestExploreEvaluationCopyBudget(t *testing.T) {
	e := &NativeSourceGoalEvaluation{Unavailable: "unobserved", Explore: &NativeSourceExploreDecision{Strategy: rules.OriginalAIRetainedStrategy{Overlays: []string{"policy"}}}}
	n := testing.AllocsPerRun(50, func() {
		v, _, err := copyOwnedGoalEvaluation(reflect.ValueOf(e))
		if err != nil {
			t.Fatal(err)
		}
		v.Interface().(*NativeSourceGoalEvaluation).Explore.Strategy.Overlays[0] = "changed"
	})
	if e.Explore.Strategy.Overlays[0] != "policy" || n > 3 {
		t.Fatalf("simple owned evaluation: %.0f allocations, overlay=%q", n, e.Explore.Strategy.Overlays[0])
	}
}

// Exercise every string leaf rather than just the fields in today's captures.
func TestExploreEvaluationUnusualLeafFallback(t *testing.T) {
	e := &NativeSourceGoalEvaluation{Explore: &NativeSourceExploreDecision{Strategy: rules.OriginalAIRetainedStrategy{Overlays: []string{"x"}}}}
	var visit func(reflect.Value)
	visit = func(v reflect.Value) {
		switch v.Kind() {
		case reflect.Struct:
			for i := 0; i < v.NumField(); i++ {
				visit(v.Field(i))
			}
		case reflect.Pointer:
			if !v.IsNil() {
				visit(v.Elem())
			}
		case reflect.Slice:
			for i := 0; i < v.Len(); i++ {
				visit(v.Index(i))
			}
		case reflect.String:
			old := v.String()
			for _, s := range []string{"\xff", strings.Repeat("<", 1400)} {
				v.SetString(s)
				if copySimpleExploreEvaluation(e) != nil {
					t.Fatal("noncanonical or oversized string accepted")
				}
			}
			v.SetString(old)
		case reflect.Float64:
			v.SetFloat(math.Inf(1))
			if copySimpleExploreEvaluation(e) != nil {
				t.Fatal("infinite witness accepted")
			}
			v.SetFloat(0)
		}
	}
	visit(reflect.ValueOf(e))
	for _, s := range [][]string{nil, {}, {"\u2028\"<"}} {
		e.Explore.Strategy.Overlays = s
		got := copySimpleExploreEvaluation(e)
		var want NativeSourceGoalEvaluation
		raw, _ := json.Marshal(e)
		if err := json.Unmarshal(raw, &want); err != nil || !reflect.DeepEqual(&want, got) {
			t.Fatal(got, err)
		}
	}
}
