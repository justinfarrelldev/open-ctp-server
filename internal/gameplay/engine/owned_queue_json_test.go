package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

type plainQueueCopyReference TurnPolicyCommand

// Include the unavoidable public custom-Unmarshal delegation overhead in the
// baseline; the optimization removes token guarding, not ordinary JSON decoding.
type delegatedQueueReference plainQueueCopyReference

func (q *delegatedQueueReference) UnmarshalJSON(raw []byte) error {
	return json.Unmarshal(raw, (*plainQueueCopyReference)(q))
}

func TestOwnedQueueCopyDoesNotReparseTypedEnvelopes(t *testing.T) {
	queue := make([]TurnPolicyCommand, 128)
	reference := make([]plainQueueCopyReference, len(queue))
	for n := range queue {
		queue[n] = TurnPolicyCommand{Kind: "action", ActorID: "own", CommandID: fmt.Sprint("q-", n), Payload: json.RawMessage(`{"type":"queue-production","payload":{"city_id":"city","item":{"id":"U0","kind":"unit","cost":5}}}`)}
		reference[n] = plainQueueCopyReference(queue[n])
	}
	measure := func(value any) float64 {
		// Race builds deliberately discard sync.Pool entries randomly. Average
		// enough complete copies for the SAME +8 allocation gate; five samples
		// confounded JSON pool churn with envelope reparsing.
		return testing.AllocsPerRun(1024, func() {
			if _, err := copyJSONValue(reflect.ValueOf(value)); err != nil {
				t.Fatal(err)
			}
		})
	}
	want, got := measure(reference), measure(queue)
	if got > want+8 {
		t.Fatal("typed queued-command envelopes reparsed", got, want)
	}
}

func TestOwnedQueueCopyMatchesCompleteJSONSemanticsAndOwnsNestedPayload(t *testing.T) {
	for _, payload := range []json.RawMessage{nil, []byte(`null`), []byte(` {"z":"<tag>","a":9007199254740993} `), []byte(`"\u003c"`)} {
		original := []TurnPolicyCommand{{Kind: "action", ActorID: "invalid-\xff", CommandID: "command", Payload: payload}}
		raw, err := json.Marshal(original)
		if err != nil {
			t.Fatal(err)
		}
		var want []TurnPolicyCommand
		if err := json.Unmarshal(raw, &want); err != nil {
			t.Fatal(err)
		}
		copied, err := copyJSONValue(reflect.ValueOf(original))
		if err != nil {
			t.Fatal(err)
		}
		got := copied.Interface().([]TurnPolicyCommand)
		if !reflect.DeepEqual(got, want) {
			t.Fatal("typed queued copy changed codec semantics", got, want)
		}
		if len(got[0].Payload) > 0 {
			before := append([]byte(nil), original[0].Payload...)
			got[0].Payload[0] = '!'
			if !bytes.Equal(original[0].Payload, before) {
				t.Fatal("queue payload borrowed original")
			}
		}
	}
	// A typed wrapper does not authorize bypassing a nested selected codec.
	invalid := []TurnPolicyCommand{{NativePhysicalBinding: &NativeQueuedPhysicalBinding{Version: "invented"}}}
	if _, err := copyJSONValue(reflect.ValueOf(invalid)); err == nil {
		t.Fatal("typed-copy exception bypassed nested physical binding admission")
	}
}

func TestOwnedQueueCopyOwnsActualNativeBindingsAndMatchesWholeStateRoundtrip(t *testing.T) {
	state := queueUpgrade(t, nativePhysicalQueueFixture(t, "human", "simultaneous"), "copy-bound-upgrade", "B")
	state.Policy.Queue[0].NativePhysicalBinding.Invalidated = &NativePhysicalQueueInvalidation{Cause: "type", UnitID: "actor", Mutation: 1}
	queue := state.Policy.Queue
	raw, err := json.Marshal(queue)
	if err != nil {
		t.Fatal(err)
	}
	var want []TurnPolicyCommand
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	copied, err := copyJSONValue(reflect.ValueOf(queue))
	if err != nil {
		t.Fatal(err)
	}
	got := copied.Interface().([]TurnPolicyCommand)
	if !reflect.DeepEqual(got, want) {
		t.Fatal("actual bound queue copy differs from original complete JSON roundtrip")
	}
	binding := got[0].NativePhysicalBinding
	binding.Units[0].UnitID = "changed"
	binding.Request[0] = '!'
	binding.Invalidated.UnitID = "changed"
	got[0].Payload[0] = '!'
	original := queue[0].NativePhysicalBinding
	if original.Units[0].UnitID == "changed" || original.Request[0] == '!' || original.Invalidated.UnitID == "changed" || queue[0].Payload[0] == '!' {
		t.Fatal("native binding graph or payload borrowed input")
	}
	// A complete valid state also traverses both validation and normalization.
	state.Policy.Queue[0].NativePhysicalBinding.Invalidated = nil
	raw, err = json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	var old State
	if err := json.Unmarshal(raw, &old); err != nil {
		t.Fatal(err)
	}
	if err := normalizeState(&old); err != nil {
		t.Fatal(err)
	}
	next, err := cloneOwnedState(state)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(next, old) {
		t.Fatal("full selected-native state differs from old JSON execution clone")
	}
}

// Frozen original queued-envelope decoder (only signature/name adapted).
func originalQueueEnvelopeDecode(raw []byte) (TurnPolicyCommand, error) {
	var value plainQueueCopyReference
	d := json.NewDecoder(bytes.NewReader(raw))
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		return TurnPolicyCommand{}, fmt.Errorf("queued command requires object")
	}
	seen := false
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return TurnPolicyCommand{}, err
		}
		var child json.RawMessage
		if err := d.Decode(&child); err != nil {
			return TurnPolicyCommand{}, err
		}
		if strings.EqualFold(key.(string), "native_physical_binding") {
			if key != "native_physical_binding" || seen || bytes.Equal(bytes.TrimSpace(child), []byte("null")) {
				return TurnPolicyCommand{}, fmt.Errorf("duplicate/null/aliased physical queue binding")
			}
			seen = true
		}
	}
	if err := json.Unmarshal(raw, &value); err != nil {
		return TurnPolicyCommand{}, err
	}
	return TurnPolicyCommand(value), nil
}

func TestQueueBindingAbsenceProofKeepsEscapedUnicodeAliasedAndMalformedGuards(t *testing.T) {
	corpus := []string{`{}`, `{"kind":"action","payload":{"a":9007199254740993}}`, `{"KIND":"first","kind":"last"}`, `{"kind":1}`, `null`, `[]`, `{} {}`, `{"kind":"unterminated}`, `{"native_physical_binding":null}`, `{"NATIVE_PHYSICAL_BINDING":null}`, `{"native_physical_bindi\u006eg":null}`, `{"native_phyſical_binding":null}`, `{"kind":"native_physical_binding"}`, `{"payload":{"native_physical_binding":null}}`, `{"kind":"\\escaped"}`, `{"kind":"é"}`, `{"native_physical_binding":{},"native_physical_binding":null}`}
	for _, raw := range corpus {
		want, wantErr := originalQueueEnvelopeDecode([]byte(raw))
		var got TurnPolicyCommand
		err := json.Unmarshal([]byte(raw), &got)
		if (err == nil) != (wantErr == nil) {
			t.Fatal("raw admission changed", raw, err, wantErr)
		}
		if err == nil && !reflect.DeepEqual(got, want) {
			t.Fatal("legacy full decoded payload changed", raw, got, want)
		}
	}
	for _, raw := range []string{`{"native_physical_binding":null}`, `{"NATIVE_PHYSICAL_BINDING":null}`, `{"native_physical_bindi\u006eg":null}`, `{"native_phyſical_binding":null}`, `{"kind":"\\escaped"}`, `{"kind":"é"}`} {
		if physicalQueueBindingAbsent([]byte(raw)) {
			t.Fatal("uncertain optional selector falsely proven absent", raw)
		}
	}
}

func TestAbsentPhysicalQueueBindingDecodesWithoutTokenizingEveryLegacyField(t *testing.T) {
	raw := []byte(`{"kind":"action","actor_id":"own","command_id":"q","receipt_sequence":9007199254740993,"payload":{"type":"queue-production","payload":{"city_id":"city"}}}`)
	baseline := testing.AllocsPerRun(20, func() {
		var q delegatedQueueReference
		if err := json.Unmarshal(raw, &q); err != nil {
			t.Fatal(err)
		}
	})
	actual := testing.AllocsPerRun(20, func() {
		var q TurnPolicyCommand
		if err := json.Unmarshal(raw, &q); err != nil {
			t.Fatal(err)
		}
	})
	if actual > baseline+3 {
		t.Fatal("absent optional guard reparsed legacy fields", actual, baseline)
	}
}
