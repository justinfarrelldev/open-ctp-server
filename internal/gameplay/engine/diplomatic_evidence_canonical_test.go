package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"testing"
)

// Frozen original codec, kept independent of canonical recognition.
func originalDiplomaticEvidenceDecode(e *DiplomaticEventEvidence, raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return fmt.Errorf("diplomatic pair evidence must be object")
	}
	values := map[string]bool{}
	seen := map[string]bool{}
	for d.More() {
		token, err = d.Token()
		if err != nil {
			return err
		}
		key, ok := token.(string)
		if !ok || seen[key] || key != "war" && key != "peace" && key != "trade" {
			return fmt.Errorf("duplicate/unsupported diplomatic pair evidence")
		}
		seen[key] = true
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("null diplomatic pair evidence")
		}
		var flag bool
		if err := json.Unmarshal(value, &flag); err != nil {
			return err
		}
		values[key] = flag
	}
	if _, err := d.Token(); err != nil {
		return err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("trailing diplomatic pair evidence")
	}
	if len(seen) != 3 {
		return fmt.Errorf("incomplete diplomatic pair evidence")
	}
	*e = DiplomaticEventEvidence{War: values["war"], Peace: values["peace"], Trade: values["trade"]}
	return nil
}
func TestCanonicalDiplomaticEvidenceAvoidsTokenAllocations(t *testing.T) {
	raw := []byte(`{"war":true,"peace":false,"trade":true}`)
	allocs := testing.AllocsPerRun(100, func() {
		var e DiplomaticEventEvidence
		if err := e.UnmarshalJSON(raw); err != nil {
			panic(err)
		}
	})
	if allocs != 0 {
		t.Fatalf("canonical evidence token work: %.0f allocations, want0", allocs)
	}
}
func TestCanonicalDiplomaticEvidenceExactFlagsAndOriginalErrors(t *testing.T) {
	typ := reflect.TypeOf(DiplomaticEventEvidence{})
	if typ.NumField() != 3 {
		t.Fatal("audit canonical evidence recognition for changed schema")
	}
	for n, name := range []string{"War", "Peace", "Trade"} {
		if typ.Field(n).Name != name || typ.Field(n).Type.Kind() != reflect.Bool {
			t.Fatal("canonical evidence schema changed")
		}
	}
	inputs := []string{"", `null`, `[]`, `{}`, `{"war":true}`, `{"war":null,"peace":false,"trade":true}`, `{"war":1,"peace":false,"trade":true}`, `{"war":{},"peace":false,"trade":true}`, `{"war":false,"war":true,"peace":false,"trade":true}`, `{"War":true,"peace":false,"trade":true}`, `{"war":false,"peace":true,"trade":false} {}`, `{"war":false,"peace":true,"trade":false} null`, `{"war":false,"peace":true,"trade":false,}`}
	for bits := 0; bits < 8; bits++ {
		e := DiplomaticEventEvidence{War: bits&4 != 0, Peace: bits&2 != 0, Trade: bits&1 != 0}
		raw, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		inputs = append(inputs, string(raw), " \n"+string(raw)+"\t", fmt.Sprintf(`{"trade":%t,"peace":%t,"war":%t}`, e.Trade, e.Peace, e.War), fmt.Sprintf(`{"w\u0061r":%t,"peace":%t,"trade":%t}`, e.War, e.Peace, e.Trade))
	}
	for _, raw := range inputs {
		got := DiplomaticEventEvidence{War: true, Peace: true, Trade: true}
		want := got
		err := got.UnmarshalJSON([]byte(raw))
		refErr := originalDiplomaticEvidenceDecode(&want, []byte(raw))
		if got != want || fmt.Sprint(err) != fmt.Sprint(refErr) {
			t.Fatal("codec value/error/partial mutation changed", raw, got, want, err, refErr)
		}
	}
}
func FuzzCanonicalDiplomaticEvidence(f *testing.F) {
	for _, raw := range []string{`{"war":true,"peace":false,"trade":true}`, `{"war":false,"peace":true,"trade":false}`, `{}`, `null`, `{"war":null}`} {
		f.Add([]byte(raw))
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		if len(raw) > 8192 {
			return
		}
		got := DiplomaticEventEvidence{War: true, Peace: true, Trade: true}
		want := got
		err := got.UnmarshalJSON(raw)
		refErr := originalDiplomaticEvidenceDecode(&want, raw)
		if got != want || fmt.Sprint(err) != fmt.Sprint(refErr) {
			t.Fatal("evidence decoder differs", string(raw), got, want, err, refErr)
		}
	})
}

type originalDiplomaticEvidenceJSON DiplomaticEventEvidence

func (e *originalDiplomaticEvidenceJSON) UnmarshalJSON(raw []byte) error {
	next := DiplomaticEventEvidence(*e)
	if err := originalDiplomaticEvidenceDecode(&next, raw); err != nil {
		return err
	}
	*e = originalDiplomaticEvidenceJSON(next)
	return nil
}

func BenchmarkCanonicalDiplomaticEvidenceJSONRoundTrip(b *testing.B) {
	for _, prepared := range []bool{false, true} {
		name := "reference"
		if prepared {
			name = "prepared"
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for n := 0; n < b.N; n++ {
				if prepared {
					raw, err := json.Marshal(DiplomaticEventEvidence{War: true, Trade: true})
					if err != nil {
						b.Fatal(err)
					}
					var e DiplomaticEventEvidence
					if err := json.Unmarshal(raw, &e); err != nil {
						b.Fatal(err)
					}
				} else {
					raw, err := json.Marshal(originalDiplomaticEvidenceJSON{War: true, Trade: true})
					if err != nil {
						b.Fatal(err)
					}
					var e originalDiplomaticEvidenceJSON
					if err := json.Unmarshal(raw, &e); err != nil {
						b.Fatal(err)
					}
				}
			}
		})
	}
}

func BenchmarkCanonicalDiplomaticEvidence(b *testing.B) {
	raw := []byte(`{"war":true,"peace":false,"trade":true}`)
	for _, prepared := range []bool{false, true} {
		name := "reference"
		if prepared {
			name = "prepared"
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for n := 0; n < b.N; n++ {
				var e DiplomaticEventEvidence
				var err error
				if prepared {
					err = e.UnmarshalJSON(raw)
				} else {
					err = originalDiplomaticEvidenceDecode(&e, raw)
				}
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
