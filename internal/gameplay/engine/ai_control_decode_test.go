package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"strings"
	"testing"
)

// Frozen original order: scan/guard ALL fields, then decode the complete pin.
func originalAIControlDecode(raw []byte) (AIControlState, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return AIControlState{}, fmt.Errorf("controller pin must be object")
	}
	seen := make(map[string]bool, 2)
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return AIControlState{}, err
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return AIControlState{}, err
		}
		if key == "diplomatic_history_version" || key == "ordinary_body_history_version" || key == "evidence_verification_version" || key == "physical_body_history_version" {
			name := key.(string)
			if seen[name] || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
				return AIControlState{}, fmt.Errorf("duplicate/null AI history version %s", name)
			}
			seen[name] = true
		}
	}
	if _, err := d.Token(); err != nil {
		return AIControlState{}, err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return AIControlState{}, fmt.Errorf("trailing controller pin")
	}
	type plain AIControlState
	var out plain
	if err := json.Unmarshal(raw, &out); err != nil {
		return AIControlState{}, err
	}
	return AIControlState(out), nil
}

var controlDecodeSink AIControlState

func aiControlDecodeInput(t testing.TB) []byte {
	t.Helper()
	value := AIControlState{Version: "v1", GameID: 9007199254740993, RulesHash: strings.Repeat("a", 64), CatalogHash: strings.Repeat("b", 64), PhysicalBodyHistoryVersion: "v1", EvidenceVerificationVersion: "v1", OrdinaryBodyHistoryVersion: "v1", DiplomaticHistoryVersion: "v1", Players: []AIPlayerWork{{PlayerID: "own", Turn: 2, Sequence: 3, ContentHash: strings.Repeat("c", 64), Data: []byte(strings.Repeat("private-payload", 1024))}}}
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
func TestAIControlSinglePassAvoidsRepeatedPlayerDecode(t *testing.T) {
	raw := aiControlDecodeInput(t)
	old := testing.AllocsPerRun(64, func() {
		v, e := originalAIControlDecode(raw)
		if e != nil {
			panic(e)
		}
		controlDecodeSink = v
	})
	actual := testing.AllocsPerRun(64, func() {
		var v AIControlState
		if e := v.UnmarshalJSON(raw); e != nil {
			panic(e)
		}
		controlDecodeSink = v
	})
	t.Logf("original %.0f allocations; actual %.0f", old, actual)
	if actual >= old {
		t.Fatal("controller pin still scans/copies player bytes twice")
	}
}
func BenchmarkAIControlSinglePass(b *testing.B) {
	raw := aiControlDecodeInput(b)
	b.Run("original", func(b *testing.B) {
		b.ReportAllocs()
		for n := 0; n < b.N; n++ {
			out, err := originalAIControlDecode(raw)
			if err != nil {
				b.Fatal(err)
			}
			controlDecodeSink = out
		}
	})
	b.Run("single-pass", func(b *testing.B) {
		b.ReportAllocs()
		for n := 0; n < b.N; n++ {
			var out AIControlState
			if err := out.UnmarshalJSON(raw); err != nil {
				b.Fatal(err)
			}
			controlDecodeSink = out
		}
	})
}
func checkAIControlDecode(t *testing.T, raw []byte) {
	t.Helper()
	raw = bytes.Clone(raw)
	before := bytes.Clone(raw)
	want, we := originalAIControlDecode(raw)
	got := AIControlState{GameID: 123, Players: []AIPlayerWork{{PlayerID: "previous"}}}
	previous := got
	ge := got.UnmarshalJSON(raw)
	if (we == nil) != (ge == nil) || we != nil && we.Error() != ge.Error() || we == nil && !reflect.DeepEqual(want, got) {
		t.Fatalf("complete output/error differs for %q: old=%#v/%v actual=%#v/%v", raw, want, we, got, ge)
	}
	if ge != nil && !reflect.DeepEqual(got, previous) {
		t.Fatal("failed decoder changed receiver")
	}
	if !bytes.Equal(before, raw) {
		t.Fatal("decoder changed borrowed bytes")
	}
	if ge == nil {
		for n := range raw {
			raw[n] = '!'
		}
		if !reflect.DeepEqual(want, got) {
			t.Fatal("output borrows input")
		}
	}
}
func TestAIControlSinglePassOriginalOutputErrorsAndOwnership(t *testing.T) {
	for _, s := range []string{`{}`, `null`, `[]`, `{`, `{} {}`, `{"version":"v1","game_id":9007199254740993,"players":[{"player_id":"own","sequence":9007199254740993,"data":"AQID"}]}`, `{"players":[],"Players":null}`, `{"players":null,"p\u006cayers":[]}`, `{"game_id":"bad","diplomatic_history_version":null}`, `{"players":1,"diplomatic_history_version":"v1","diplomatic_history_version":"v1"}`, `{"players":[{"data":"invalid!"}]}`, `{"ordinary_body_history_version":null}`, `{"ordinary_body_history_version":"v1","ordinary_body_history_version":"v2"}`, `{"Ordinary_body_history_version":"v1","ordinary_body_history_version":"v2"}`, `{"playerſ":[{"player_id":"own"}],"unknown":{"secret":[1,2]}}`, `{"game_id":3,"GAME_ID":null}`, `{"players":[{"turn":1}],"players":[{}]}`, `{"players":{},"unknown":[}`, `{"version":{},"unknown":2}`, `{"diplomatic_history_version":"v1","DIPLOMATIC_HISTORY_VERSION":null}`} {
		t.Run(s, func(t *testing.T) { checkAIControlDecode(t, []byte(s)) })
	}
}
func FuzzAIControlSinglePassMatchesOriginal(f *testing.F) {
	for _, s := range []string{`{}`, `{"players":[{"data":"AQID"}]}`, `{"game_id":9007199254740993}`, `{"players":1,"diplomatic_history_version":null}`, `{"diplomatic_history_version":"v1","diplomatic_history_version":"v2"}`, `{"playerſ":[]}`} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		if len(raw) > 65536 {
			return
		}
		checkAIControlDecode(t, raw)
	})
}
