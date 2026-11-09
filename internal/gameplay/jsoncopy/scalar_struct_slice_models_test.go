package jsoncopy_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/jsoncopy"
)

func verifyActualScalarModel[T any](t *testing.T, rows []T) {
	t.Helper()
	raw, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	var expected []T
	if err := json.Unmarshal(raw, &expected); err != nil {
		t.Fatal(err)
	}
	got, err := jsoncopy.Copy(rows)
	if err != nil || !reflect.DeepEqual(got, expected) {
		t.Fatal("actual model JSON semantics differ", err)
	}
	if len(got) > 0 {
		reflect.ValueOf(got).Index(0).Set(reflect.Zero(reflect.TypeOf(got[0])))
		var reread []T
		if err := json.Unmarshal(raw, &reread); err != nil || !reflect.DeepEqual(rows, reread) {
			t.Fatal("actual source rows were aliased", err)
		}
	}
}

func TestScalarStructSliceActualModelOwnership(t *testing.T) {
	rows := make([]engine.BattleParticipant, 28)
	for i := range rows {
		fillScalarModel(reflect.ValueOf(&rows[i]).Elem(), i)
	}
	verifyActualScalarModel(t, rows)
	rng := make([]engine.RNGDomainState, 7)
	for i := range rng {
		fillScalarModel(reflect.ValueOf(&rng[i]).Elem(), i)
	}
	verifyActualScalarModel(t, rng)
}
func fillScalarModel(v reflect.Value, n int) {
	for i := 0; i < v.NumField(); i++ {
		f := v.Field(i)
		switch f.Kind() {
		case reflect.String:
			f.SetString("public-model-identifier")
		case reflect.Bool:
			f.SetBool(n%2 == 0)
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			f.SetInt(int64(n))
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			f.SetUint(uint64(n))
		case reflect.Float32, reflect.Float64:
			f.SetFloat(float64(n) / 4)
		}
	}
}

var actualScalarModelSink any

func BenchmarkScalarStructSliceActualBattleParticipants(b *testing.B) {
	rows := make([]engine.BattleParticipant, 28)
	for n := range rows {
		fillScalarModel(reflect.ValueOf(&rows[n]).Elem(), n)
	}
	b.ReportAllocs()
	for n := 0; n < b.N; n++ {
		out, err := jsoncopy.Copy(rows)
		if err != nil {
			b.Fatal(err)
		}
		actualScalarModelSink = out
	}
}
func BenchmarkScalarStructSliceActualRNGDomains(b *testing.B) {
	rows := make([]engine.RNGDomainState, 7)
	for n := range rows {
		fillScalarModel(reflect.ValueOf(&rows[n]).Elem(), n)
	}
	b.ReportAllocs()
	for n := 0; n < b.N; n++ {
		out, err := jsoncopy.Copy(rows)
		if err != nil {
			b.Fatal(err)
		}
		actualScalarModelSink = out
	}
}
