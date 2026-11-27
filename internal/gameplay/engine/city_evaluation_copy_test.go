package engine

import (
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestCityEvaluationCopyOwnsDecodedImage(t *testing.T) {
	overlays := make([]string, 5, 12)
	copy(overlays, []string{"one", "two", "three", "four", "bad\xff\xfe"})
	overlays[:cap(overlays)][9] = "not serialized"
	in := &NativeSourceGoalEvaluation{City: &NativeSourceCityEvaluation{Center: &nativeSourceCityCenter{2, 3}, MapCallback: NativeSourceCallbackReference{Actor: "a\xff\xfe"}, Strategy: rules.OriginalAIRetainedStrategy{Overlays: overlays}, Facts: NativeSourcePriorityFacts{Power: math.Copysign(0, -1)}}, CityDecision: &NativeSourceCityDecision{Version: "v"}}
	v := reflect.ValueOf(in)
	cold := func() reflect.Value {
		out, err := jsonCodecCopy(v)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	hot := func() reflect.Value {
		out, ok, err := copyOwnedGoalEvaluation(v)
		if err != nil || !ok {
			t.Fatalf("typed evaluation: %t %v", ok, err)
		}
		return out
	}
	want, got := cold(), hot()
	if !sameActorStorage(want, got) {
		t.Fatal("typed city evidence differs from the JSON decoder, including spare storage")
	}
	owned := got.Interface().(*NativeSourceGoalEvaluation)
	owned.City.Center.X++
	owned.City.Strategy.Overlays[3] = "mutated"
	if in.City.Center.X != 2 || overlays[3] != "four" {
		t.Fatal("typed copy retained mutable city evidence")
	}
	a, b := testing.AllocsPerRun(5, func() { hot() }), testing.AllocsPerRun(5, func() { cold() })
	t.Logf("city evaluation allocations: owned %.0f, cold %.0f", a, b)
	if a*2 >= b {
		t.Fatalf("typed city evidence still reopens closed JSON fields: %.0f allocations, cold %.0f", a, b)
	}
}

func TestCityEvaluationCopyRetainsCodecBoundsAndErrors(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*NativeSourceGoalEvaluation)
	}{
		{"absent overlays", func(e *NativeSourceGoalEvaluation) {}},
		{"present empty overlays", func(e *NativeSourceGoalEvaluation) { e.City.Strategy.Overlays = []string{} }},
		{"substantive decoder", func(e *NativeSourceGoalEvaluation) { e.PriorityBounds = &NativeSourcePriorityBounds{Min: 4, Max: 3} }},
		{"escaped bound before nested decoder", func(e *NativeSourceGoalEvaluation) {
			e.Unavailable = strings.Repeat("<", 1400)
			e.PriorityBounds = &NativeSourcePriorityBounds{Min: 1}
		}},
		{"marshal before decode", func(e *NativeSourceGoalEvaluation) {
			e.PriorityBounds = &NativeSourcePriorityBounds{Min: 1}
			e.Needed = &retail.Strength{Attack: math.Inf(1)}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := &NativeSourceGoalEvaluation{City: &NativeSourceCityEvaluation{}}
			tc.change(e)
			v := reflect.ValueOf(e)
			want, werr := jsonCodecCopy(v)
			got, handled, err := copyOwnedGoalEvaluation(v)
			if !handled && err == nil {
				got, err = jsonCodecCopy(v)
			}
			if reflect.TypeOf(err) != reflect.TypeOf(werr) || err != nil && err.Error() != werr.Error() || err == nil && !sameActorStorage(want, got) {
				t.Fatalf("typed copy diverged: cold=%v actual=%v", werr, err)
			}
		})
	}
}
