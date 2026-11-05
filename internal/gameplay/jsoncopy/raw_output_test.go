package jsoncopy

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func originalRawCodecCopy(value reflect.Value) (reflect.Value, error) {
	raw, err := json.Marshal(value.Interface())
	if err != nil {
		return reflect.Value{}, err
	}
	next := reflect.New(value.Type())
	if err := json.Unmarshal(raw, next.Interface()); err != nil {
		return reflect.Value{}, err
	}
	return next.Elem(), nil
}

var rawCodecSink json.RawMessage

func TestRawCodecOwnedOutputAvoidsRedundantParse(t *testing.T) {
	raw := json.RawMessage(`{"payload":"` + strings.Repeat("private-json-body-", 512) + `","number":9007199254740993}`)
	v := reflect.ValueOf(raw)
	old := testing.AllocsPerRun(128, func() {
		copy, err := originalRawCodecCopy(v)
		if err != nil {
			panic(err)
		}
		rawCodecSink = copy.Interface().(json.RawMessage)
	})
	actual := testing.AllocsPerRun(128, func() {
		copy, err := CodecCopy(v)
		if err != nil {
			panic(err)
		}
		rawCodecSink = copy.Interface().(json.RawMessage)
	})
	t.Logf("original raw codec %.0f allocations; actual %.0f", old, actual)
	if actual >= old {
		t.Fatal("owned validated marshal output still decoded/copied twice")
	}
}
func TestRawCodecOwnedOutputExactlyMatchesOriginalAndOwnsBytes(t *testing.T) {
	for _, raw := range []json.RawMessage{nil, {}, []byte(`null`), []byte(` { "raw": 9007199254740993, "tiny": -0.0, "html":"<&>","line":"\u2028" } `), []byte(`"raw-` + string([]byte{0xff}) + `"`), []byte(`{"bad":`), []byte(`1 2`), []byte(`true`), []byte(`"<tag>\u2029"`)} {
		input := append([]byte(nil), raw...)
		want, we := originalRawCodecCopy(reflect.ValueOf(raw))
		got, ge := CodecCopy(reflect.ValueOf(raw))
		if (we == nil) != (ge == nil) || we != nil && we.Error() != ge.Error() || we == nil && !reflect.DeepEqual(got.Interface(), want.Interface()) {
			t.Fatal("complete stdlib raw codec output/error changed", string(raw), we, ge)
		}
		if !bytes.Equal(input, raw) {
			t.Fatal("codec mutated input")
		}
		if ge == nil {
			owned := got.Interface().(json.RawMessage)
			if len(owned) > 0 {
				owned[0] = '!'
			}
			again, e := CodecCopy(reflect.ValueOf(raw))
			if e != nil || !reflect.DeepEqual(again.Interface(), want.Interface()) {
				t.Fatal("raw output borrowed caller/pool bytes", e)
			}
		}
	}
	// The surrounding omission/null, nested codecs and exact integer lexemes are
	// not replaced with a JSON-agnostic []byte clone.
	type envelope struct {
		Raw     json.RawMessage   `json:"raw"`
		Omitted json.RawMessage   `json:"omitted,omitempty"`
		Many    []json.RawMessage `json:"many"`
	}
	golden(t, envelope{Raw: nil, Omitted: []byte{}, Many: []json.RawMessage{[]byte(`{"n":9007199254740993}`), nil}})
}
func FuzzRawCodecOwnedOutputMatchesStdlib(f *testing.F) {
	for _, raw := range [][]byte{nil, []byte(`null`), []byte(`{"n":9007199254740993,"html":"<>&"}`), []byte(` [1,true,{"a":2}] `), []byte(`1 2`), []byte{'"', 0xff, '"'}} {
		f.Add(raw)
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		if len(raw) > 65536 {
			return
		}
		value := json.RawMessage(raw)
		want, we := originalRawCodecCopy(reflect.ValueOf(value))
		got, ge := CodecCopy(reflect.ValueOf(value))
		if (we == nil) != (ge == nil) || we != nil && we.Error() != ge.Error() || we == nil && !reflect.DeepEqual(want.Interface(), got.Interface()) {
			t.Fatal("raw codec stdlib equivalence changed", we, ge)
		}
	})
}
func TestRawCodecOwnedOutputOutlivesEncoderPoolAndPointerFallback(t *testing.T) {
	input := json.RawMessage(` {"message":"<original>"} `)
	v, err := CodecCopy(reflect.ValueOf(input))
	if err != nil {
		t.Fatal(err)
	}
	owned := v.Interface().(json.RawMessage)
	saved := append([]byte(nil), owned...)
	for n := 0; n < 16; n++ {
		if _, err := json.Marshal(json.RawMessage(`{"other":"` + strings.Repeat("different", 1024) + `"}`)); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(saved, owned) {
		t.Fatal("marshal-owned output borrowed encoder pool")
	}
	for _, value := range []reflect.Value{reflect.ValueOf(&input).Elem(), reflect.ValueOf(&input), reflect.ValueOf((*json.RawMessage)(nil))} {
		want, we := originalRawCodecCopy(value)
		got, ge := CodecCopy(value)
		if (we == nil) != (ge == nil) || we == nil && !reflect.DeepEqual(want.Interface(), got.Interface()) {
			t.Fatal("addressable/pointer codec semantics changed", we, ge)
		}
	}
}
func BenchmarkRawCodecOwnedOutput(b *testing.B) {
	v := reflect.ValueOf(json.RawMessage(`{"payload":"` + strings.Repeat("private-json-body-", 512) + `","number":9007199254740993}`))
	b.Run("original", func(b *testing.B) {
		b.ReportAllocs()
		for n := 0; n < b.N; n++ {
			v, e := originalRawCodecCopy(v)
			if e != nil {
				b.Fatal(e)
			}
			rawCodecSink = v.Interface().(json.RawMessage)
		}
	})
	b.Run("owned-marshal", func(b *testing.B) {
		b.ReportAllocs()
		for n := 0; n < b.N; n++ {
			v, e := CodecCopy(v)
			if e != nil {
				b.Fatal(e)
			}
			rawCodecSink = v.Interface().(json.RawMessage)
		}
	})
}
