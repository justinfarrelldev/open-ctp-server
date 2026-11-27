package engine

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func ownedCursorFixture() *NativeParticipantCursor {
	strategy := rules.OriginalAIRetainedStrategy{
		Version: rules.OriginalAIRetainedStrategyVersion, CatalogHash: strings.Repeat("a", 64),
		Base: "start", Overlays: []string{"overlay"},
	}
	return &NativeParticipantCursor{
		PlayerID: "bad\xff", Genesis: NativeParticipantGenesis{InitialStrategy: strategy}, CurrentStrategy: strategy,
		Pending:     &NativeParticipantPending{Payload: json.RawMessage(` { "html": "<" } `)},
		MapAnalysis: &NativeParticipantMapAnalysis{Cells: []NativeObservedAnalysisCell{}, Missing: []string{}, PeerTotals: []NativeObservedActorTotals{}},
	}
}

func compareOwnedCursor(t *testing.T, p *NativeParticipantCursor) *NativeParticipantCursor {
	t.Helper()
	v := reflect.ValueOf(p)
	want, we := jsonCodecCopy(v)
	got, ge := ownedStateCopier.CopyReflect(v)
	if reflect.TypeOf(ge) != reflect.TypeOf(we) || fmt.Sprint(ge) != fmt.Sprint(we) {
		t.Fatalf("cursor error: %v != %v", ge, we)
	}
	if ge != nil {
		return nil
	}
	if !reflect.DeepEqual(got.Interface(), want.Interface()) {
		t.Fatal("cursor differs from wire")
	}
	return got.Interface().(*NativeParticipantCursor)
}

func TestOwnedParticipantCursor(t *testing.T) {
	p := ownedCursorFixture()
	a := compareOwnedCursor(t, p)
	a.CurrentStrategy.Overlays[0] = "changed"
	a.Pending.Payload[0] = 'x'
	b := compareOwnedCursor(t, p)
	if b.CurrentStrategy.Overlays[0] != "overlay" || b.Pending.Payload[0] != '{' {
		t.Fatal("returned mutable prototype")
	}
	// Changing only nested data must miss even at the same actor/revision.
	p.Pending.Payload = json.RawMessage(`{"updated": true}`)
	compareOwnedCursor(t, p)
	v := reflect.ValueOf(p)
	baseline := testing.AllocsPerRun(10, func() { _, _ = jsonCodecCopy(v) })
	owned := testing.AllocsPerRun(10, func() { _, _ = ownedStateCopier.CopyReflect(v) })
	if owned >= baseline/2 {
		t.Fatalf("repeated cursor allocations %v, codec %v", owned, baseline)
	}
}

func TestOwnedParticipantCursorPreservesObservableCapacity(t *testing.T) {
	p := ownedCursorFixture()
	p.CurrentStrategy.Overlays = []string{"a", "b", "c", "d", "e"}
	want, e := jsonCodecCopy(reflect.ValueOf(p))
	if e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 2; i++ {
		got := compareOwnedCursor(t, p)
		if cap(got.CurrentStrategy.Overlays) != cap(want.Interface().(*NativeParticipantCursor).CurrentStrategy.Overlays) {
			t.Fatalf("typed overlays capacity %d, cold decoder %d", cap(got.CurrentStrategy.Overlays), cap(want.Interface().(*NativeParticipantCursor).CurrentStrategy.Overlays))
		}
	}
}

func TestDecodedCursorCopiesSpareReachableElements(t *testing.T) {
	p := ownedCursorFixture()
	pop := int64(17)
	p.MapAnalysis.PeerTotals = []NativeObservedActorTotals{{UnitCostLowerBound: &pop}}
	p.MapAnalysis.PeerTotals = p.MapAnalysis.PeerTotals[:0]
	q := ownedDecodedCursor(p).Interface().(*NativeParticipantCursor)
	totals := q.MapAnalysis.PeerTotals
	if len(totals) != 0 || cap(totals) != 1 {
		t.Fatalf("unexpected shape %d/%d", len(totals), cap(totals))
	}
	value := totals[:1][0].UnitCostLowerBound
	if value == nil || value == &pop || *value != pop {
		t.Fatal("lost/aliased spare element")
	}
	type recursive struct{ Next *recursive }
	if _, ok := cursorCopyPlan(reflect.TypeFor[recursive]()); ok {
		t.Fatal("recursive shape admitted")
	}
}

func TestOwnedParticipantCursorOutsideCache(t *testing.T) {
	compareOwnedCursor(t, nil)
	p := ownedCursorFixture()
	p.PlayerID = strings.Repeat("x", 33<<10)
	if compareOwnedCursor(t, p) == nil {
		t.Fatal("valid large cursor rejected")
	}
}

func TestOwnedParticipantCursorMalformed(t *testing.T) {
	cases := map[string]func(*NativeParticipantCursor){
		"null-map-roster": func(p *NativeParticipantCursor) { p.MapAnalysis.Missing = nil },
		"null-overlays":   func(p *NativeParticipantCursor) { p.CurrentStrategy.Overlays = nil },
		"null-raw":        func(p *NativeParticipantCursor) { p.Pending.Payload = json.RawMessage(`null`) },
		"encode-error-before-decoder": func(p *NativeParticipantCursor) {
			p.Pending.Payload = json.RawMessage(`?`)
			p.Genesis.InitialStrategy.Base = ""
		},
		"negative-capacity": func(p *NativeParticipantCursor) { p.ArmyBegin = &NativePlayerArmyBegin{CargoCapacity: -1} },
		"nonfinite":         func(p *NativeParticipantCursor) { n := math.NaN(); p.GovernorNeededFreight = &n },
		"escaped-bound": func(p *NativeParticipantCursor) {
			p.Version = strings.Repeat("<", (2*rules.MaxRetainedStrategyBytes+16384)/6+1)
		},
	}
	for name, edit := range cases {
		t.Run(name, func(t *testing.T) {
			p := ownedCursorFixture()
			edit(p)
			if compareOwnedCursor(t, p) != nil {
				t.Fatal("accepted malformed cursor")
			}
		})
	}
}

func TestCapturedOwnedParticipantCursor(t *testing.T) {
	s := capturedBatchState(t)
	if len(s.Nations) == 0 {
		t.Fatal("expected an established nation roster")
	}
	// Include the enclosing slice and all other nation fields in the oracle.
	v := reflect.ValueOf(s.Nations)
	want, err := jsonCodecCopy(v)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		got, err := ownedStateCopier.CopyReflect(v)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got.Interface(), want.Interface()) {
			t.Fatal("captured nation roster differs from codec")
		}
	}
}

func BenchmarkCapturedOwnedParticipantCursors(b *testing.B) {
	s := capturedBatchState(b)
	for _, c := range []struct {
		name string
		copy func(reflect.Value) (reflect.Value, error)
	}{{"codec", jsonCodecCopy}, {"owned", ownedStateCopier.CopyReflect}} {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				for _, n := range s.Nations {
					if _, err := c.copy(reflect.ValueOf(n.NativeParticipant)); err != nil {
						b.Fatal(err)
					}
				}
			}
		})
	}
}

// The cache depends on the typed cursor clone detaching even rarely populated
// leaves. Exercise every reachable reference, not just those present at rev97.
func TestParticipantCursorCloneOwnsAllMutableFields(t *testing.T) {
	var p NativeParticipantCursor
	populateCursorReferences(t, reflect.ValueOf(&p).Elem())
	if !cursorShapeSupported {
		t.Fatal("cursor no longer uses owned decoder copies")
	}
	q := ownedDecodedCursor(&p).Interface().(*NativeParticipantCursor)
	if !reflect.DeepEqual(&p, q) {
		t.Fatal("clone changed populated cursor")
	}
	checkCursorReferences(t, reflect.ValueOf(&p), reflect.ValueOf(q), "cursor")
}

func populateCursorReferences(t *testing.T, v reflect.Value) {
	t.Helper()
	switch v.Kind() {
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		populateCursorReferences(t, v.Elem())
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		populateCursorReferences(t, v.Index(0))
	case reflect.Array:
		for i := 0; i < v.Len(); i++ {
			populateCursorReferences(t, v.Index(i))
		}
	case reflect.Map:
		v.Set(reflect.MakeMap(v.Type()))
		entry := reflect.New(v.Type().Elem()).Elem()
		populateCursorReferences(t, entry)
		v.SetMapIndex(reflect.Zero(v.Type().Key()), entry)
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			populateCursorReferences(t, v.Field(i))
		}
	case reflect.Interface, reflect.Chan, reflect.Func, reflect.UnsafePointer:
		t.Fatalf("review cursor clone for %v", v.Type())
	}
}

func checkCursorReferences(t *testing.T, a, b reflect.Value, path string) {
	t.Helper()
	switch a.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Map:
		if a.Pointer() == b.Pointer() {
			t.Fatalf("%s shares %s storage", path, a.Type())
		}
	}
	switch a.Kind() {
	case reflect.Pointer:
		checkCursorReferences(t, a.Elem(), b.Elem(), path)
	case reflect.Array, reflect.Slice:
		for i := 0; i < a.Len(); i++ {
			checkCursorReferences(t, a.Index(i), b.Index(i), fmt.Sprintf("%s[%d]", path, i))
		}
	case reflect.Map:
		for _, k := range a.MapKeys() {
			checkCursorReferences(t, a.MapIndex(k), b.MapIndex(k), path)
		}
	case reflect.Struct:
		for i := 0; i < a.NumField(); i++ {
			checkCursorReferences(t, a.Field(i), b.Field(i), path+"."+a.Type().Field(i).Name)
		}
	}
}

func TestOwnedParticipantCursorConcurrent(t *testing.T) {
	p := ownedCursorFixture()
	for i := range 8 {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			for range 10 {
				q := compareOwnedCursor(t, p)
				q.Genesis.InitialStrategy.Overlays[0] = "clone"
				q.Pending.Payload[0] = '!'
			}
		})
	}
}
