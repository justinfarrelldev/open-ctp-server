package jsoncopy

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"
)

type scalarCodecString string

func (s scalarCodecString) MarshalJSON() ([]byte, error) { return json.Marshal("codec:" + string(s)) }

func TestScalarFieldPreparationOnlyMarksDirectNonCodecStringAndFloatLeaves(t *testing.T) {
	typ := reflect.TypeOf(struct {
		Text    string
		Number  float64
		Custom  scalarCodecString
		Raw     json.RawMessage
		Ignored string `json:"-"`
	}{})
	p := structPlan(typ)
	got := map[string]bool{}
	for _, f := range p.fields {
		got[typ.Field(f.index).Name] = f.scalar
	}
	if !got["Text"] || !got["Number"] || got["Custom"] || got["Raw"] || got["Ignored"] {
		t.Fatal("identity scalar work not prepared separately from codecs/ignored fields", got)
	}
}

func TestScalarFieldFastPathRetainsJSONNormalizationOmissionCodecsAndTransforms(t *testing.T) {
	type sample struct {
		Text     string            `json:"text"`
		Number   float64           `json:"number"`
		Optional float64           `json:"optional,omitempty"`
		Custom   scalarCodecString `json:"custom"`
		Ignored  string            `json:"-"`
	}
	for _, s := range []sample{{Text: "ordinary", Number: 1.25, Custom: "x", Ignored: "private"}, {Text: string([]byte{'x', 255}), Number: math.Copysign(0, -1), Optional: math.Copysign(0, -1), Custom: "y"}} {
		raw, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		var want sample
		if err := json.Unmarshal(raw, &want); err != nil {
			t.Fatal(err)
		}
		got, err := Copy(s)
		if err != nil || !reflect.DeepEqual(got, want) || math.Signbit(got.Number) != math.Signbit(want.Number) || math.Signbit(got.Optional) != math.Signbit(want.Optional) {
			t.Fatal("scalar shortcut changed full JSON result", got, want, err)
		}
	}
	c := New(nil, func(v reflect.Value) (reflect.Value, bool, error) {
		if v.Type() == reflect.TypeOf("") {
			return reflect.ValueOf("transformed"), true, nil
		}
		return reflect.Value{}, false, nil
	})
	v, err := c.CopyReflect(reflect.ValueOf(struct{ Text string }{"original"}))
	if err != nil || v.Interface().(struct{ Text string }).Text != "transformed" {
		t.Fatal("scalar shortcut skipped actual model transform", v, err)
	}
	if _, err := Copy(sample{Number: math.NaN()}); err == nil {
		t.Fatal("nonfinite float bypassed original codec error")
	}
}

func FuzzScalarFieldCopyMatchesFrozenRecursiveOracle(f *testing.F) {
	f.Add("ordinary", uint64(0x3ff4000000000000), []byte(`{"x":1}`))
	f.Add(string([]byte{255}), uint64(0x8000000000000000), []byte(`null`))
	f.Fuzz(func(t *testing.T, text string, bits uint64, raw []byte) {
		type payload struct {
			Text     string
			Number   float64
			Optional float64 `json:"optional,omitempty"`
			Ignored  string  `json:"-"`
			Raw      json.RawMessage
		}
		input := payload{Text: text, Number: math.Float64frombits(bits), Optional: math.Float64frombits(bits), Ignored: "private", Raw: raw}
		want, we := scalarReferenceCopy(input)
		got, ge := Copy(input)
		if (we == nil) != (ge == nil) {
			t.Fatal("scalar copy changed error", we, ge)
		}
		if we != nil {
			if reflect.TypeOf(we) != reflect.TypeOf(ge) || we.Error() != ge.Error() {
				t.Fatal("scalar copy changed exact error shape", we, ge)
			}
			return
		}
		if !reflect.DeepEqual(got, want) || math.Signbit(got.Number) != math.Signbit(want.Number) || math.Signbit(got.Optional) != math.Signbit(want.Optional) {
			t.Fatal("scalar copy differs from original recursive semantics", got, want)
		}
	})
}

func BenchmarkOrdinaryScalarFieldCopy(b *testing.B) {
	type row struct {
		ID, Name, Owner, Tile, Kind string
		Value, Other                float64
	}
	input := make([]row, 128)
	for n := range input {
		input[n] = row{ID: "id", Name: "name", Owner: "actor", Tile: "tile", Kind: "kind", Value: 1.25, Other: .5}
	}
	for _, reference := range []bool{true, false} {
		name := "prepared"
		if reference {
			name = "reference"
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for n := 0; n < b.N; n++ {
				if reference {
					if _, err := scalarReferenceCopy(input); err != nil {
						b.Fatal(err)
					}
				} else if _, err := Copy(input); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
