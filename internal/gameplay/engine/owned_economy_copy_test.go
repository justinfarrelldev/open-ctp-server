package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/jsoncopy"
	"math"
	"reflect"
	"strings"
	"testing"
)

func compareEconomyCopies(t *testing.T, source any, measure bool) {
	t.Helper()
	v := reflect.ValueOf(source)
	want, e := jsoncopy.CodecCopy(v)
	got, err := ownedStateCopier.CopyReflect(v)
	if (e == nil) != (err == nil) || e != nil && e.Error() != err.Error() || err == nil && !reflect.DeepEqual(got.Interface(), want.Interface()) {
		t.Fatalf("%T: owned copy and codec disagree: %v vs %v", source, err, e)
	}
	if measure {
		cold := testing.AllocsPerRun(10, func() { _, _ = jsoncopy.CodecCopy(v) })
		hot := testing.AllocsPerRun(10, func() { _, _ = ownedStateCopier.CopyReflect(v) })
		t.Logf("%T %.0f -> %.0f allocations", source, cold, hot)
		if hot >= cold {
			t.Fatal("still round-tripped whole economic cache")
		}
	}
}
func TestEconomyCopyRetainsClosedObjectContract(t *testing.T) {
	turn := 2
	city := &NativeCityEconomyState{ManualSaleTurn: &turn, OwnerID: "invalid\xff", Happiness: math.Copysign(0, -1)}
	nation := &NativeNationEconomyState{OwnerID: "Nation"}
	compareEconomyCopies(t, city, true)
	compareEconomyCopies(t, nation, true)
	v, e := ownedStateCopier.CopyReflect(reflect.ValueOf(city))
	if e != nil {
		t.Fatal(e)
	}
	*v.Interface().(*NativeCityEconomyState).ManualSaleTurn = 5
	if turn != 2 {
		t.Fatal("borrowed turn")
	}
	city.Happiness = math.NaN()
	compareEconomyCopies(t, city, false)
	for _, typ := range []reflect.Type{reflect.TypeOf(*city), reflect.TypeOf(*nation)} {
		for i := 0; i < typ.NumField(); i++ {
			f := typ.Field(i)
			switch f.Type.Kind() {
			case reflect.Pointer:
				if !strings.Contains(f.Tag.Get("json"), ",omitempty") {
					t.Fatalf("audit required nullable %v", f)
				}
			case reflect.Bool, reflect.Int, reflect.String, reflect.Float64:
			default:
				t.Fatalf("audit economy field %v", f)
			}
		}
	}
}
func TestCapturedEconomyCopyMatchesWire(t *testing.T) {
	s := capturedBatchState(t)
	if len(s.Nations) == 0 || len(s.Cities) == 0 {
		t.Fatal("need established state")
	}
	for _, n := range s.Nations {
		compareEconomyCopies(t, n.NativeEconomy, false)
	}
	for _, c := range s.Cities {
		compareEconomyCopies(t, c.NativeEconomy, false)
	}
}
