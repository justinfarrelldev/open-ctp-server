package jsoncopy

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"
)

type scalarSliceRow struct {
	ID      string  `json:"id"`
	Value   float64 `json:"value"`
	Count   int     `json:"count"`
	Enabled bool    `json:"enabled,omitempty"`
}

func TestScalarStructSliceCopyWork(t *testing.T) {
	src := reflect.ValueOf([]scalarSliceRow{{"one", 1.5, 7, true}, {"two", -0.25, -9, false}})
	dst := reflect.MakeSlice(src.Type(), src.Len(), src.Len())
	if !ordinary.tryBulkScalarStructSlice(dst, src) {
		t.Fatal("callback-free inline scalar rows must avoid recursive row copying")
	}
	if !reflect.DeepEqual(dst.Interface(), src.Interface()) {
		t.Fatal("bulk scalar row copy changed values")
	}
	dst.Index(0).Field(0).SetString("changed")
	if src.Index(0).Field(0).String() != "one" {
		t.Fatal("row storage aliases input")
	}
}

func TestScalarStructSliceCopyRejectsUncertainRows(t *testing.T) {
	// Construct the deliberately ambiguous schema dynamically: the test must
	// exercise rejection without adding an actual malformed production model.
	duplicateTags := reflect.MakeSlice(reflect.SliceOf(reflect.StructOf([]reflect.StructField{{Name: "X", Type: reflect.TypeOf(0), Tag: `json:"x"`}, {Name: "Y", Type: reflect.TypeOf(0), Tag: `json:"x"`}})), 1, 1).Interface()
	for _, src := range []any{[]scalarSliceRow{{ID: string([]byte{255})}}, []scalarSliceRow{{Value: math.Inf(1)}}, []scalarSliceRow{{Value: math.NaN()}}, []struct {
		Value float64 `json:"value,omitempty"`
	}{{Value: math.Copysign(0, -1)}}, []struct{ P *int }{{}}, []struct {
		Ignored int `json:"-"`
	}{{Ignored: 9}}, []struct {
		X int `json:"x,string"`
	}{{X: 7}}, duplicateTags, []struct{ private int }{{}}, []struct{ Raw json.RawMessage }{{Raw: json.RawMessage(`null`)}}} {
		src := reflect.ValueOf(src)
		dst := reflect.MakeSlice(src.Type(), src.Len(), src.Len())
		if ordinary.tryBulkScalarStructSlice(dst, src) {
			t.Fatal("uncertain rows bypassed original path", src.Type())
		}
	}
	src := reflect.ValueOf([]scalarSliceRow{{ID: "one"}})
	for _, c := range []*Copier{New(nil, func(v reflect.Value) (reflect.Value, bool, error) { return v, false, nil }), func() *Copier {
		c, err := NewTyped(nil, map[reflect.Type]Transform{reflect.TypeOf(scalarSliceRow{}): func(v reflect.Value) (reflect.Value, bool, error) { return v, false, nil }})
		if err != nil {
			t.Fatal(err)
		}
		return c
	}()} {
		dst := reflect.MakeSlice(src.Type(), src.Len(), src.Len())
		if c.tryBulkScalarStructSlice(dst, src) {
			t.Fatal("potential row transform must keep recursive read order")
		}
	}
}

var scalarSliceSink any

func BenchmarkScalarStructSliceCopy(b *testing.B) {
	rows := make([]scalarSliceRow, 128)
	for n := range rows {
		rows[n] = scalarSliceRow{ID: "ordinary source identifier", Value: float64(n) / 4, Count: n, Enabled: n%2 == 0}
	}
	src := reflect.ValueOf(rows)
	for _, batch := range []bool{false, true} {
		name := "reference"
		if batch {
			name = "batch"
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for n := 0; n < b.N; n++ {
				dst := reflect.MakeSlice(src.Type(), src.Len(), src.Len())
				if !batch || !ordinary.tryBulkScalarStructSlice(dst, src) {
					for i := 0; i < src.Len(); i++ {
						if err := ordinary.copyInto(dst.Index(i), src.Index(i), 1); err != nil {
							b.Fatal(err)
						}
					}
				}
				scalarSliceSink = dst.Interface()
			}
		})
	}
}
