package rules

import (
	"math"
	"reflect"
	"testing"
)

func TestRuntimeEqualityMatchesDeepEqual(t *testing.T) {
	a := filledRulesValue(reflect.TypeOf(RuntimeRules{}), "original").Interface().(RuntimeRules)
	b := CloneRuntimeRules(a)
	check := func() {
		t.Helper()
		if got, want := EqualRuntimeRules(&a, &b), reflect.DeepEqual(&a, &b); got != want {
			t.Fatalf("comparison %v, oracle %v", got, want)
		}
	}
	check()
	// Each populated top-level branch participates. Use a detached graph so
	// an accidentally omitted field cannot pass by aliasing its counterpart.
	bv := reflect.ValueOf(&b).Elem()
	for i := 0; i < bv.NumField(); i++ {
		f := bv.Field(i)
		old := reflect.New(f.Type()).Elem()
		old.Set(f)
		f.SetZero()
		check()
		f.Set(old)
	}
	n := testing.AllocsPerRun(3, func() {
		if !EqualRuntimeRules(&a, &b) {
			t.Fatal("independent clone differs")
		}
	})
	if n != 0 {
		t.Fatalf("runtime comparison allocated %.0f times", n)
	}
	b.Units[0].Movement++
	check()
	b = a
	b.Units = nil
	check()
	a.Units = []RuntimeUnitDefinition{}
	check()
	a.NativeActionContext.Floats = map[string]float64{"q": math.NaN()}
	b = CloneRuntimeRules(a)
	b.NativeActionContext.Floats = a.NativeActionContext.Floats
	check()
	b = CloneRuntimeRules(a)
	check()
	b.NativeActionContext.Floats = map[string]float64{"other": 0}
	a.NativeActionContext.Floats = map[string]float64{"q": 0}
	check()
}

// NativeUnitVision includes both a pointer receiver graph and a slice of
// comparable structs: neither Go's == nor DeepEqual distinguishes these zeros.
func TestSameRuntimeEncodingInputSignedZero(t *testing.T) {
	a := RuntimeRules{NativeUnitVision: &RuntimeNativeUnitVision{Units: []NativeUnitVisionRule{{}}}}
	b := CloneRuntimeRules(a)
	if !SameRuntimeEncodingInput(&a, &b) {
		t.Fatal("independent clone not recognized")
	}
	for _, field := range []*float64{&b.NativeUnitVision.MaxRadius, &b.NativeUnitVision.Units[0].Radius} {
		*field = math.Copysign(0, -1)
		if SameRuntimeEncodingInput(&a, &b) || !EqualRuntimeRules(&a, &b) {
			t.Fatal("wire and deep comparisons must distinguish different properties")
		}
		*field = 0
	}
}
