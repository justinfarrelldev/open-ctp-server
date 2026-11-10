package ai

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func controllerEnvelopeFixture(t testing.TB, n int) []byte {
	t.Helper()
	data := bytes.Repeat([]byte("ordinary-data-"), n)
	sum := sha256.Sum256(data)
	raw, err := json.Marshal(controllerComponentEnvelope{Data: data, SHA256: hex.EncodeToString(sum[:])})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// Frozen prechange cold path. In particular strict decoder errors precede all
// semantic byte/digest checks. No parser/recognizer implementation is shared.
func originalControllerEnvelopeHashValid(s string) bool {
	if len(s) != 64 || s != strings.ToLower(s) {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}
func originalControllerEnvelopeData(raw []byte, maxBytes int) ([]byte, error) {
	var envelope controllerComponentEnvelope
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&envelope); err != nil {
		return nil, err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return nil, fmt.Errorf("trailing controller component JSON")
	}
	if len(envelope.Data) == 0 || len(envelope.Data) > maxBytes || !originalControllerEnvelopeHashValid(envelope.SHA256) {
		return nil, fmt.Errorf("invalid controller component bytes/digest")
	}
	sum := sha256.Sum256(envelope.Data)
	if hex.EncodeToString(sum[:]) != envelope.SHA256 {
		return nil, fmt.Errorf("controller component digest mismatch")
	}
	return envelope.Data, nil
}
func compareControllerEnvelope(t testing.TB, raw []byte, limit int) {
	t.Helper()
	want, we := originalControllerEnvelopeData(raw, limit)
	got, ge := newControllerReadPreparation(0, 0).envelope(raw, limit)
	if !bytes.Equal(want, got) || (we == nil) != (ge == nil) || we != nil && (we.Error() != ge.Error() || reflect.TypeOf(we) != reflect.TypeOf(ge)) {
		t.Fatalf("envelope differential mismatch raw=%q limit=%d\nwant=%q %T %v\ngot=%q %T %v", raw, limit, want, we, we, got, ge, ge)
	}
}

type futureEnvelopeCodec struct {
	Data   []byte `json:"data"`
	SHA256 string `json:"sha256"`
}

func (*futureEnvelopeCodec) UnmarshalJSON([]byte) error { return fmt.Errorf("future root decoder") }

type futureEnvelopeBytes []byte

func TestCanonicalControllerEnvelopeClosedShapeMetadata(t *testing.T) {
	if !knownControllerEnvelopeShape(reflect.TypeOf(controllerComponentEnvelope{})) {
		t.Fatal("actual fixed model unexpectedly uses fallback")
	}
	for _, typ := range []reflect.Type{nil, reflect.TypeOf(0), reflect.TypeOf(futureEnvelopeCodec{}), reflect.TypeOf(struct {
		Data   futureEnvelopeBytes `json:"data"`
		SHA256 string              `json:"sha256"`
	}{}), reflect.TypeOf(struct {
		Data   []byte `json:"data"`
		SHA256 string `json:"sha256"`
		Extra  bool   `json:"extra"`
	}{}), reflect.TypeOf(struct {
		Data   []byte `json:"data,omitempty"`
		SHA256 string `json:"sha256"`
	}{})} {
		if knownControllerEnvelopeShape(typ) {
			t.Fatal("future field/codec semantics bypass strict parser", typ)
		}
	}
}

func TestCanonicalControllerEnvelopeColdAllocationBudget(t *testing.T) {
	raw := controllerEnvelopeFixture(t, 256)
	memo := newControllerReadPreparation(0, 0)
	allocations := testing.AllocsPerRun(50, func() {
		data, err := memo.envelope(raw, 1<<20)
		if err != nil || len(data) != 256*14 {
			t.Fatal(len(data), err)
		}
	})
	if allocations > 8 {
		t.Fatalf("exact emitted two-field envelope still uses general JSON decode: %.0f allocations (budget8)", allocations)
	}
}
func TestCanonicalControllerEnvelopeStrictFallbackAndOwnedBytes(t *testing.T) {
	valid := controllerEnvelopeFixture(t, 2)
	text := string(valid)
	cases := [][]byte{valid, []byte(" " + text + "\n"), []byte(strings.Replace(text, `"data"`, `"DATA"`, 1)), []byte(strings.Replace(text, `"data"`, `"d\u0061ta"`, 1)), []byte(strings.Replace(text, `"data":`, `"data":null,"data":`, 1)), []byte(strings.TrimSuffix(text, "}") + `,"extra":1}`), []byte(strings.TrimSuffix(text, "}") + `,"data":null}`), []byte(text + "{}"), []byte("null"), []byte("[]"), []byte(`{"data":[]}`), []byte(`{"data":null,"sha256":null}`), []byte(strings.Replace(text, `"data":"`, `"data":"\n`, 1)), []byte(strings.Replace(text, `"data":"`, `"data":"`+"\n", 1)), []byte(strings.Replace(text, `"data":"`, `"data":"!`, 1)), []byte(strings.Replace(text, `"data":"`, `"data":"\u0041`, 1))}
	var envelope controllerComponentEnvelope
	if err := json.Unmarshal(valid, &envelope); err != nil {
		t.Fatal(err)
	}
	reordered := []byte(fmt.Sprintf(`{"sha256":%q,"data":%q}`, envelope.SHA256, strings.Split(strings.Split(text, `"data":"`)[1], `"`)[0]))
	cases = append(cases, reordered)
	for n, raw := range cases {
		for _, limit := range []int{-1, 0, 1, 28, 29, 1 << 20} {
			t.Run(fmt.Sprintf("%d/%d", n, limit), func(t *testing.T) { compareControllerEnvelope(t, raw, limit) })
		}
	}
	memo := newControllerReadPreparation(4, 8<<20)
	want, err := memo.envelope(valid, 1024)
	if err != nil {
		t.Fatal(err)
	}
	want[0] = 'X'
	again, err := memo.envelope(valid, 1024)
	if err != nil || again[0] == 'X' {
		t.Fatal("decoded payload aliases a previous caller", err)
	}
	before := append([]byte(nil), again...)
	for n := range valid {
		valid[n] = 'X'
	}
	if !bytes.Equal(before, again) {
		t.Fatal("decoded payload aliases borrowed raw JSON")
	}
}
func TestCanonicalControllerEnvelopeEveryByteFallbackAndPadding(t *testing.T) {
	raw := controllerEnvelopeFixture(t, 2)
	for n := range raw {
		for v := 0; v < 256; v++ {
			mutated := append([]byte(nil), raw...)
			mutated[n] = byte(v)
			compareControllerEnvelope(t, mutated, 1<<20)
		}
	}
	// Encoding/json accepts nonzero trailing padding bits. The canonical shortcut
	// must decline them, not reject bytes the ordinary fallback accepts.
	for _, text := range []string{"AA==", "AB==", "AAA=", "AAB=", "", "=", "A===", "AA=", "AA==="} {
		data, err := base64.StdEncoding.DecodeString(text)
		if err != nil {
			data = []byte{0}
		}
		sum := sha256.Sum256(data)
		raw := []byte(fmt.Sprintf(`{"data":%q,"sha256":%q}`, text, hex.EncodeToString(sum[:])))
		compareControllerEnvelope(t, raw, 1024)
		_, known := canonicalControllerEnvelope(raw)
		if (text == "AB==" || text == "AAB=") && known {
			t.Fatal("noncanonical padding bypassed strict fallback", text)
		}
	}
}
func TestCanonicalControllerEnvelopeConcurrentReadersOwnEveryPayload(t *testing.T) {
	memo := newControllerReadPreparation(4, 8<<20)
	raw := controllerEnvelopeFixture(t, 15)
	want, err := memo.envelope(raw, 1024)
	if err != nil {
		t.Fatal(err)
	}
	var wait sync.WaitGroup
	for worker := 0; worker < 16; worker++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for n := 0; n < 25; n++ {
				got, err := memo.envelope(raw, 1024)
				if err != nil || !bytes.Equal(got, want) {
					t.Error("concurrent read changed private representation", err)
					return
				}
				got[0] ^= 255
			}
		}()
	}
	wait.Wait()
}

func FuzzCanonicalControllerEnvelopeDifferential(f *testing.F) {
	for _, n := range []int{0, 1, 2, 15} {
		f.Add(controllerEnvelopeFixture(f, n), uint16(1024))
	}
	f.Add([]byte(`{"data":"AA==","sha256":"x"}`), uint16(1))
	f.Fuzz(func(t *testing.T, raw []byte, limit uint16) {
		if len(raw) > 1<<16 {
			return
		}
		compareControllerEnvelope(t, raw, int(limit))
	})
}
func BenchmarkCanonicalControllerEnvelopeCold(b *testing.B) {
	for _, n := range []int{8, 256, 2048} {
		raw := controllerEnvelopeFixture(b, n)
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			for _, reference := range []bool{true, false} {
				b.Run(fmt.Sprintf("original=%v", reference), func(b *testing.B) {
					memo := newControllerReadPreparation(0, 0)
					b.ReportAllocs()
					for i := 0; i < b.N; i++ {
						var err error
						if reference {
							_, err = originalControllerEnvelopeData(raw, 1<<20)
						} else {
							_, err = memo.envelope(raw, 1<<20)
						}
						if err != nil {
							b.Fatal(err)
						}
					}
				})
			}
		})
	}
}
