package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// Frozen complete previous decoder, including strict raw-first error ordering
// and guarded JSON-semantic owned clone. Do not replace with a narrowed fixture.
func originalGuardedCanonicalDecode(raw []byte) (State, error) {
	if err := validateCanonicalSourceJSONForDecode(raw); err != nil {
		return State{}, err
	}
	var state State
	if err := json.Unmarshal(raw, &state); err != nil {
		return State{}, fmt.Errorf("decode canonical state: %w", err)
	}
	return canonicalClone(state)
}
func legacyAbsenceFixture(t testing.TB) (State, []byte) {
	t.Helper()
	state := fixtureState()
	state.Players[0].Controller = ControllerAI
	data, _ := json.Marshal(map[string]string{"body": strings.Repeat("x", 32768), "schema": AIControllerVersion})
	work, err := NewAIPlayerWork(state.Players[0].ID, 1, 1, data)
	if err != nil {
		t.Fatal(err)
	}
	state.AIControl = &AIControlState{Version: AIControllerVersion, GameID: 7, RulesHash: state.Rules.ContentHash, CatalogHash: strings.Repeat("b", 64), Players: []AIPlayerWork{work}}
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	return state, raw
}
func TestCanonicalSourceAbsenceOneSidedKeyUnicodeAndEscapeProof(t *testing.T) {
	_, raw := legacyAbsenceFixture(t)
	if !canonicalSourceKeysAbsent(raw) {
		t.Fatal("canonical legacy work fixture not eligible")
	}
	for _, key := range canonicalSourceAbsenceKeys {
		for _, name := range []string{string(key), strings.ToUpper(string(key))} {
			quoted, _ := json.Marshal(name)
			for _, sample := range []string{`{` + string(quoted) + `:null}`, `{"unknown":` + string(quoted) + `}`, `{"nested":{` + string(quoted) + `:{}}}`} {
				if canonicalSourceKeysAbsent([]byte(sample)) {
					t.Fatal("protected occurrence falsely proved absent", name)
				}
			}
		}
	}
	for _, sample := range []string{`null`, `[]`, `{"na\u0074ive_health":null}`, `{"unitſ":[{"native_health":null}]}`, `{"unknown":"é"}`, `{"unknown":"\\escaped"}`, `{"unclosed`} {
		if canonicalSourceKeysAbsent([]byte(sample)) {
			t.Fatal("uncertain bytes falsely qualified", sample)
		}
	}
	// Unknown near-matching keys do not select source history; syntax still has
	// to be admitted separately by the complete typed decoder.
	if !canonicalSourceKeysAbsent([]byte(`{"not_native_health_suffix":null}`)) {
		t.Fatal("exact-key proof broadened into native-profile guessing")
	}
}

func TestCanonicalSourceAbsenceMatchesWholeOriginalDecoderAndErrors(t *testing.T) {
	builds := map[string]func(*testing.T) State{"legacy": func(t *testing.T) State { s, _ := legacyAbsenceFixture(t); return s }, "runtime": runtimeStartedState, "research": validationRulesFixture, "health": func(t *testing.T) State { s, _ := nativeExactHealthState(t); return s }, "movement": func(t *testing.T) State { s, _ := nativeExactMovementState(t); return s }, "goods": func(t *testing.T) State { s, _ := nativeGoodsWorldState(t); return s }, "transit": nativeTransitFixture, "cells": func(t *testing.T) State { s, _ := nativeCellObjectsFixture(t); return s }}
	compare := func(raw []byte) {
		t.Helper()
		before := append([]byte(nil), raw...)
		want, oldErr := originalGuardedCanonicalDecode(raw)
		got, newErr := decodeCanonicalStateJSON(raw)
		if (oldErr == nil) != (newErr == nil) || oldErr != nil && oldErr.Error() != newErr.Error() || oldErr == nil && !reflect.DeepEqual(got, want) {
			t.Fatal("complete decode/error contract changed", oldErr, newErr)
		}
		if !bytes.Equal(raw, before) {
			t.Fatal("decode changed caller bytes")
		}
	}
	for name, build := range builds {
		t.Run(name, func(t *testing.T) {
			state := build(t)
			raw, err := CanonicalStateJSON(state)
			if err != nil {
				t.Fatal(err)
			}
			compare(raw)
			for _, suffix := range []string{`,"units":[]}`, `,"Units":[null]}`, `,"units":[[1]]}`, `,"tiles":[]}`, `,"native_source_turn":null}`, `,"native_good_values":null}`, `,"pollution":{"native":null}}`, `,"schema_version":0}`, `,"unfinished":}`} {
				sample := append(append([]byte(nil), raw[:len(raw)-1]...), suffix...)
				compare(sample)
			}
		})
	}
	for _, sample := range []string{"", `null`, `[]`, `42`, `{`, `{} {}`, `{"units":1}`, `{"units":[true]}`, `{"units":[[1]]}`, `{"units":[null]}`, `{"schema_version":0}`, `{"native_good_values":null,"unfinished":}`, `{"tiles":null}`, `{"pollution":[]}`} {
		compare([]byte(sample))
	}
	_, raw := legacyAbsenceFixture(t)
	got, err := decodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	before := append([]byte(nil), raw...)
	got.AIControl.Players[0].Data[0] = '!'
	if !bytes.Equal(raw, before) {
		t.Fatal("fresh fast decode borrowed encoded work bytes")
	}
}

func FuzzCanonicalSourceAbsenceCompleteDecoder(f *testing.F) {
	raw, _ := json.Marshal(fixtureState())
	for _, seed := range [][]byte{raw, []byte(`{}`), []byte(`{"units":[[1,2]]}`), []byte(`{"units":[true]}`), []byte(`{"native_health":null}`), []byte(`{"units":[],"UNITS":null}`), []byte(`{"pollution":{"native":null}}`)} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		if len(raw) > 65536 {
			return
		}
		want, oldErr := originalGuardedCanonicalDecode(raw)
		got, newErr := decodeCanonicalStateJSON(raw)
		if (oldErr == nil) != (newErr == nil) || oldErr != nil && oldErr.Error() != newErr.Error() || oldErr == nil && !reflect.DeepEqual(got, want) {
			t.Fatal("complete decoder/error differential changed", oldErr, newErr)
		}
	})
}

func BenchmarkCanonicalSourceAbsenceCompleteDecode(b *testing.B) {
	_, raw := legacyAbsenceFixture(b)
	fallback := append(append([]byte(nil), raw[:len(raw)-1]...), []byte(`,"unknown":"native_health"}`)...)
	cases := []struct {
		name   string
		raw    []byte
		decode func([]byte) (State, error)
	}{{"AbsentOriginal", raw, originalGuardedCanonicalDecode}, {"AbsentPrepared", raw, decodeCanonicalStateJSON}, {"ProtectedOriginal", fallback, originalGuardedCanonicalDecode}, {"ProtectedFallback", fallback, decodeCanonicalStateJSON}}
	for _, test := range cases {
		b.Run(test.name, func(b *testing.B) {
			b.ReportAllocs()
			for n := 0; n < b.N; n++ {
				if _, err := test.decode(test.raw); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestCanonicalSourceAbsenceAvoidsIrrelevantRawEnvelopeScans(t *testing.T) {
	_, raw := legacyAbsenceFixture(t)
	measure := func(fn func([]byte) (State, error)) float64 {
		return testing.AllocsPerRun(64, func() {
			if _, err := fn(raw); err != nil {
				t.Fatal(err)
			}
		})
	}
	old, actual := measure(originalGuardedCanonicalDecode), measure(decodeCanonicalStateJSON)
	t.Logf("previous full decode=%.0f allocations; actual=%.0f", old, actual)
	if actual+64 > old {
		t.Fatal("absent source envelopes still incur raw guard scans", actual, old)
	}
}
