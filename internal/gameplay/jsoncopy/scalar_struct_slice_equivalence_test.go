package jsoncopy

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"
)

type scalarSliceOmitRow struct {
	Text   string  `json:"text,omitempty"`
	Number float64 `json:"number,omitempty"`
	Small  float32 `json:"small,omitempty"`
	Count  uint64  `json:"count,omitempty"`
	On     bool    `json:"on,omitempty"`
}

func checkScalarSliceJSONReference[T any](t testing.TB, input []T) {
	t.Helper()
	var want []T
	raw, wantErr := json.Marshal(input)
	if wantErr == nil {
		wantErr = json.Unmarshal(raw, &want)
	}
	got, gotErr := Copy(input)
	if (gotErr == nil) != (wantErr == nil) {
		t.Fatalf("error difference: got%v want%v", gotErr, wantErr)
	}
	if wantErr != nil {
		if gotErr.Error() != wantErr.Error() {
			t.Fatalf("error changed: got%v want%v", gotErr, wantErr)
		}
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("JSON copy differs: got%#v want%#v", got, want)
	}
	// DeepEqual treats signed zeros alike. Check actual retained scalar bits too.
	gv, wv := reflect.ValueOf(got), reflect.ValueOf(want)
	for i := 0; i < gv.Len(); i++ {
		for j := 0; j < gv.Index(i).NumField(); j++ {
			g, w := gv.Index(i).Field(j), wv.Index(i).Field(j)
			if g.Kind() == reflect.Float32 || g.Kind() == reflect.Float64 {
				if math.Float64bits(g.Float()) != math.Float64bits(w.Float()) {
					t.Fatal("stored float sign/bits differ from JSON")
				}
			}
		}
	}
}

func TestScalarStructSlicesMatchActualJSON(t *testing.T) {
	for _, rows := range [][]scalarSliceRow{nil, {}, {{ID: "<&\u2028", Value: math.Copysign(0, -1), Count: -7, Enabled: true}}, {{ID: string([]byte{255, 0, 'x'}), Value: 1.25}}, {{Value: math.Inf(-1)}}, {{Value: math.NaN()}}} {
		checkScalarSliceJSONReference(t, rows)
	}
	for _, rows := range [][]scalarSliceOmitRow{nil, {}, {{Number: math.Copysign(0, -1), Small: float32(math.Copysign(0, -1))}}, {{Text: "nonempty", Number: math.SmallestNonzeroFloat64, Small: math.SmallestNonzeroFloat32, Count: math.MaxUint64, On: true}}, {{Text: string([]byte{0xff}), Number: 1.25}}} {
		checkScalarSliceJSONReference(t, rows)
	}
	integral := reflect.ValueOf([]struct {
		N  int
		On bool
	}{{7, true}, {-2, false}})
	out := reflect.MakeSlice(integral.Type(), integral.Len(), integral.Len())
	if !ordinary.tryBulkScalarStructSlice(out, integral) || !reflect.DeepEqual(integral.Interface(), out.Interface()) {
		t.Fatal("integral-only rows not bulk copied")
	}
}

func FuzzScalarStructSlicesMatchJSON(f *testing.F) {
	f.Add("ordinary", uint64(0), uint32(0), uint64(0), false)
	f.Add(string([]byte{255}), math.Float64bits(math.Copysign(0, -1)), math.Float32bits(float32(math.Copysign(0, -1))), uint64(math.MaxUint64), true)
	f.Add("other", math.Float64bits(1.25), math.Float32bits(-3.75), uint64(7), true)
	f.Fuzz(func(t *testing.T, text string, bits uint64, small uint32, count uint64, on bool) {
		if len(text) > 4096 {
			return
		}
		checkScalarSliceJSONReference(t, []scalarSliceRow{{text, math.Float64frombits(bits), int(count), on}, {"later", -1.75, 3, false}})
		checkScalarSliceJSONReference(t, []scalarSliceOmitRow{{text, math.Float64frombits(bits), math.Float32frombits(small), count, on}, {Text: "later", Number: -7.25}})
	})
}
