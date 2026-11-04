package engine

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func canonicalPreparedWorkData() json.RawMessage {
	return json.RawMessage(`{"body":{"count":9007199254740993},"schema":"` + AIControllerVersion + `"}`)
}

func BenchmarkPrivateWorkPreparation(b *testing.B) {
	rows := make([]map[string]any, 32)
	for n := range rows {
		rows[n] = map[string]any{"count": n, "label": "bounded canonical private work row"}
	}
	data, err := json.Marshal(map[string]any{"body": rows, "schema": AIControllerVersion})
	if err != nil {
		b.Fatal(err)
	}
	memo := newAIWorkAdmissionCache(4, 8<<20)
	if err := memo.validate(data); err != nil {
		b.Fatal(err)
	}
	b.Run("CanonicalOriginal", func(b *testing.B) {
		b.ReportAllocs()
		for n := 0; n < b.N; n++ {
			if err := originalAIWorkDataAdmission(data); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("CanonicalAdmitted", func(b *testing.B) {
		b.ReportAllocs()
		for n := 0; n < b.N; n++ {
			if err := memo.validate(data); err != nil {
				b.Fatal(err)
			}
		}
	})
	control := &AIControlState{Version: AIControllerVersion, GameID: 7, Players: []AIPlayerWork{{PlayerID: "own", Turn: 2, Sequence: 9007199254740993, Data: data}}}
	b.Run("ControlOriginal", func(b *testing.B) {
		b.ReportAllocs()
		for n := 0; n < b.N; n++ {
			if _, err := jsonCodecCopy(reflect.ValueOf(control)); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("ControlPrepared", func(b *testing.B) {
		b.ReportAllocs()
		for n := 0; n < b.N; n++ {
			if _, err := copyJSONValue(reflect.ValueOf(control)); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func TestPrivateWorkRepeatedCanonicalAdmissionDoesNotReparseBytes(t *testing.T) {
	data := canonicalPreparedWorkData()
	if err := validateAIWorkData(data); err != nil {
		t.Fatal(err)
	}
	allocations := testing.AllocsPerRun(64, func() {
		if err := validateAIWorkData(data); err != nil {
			t.Fatal(err)
		}
	})
	if allocations != 0 {
		t.Fatalf("repeated exact canonical work bytes reparsed: %.0f allocations", allocations)
	}
}

type plainControlCopyReference AIControlState

func TestPrivateControlTypedCopyDoesNotReparseHistoryEnvelope(t *testing.T) {
	control := AIControlState{Version: AIControllerVersion, GameID: 7, RulesHash: strings.Repeat("a", 64), CatalogHash: strings.Repeat("b", 64), Players: []AIPlayerWork{{PlayerID: "own", Turn: 2, Sequence: 9007199254740993, Data: canonicalPreparedWorkData()}}}
	measure := func(value any) float64 {
		return testing.AllocsPerRun(1024, func() {
			if _, err := copyJSONValue(reflect.ValueOf(value)); err != nil {
				t.Fatal(err)
			}
		})
	}
	reference := plainControlCopyReference(control)
	for _, pair := range [][2]any{{control, reference}, {&control, &reference}} {
		got, want := measure(pair[0]), measure(pair[1])
		if got > want+8 {
			t.Fatal("typed control reparses guarded envelope", got, want)
		}
	}
}

func TestPrivateControlFirstAdmissionRetainsRawHistoryGuards(t *testing.T) {
	for _, field := range []string{"ordinary_body_history_version", "diplomatic_history_version", "physical_body_history_version", "evidence_verification_version"} {
		for _, raw := range []string{`{"` + field + `":null}`, `{"` + field + `":"v","` + field + `":"v"}`} {
			var control AIControlState
			if err := json.Unmarshal([]byte(raw), &control); err == nil {
				t.Fatal("untrusted history envelope bypassed raw guard")
			}
		}
	}
}

func TestPrivateControlFullOwnedStateMatchesJSONRoundtrip(t *testing.T) {
	state := fixtureState()
	state.Players[0].Controller = ControllerAI
	work, err := NewAIPlayerWork(state.Players[0].ID, 1, 1, canonicalPreparedWorkData())
	if err != nil {
		t.Fatal(err)
	}
	state.AIControl = &AIControlState{Version: AIControllerVersion, GameID: 7, RulesHash: state.Rules.ContentHash, CatalogHash: strings.Repeat("a", 64), Players: []AIPlayerWork{work}}
	raw, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	var want State
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	if err := normalizeState(&want); err != nil {
		t.Fatal(err)
	}
	got, err := cloneOwnedState(state)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal("complete control state changed from JSON clone", err)
	}
	got.AIControl.Players[0].Data[0] = '!'
	got.AIControl.Players[0].PlayerID = "changed"
	if state.AIControl.Players[0].Data[0] == '!' || state.AIControl.Players[0].PlayerID == "changed" {
		t.Fatal("execution clone borrowed private work")
	}
	for _, control := range []*AIControlState{nil, {}, {Players: []AIPlayerWork{}}} {
		raw, err := json.Marshal(control)
		if err != nil {
			t.Fatal(err)
		}
		var want *AIControlState
		if err := json.Unmarshal(raw, &want); err != nil {
			t.Fatal(err)
		}
		value, err := copyJSONValue(reflect.ValueOf(control))
		if err != nil || !reflect.DeepEqual(value.Interface(), want) {
			t.Fatal("nil/empty control pointer semantics changed", err)
		}
	}
}

func TestPrivateControlOwnedCopyMatchesOriginalJSONAndKeepsRawByteData(t *testing.T) {
	for _, data := range [][]byte{nil, {}, canonicalPreparedWorkData(), {0xff, 0, 1}} {
		original := AIControlState{Version: AIControllerVersion, GameID: 7, RulesHash: "bad-utf8-\xff", Players: []AIPlayerWork{{PlayerID: "own", Turn: 2, Sequence: 9007199254740993, Data: data}}}
		raw, err := json.Marshal(original)
		if err != nil {
			t.Fatal(err)
		}
		var want AIControlState
		if err := json.Unmarshal(raw, &want); err != nil {
			t.Fatal(err)
		}
		value, err := copyJSONValue(reflect.ValueOf(original))
		if err != nil {
			t.Fatal(err)
		}
		got := value.Interface().(AIControlState)
		if !reflect.DeepEqual(got, want) {
			t.Fatal("control copy differs from original JSON codec", got, want)
		}
		before := append([]byte(nil), original.Players[0].Data...)
		got.Players[0].PlayerID = "changed"
		if len(got.Players[0].Data) > 0 {
			got.Players[0].Data[0] = '!'
		}
		if original.Players[0].PlayerID != "own" || !bytes.Equal(before, original.Players[0].Data) {
			t.Fatal("private controller graph borrowed input")
		}
	}
}
