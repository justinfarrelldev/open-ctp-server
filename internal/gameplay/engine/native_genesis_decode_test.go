package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestNativeGenesisClosedShape(t *testing.T) {
	type proof struct {
		Actor string `json:"actor"`
		Phase *int   `json:"phase,omitempty"`
	}
	for _, tc := range []struct{ raw, want string }{
		{`{"actor":"a"}`, ""},
		{`{"phase":3,"actor":"a"}`, ""},
		{`{"\u0061ctor":"a"}`, ""},
		{`{"actor":"a","\u0061ctor":"b"}`, "unknown/duplicate native genesis field"},
		{`{"actor":"a","actor":[1,]}`, "unknown/duplicate native genesis field"},
		{`{"Actor":"a"}`, "unknown/duplicate native genesis field"},
		{`{"phase":3}`, "missing required native genesis field"},
		{`{"phase":3} invalid`, "missing required native genesis field"},
		{`{"actor":null}`, "missing/null native genesis proof"},
		{`{"actor":"a","phase": null}`, "missing/null native genesis proof"},
		{`{"actor":"a"} []`, "trailing native genesis bytes"},
		{`{"actor":3} []`, "trailing native genesis bytes"},
		{`[]`, "native genesis requires closed object"},
	} {
		var got proof
		err := decodeNativeGenesisObject([]byte(tc.raw), &got)
		if tc.want == "" {
			if err != nil || got.Actor != "a" {
				t.Fatalf("%s: %+v %v", tc.raw, got, err)
			}
		} else if err == nil || err.Error() != tc.want {
			t.Fatalf("%s: %v, want %s", tc.raw, err, tc.want)
		}
	}
	var target proof
	var syntax *json.SyntaxError
	if err := decodeNativeGenesisObject([]byte(`{"actor":[1,]}`), &target); !errors.As(err, &syntax) {
		t.Fatalf("malformed value: got %v, want *json.SyntaxError", err)
	}
}

func TestNativeGenesisClosedShapeAcrossBitsetWords(t *testing.T) {
	fields := make([]reflect.StructField, 66)
	parts := make([]string, len(fields))
	for i := range fields {
		key := fmt.Sprintf("F%02d", i)
		fields[i] = reflect.StructField{Name: key, Type: reflect.TypeOf(0), Tag: reflect.StructTag(`json:"` + key + `"`)}
		parts[i] = fmt.Sprintf(`%q:%d`, key, i)
	}
	typ := reflect.StructOf(fields)
	decode := func(parts []string) (reflect.Value, error) {
		target := reflect.New(typ)
		err := decodeNativeGenesisObject([]byte("{"+strings.Join(parts, ",")+"}"), target.Interface())
		return target.Elem(), err
	}
	if value, err := decode(parts); err != nil || value.Field(65).Int() != 65 {
		t.Fatal("required second word did not decode", err)
	}
	if _, err := decode(parts[:65]); err == nil || err.Error() != "missing required native genesis field" {
		t.Fatal("missing second-word key passed", err)
	}
	if _, err := decode(append(parts, parts[65])); err == nil || err.Error() != "unknown/duplicate native genesis field" {
		t.Fatal("duplicate second-word key passed", err)
	}
}

type nativeGenesisBenchmarkEnvelope struct {
	Version string          `json:"version"`
	Actor   string          `json:"actor"`
	Turn    int             `json:"turn"`
	Payload json.RawMessage `json:"payload"`
	Extra   json.RawMessage `json:"extra,omitempty"`
}

func nativeGenesisBenchmarkBody() []byte {
	return []byte(`{"version":"native-v1","actor":"account-8","turn":2,"payload":[` + strings.Repeat(`{"slot":2,"value":"current source-owned proof"},`, 255) + `{}]}`)
}

func TestNativeGenesisClosedShapeAllocationBudget(t *testing.T) {
	body := nativeGenesisBenchmarkBody()
	allocs := testing.AllocsPerRun(4, func() {
		var value nativeGenesisBenchmarkEnvelope
		if err := decodeNativeGenesisObject(body, &value); err != nil {
			panic(err)
		}
	})
	if allocs >= 16 {
		t.Fatalf("closed decode exceeded the allocation budget: %.0f allocations", allocs)
	}
}

func TestNativeEconomyClosedShapeAllocationBudget(t *testing.T) {
	body := nativeGenesisBenchmarkBody()
	if n := testing.AllocsPerRun(4, func() {
		var v nativeGenesisBenchmarkEnvelope
		if err := decodeNativeEconomyCache(body, &v); err != nil {
			panic(err)
		}
	}); n >= 16 {
		t.Fatalf("economy envelope allocated %.0f times", n)
	}
}

func TestNativeShapeIgnoresNestedAndQuotedFieldNames(t *testing.T) {
	const inner = `[{"actor":"a,\"phase\":null","items":["}","["]}]`
	for _, decode := range []func([]byte, any) error{decodeNativeGenesisObject, decodeNativeEconomyCache} {
		for _, tc := range []struct {
			raw string
			ok  bool
		}{
			{`{"actor":"human","payload":` + inner + `}`, true},
			{`{"payload":` + inner + `}`, false},
			{`{"actor":"human","payload":` + inner + `,"\u0061ctor":"other"}`, false},
			{`{"actor":"human","payload":` + inner + `,"extra": null}`, false},
		} {
			var dst struct {
				Actor   string          `json:"actor"`
				Payload json.RawMessage `json:"payload"`
				Extra   *int            `json:"extra,omitempty"`
			}
			if err := decode([]byte(tc.raw), &dst); (err == nil) != tc.ok {
				t.Fatalf("%s: %v", tc.raw, err)
			}
		}
	}
}

func BenchmarkNativeGenesisClosedShape(b *testing.B) {
	body := nativeGenesisBenchmarkBody()
	b.ReportAllocs()
	b.SetBytes(int64(len(body)))
	for i := 0; i < b.N; i++ {
		var value nativeGenesisBenchmarkEnvelope
		if err := decodeNativeGenesisObject(body, &value); err != nil || value.Actor != "account-8" {
			b.Fatalf("invalid fixture: %v", err)
		}
	}
}
