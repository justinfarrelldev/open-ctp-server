package engine

import (
	"bytes"
	"reflect"
	"testing"
)

func TestBatchDecodeHintRequiresExactWire(t *testing.T) {
	s := richState()
	s.Cities[0].Name = "bad\xffname"
	snap, err := PrepareBatchStateSnapshot(s)
	if err != nil {
		t.Fatal(err)
	}
	hint := snap.DecodeHint()
	raw, err := snap.CanonicalJSON()
	if err != nil {
		t.Fatal(err)
	}
	s.Cities[0].Name = "other"
	decoded, ok := hint.tryDecode(raw)
	if !ok { // Invalid UTF-8 may have a different canonical escape after normalization. Never treat that as exact.
		s.Cities[0].Name = "valid"
		snap, err = PrepareBatchStateSnapshot(s)
		if err != nil {
			t.Fatal(err)
		}
		hint = snap.DecodeHint()
		raw, err = snap.CanonicalJSON()
		if err != nil {
			t.Fatal(err)
		}
		decoded, ok = hint.tryDecode(raw)
		if !ok {
			t.Fatal("no exact hit")
		}
	}
	cold, err := DecodeBatchStateSnapshot(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(cold.state, decoded.state) || !bytes.Equal(cold.locked, decoded.locked) {
		t.Fatal("hint differed from cold decode")
	}
	decoded.state.Cities[0].Name = "changed"
	got, ok := hint.tryDecode(raw)
	if !ok || got.state.Cities[0].Name == "changed" {
		t.Fatal("borrowed owned data")
	}
	if _, ok := hint.tryDecode(append([]byte(" "), raw...)); ok {
		t.Fatal("accepted different wire")
	}
	bad := append(bytes.Clone(raw[:len(raw)-1]), []byte(`,"native_source_turn":null}`)...)
	_, wantErr := DecodeBatchStateSnapshot(bad)
	_, gotErr := hint.Decode(bad)
	if wantErr == nil || gotErr == nil || wantErr.Error() != gotErr.Error() {
		t.Fatalf("malformed locked frontier: cold %v, hint %v", wantErr, gotErr)
	}
	if _, ok := hint.tryDecode([]byte(`{}`)); ok {
		t.Fatal("accepted different world")
	}
}

func BenchmarkCapturedBatchDecodeHint(b *testing.B) {
	s := capturedBatchState(b)
	snap, err := PrepareBatchStateSnapshot(s)
	if err != nil {
		b.Fatal(err)
	}
	raw, err := snap.CanonicalJSON()
	if err != nil {
		b.Fatal(err)
	}
	hint := snap.DecodeHint()
	for _, use := range []bool{false, true} {
		name := "cold"
		if use {
			name = "hint"
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if use {
					if _, ok := hint.tryDecode(raw); !ok {
						b.Fatal("no hit")
					}
				} else if _, err := DecodeBatchStateSnapshot(raw); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestCapturedBatchDecodeHint(t *testing.T) {
	s := capturedBatchState(t)
	snap, err := PrepareBatchStateSnapshot(s)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := snap.CanonicalJSON()
	if err != nil {
		t.Fatal(err)
	}
	hot, ok := snap.DecodeHint().tryDecode(raw)
	if !ok {
		t.Fatal("captured prepared frontier cannot be reused")
	}
	cold, err := DecodeBatchStateSnapshot(raw)
	if err != nil || !reflect.DeepEqual(hot.state, cold.state) {
		t.Fatal("cold mismatch", err)
	}
}
