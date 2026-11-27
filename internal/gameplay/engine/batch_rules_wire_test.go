package engine

import (
	"bytes"
	"reflect"
	"testing"
)

func BenchmarkBatchRulesField97(b *testing.B) {
	s := capturedBatchState(b)
	v := reflect.ValueOf(s)
	for _, f := range batchFields {
		if f.name != "rules" {
			continue
		}
		for _, warm := range []bool{false, true} {
			name := "cold"
			if warm {
				name = "transaction"
			}
			b.Run(name, func(b *testing.B) {
				var j batchPassWireJournal
				if _, err := j.encodeRules(f, v); err != nil {
					b.Fatal(err)
				}
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					var err error
					if warm {
						_, err = j.encodeRules(f, v)
					} else {
						_, err = f.encode(v)
					}
					if err != nil {
						b.Fatal(err)
					}
				}
			})
		}
		return
	}
	b.Fatal("missing rules field")
}

func TestBatchSequenceOwnsStableRulesField(t *testing.T) {
	s := richState()
	s.Rules.Definitions = append([]byte(`{"x":"`), bytes.Repeat([]byte("<&"), 40<<10)...)
	s.Rules.Definitions = append(s.Rules.Definitions, '"', '}')
	var journal batchPassWireJournal
	var f batchField
	for _, field := range batchFields {
		if field.name == "rules" {
			f = field
			break
		}
	}
	encode := func() []byte {
		t.Helper()
		raw, err := journal.encodeRules(f, reflect.ValueOf(s))
		want, cold := f.encode(reflect.ValueOf(s))
		if err != nil || cold != nil || !bytes.Equal(raw, want) {
			t.Fatal("rules field differs from cold", err, cold)
		}
		return raw
	}
	first := encode()
	second := encode()
	if &first[0] != &second[0] {
		t.Fatal("rewrote unchanged normalized rules")
	}
	s.Rules.Definitions[7] = 'Q'
	third := encode()
	if &third[0] == &second[0] || bytes.Equal(first, third) {
		t.Fatal("failed to detach original definitions")
	}
	s.Rules.Version += "\xff"
	fourth := encode()
	if bytes.Equal(fourth, third) {
		t.Fatal("lost pin metadata")
	}
	s.Rules.Definitions = []byte("invalid json")
	_, err := journal.encodeRules(f, reflect.ValueOf(s))
	_, want := f.encode(reflect.ValueOf(s))
	if err == nil || want == nil || err.Error() != want.Error() {
		t.Fatal("malformed replacement bypassed ordinary encoder", err, want)
	}
}
