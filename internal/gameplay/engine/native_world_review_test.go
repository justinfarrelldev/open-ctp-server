package engine

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestNativeWorldConstructorCannotBackfillEventfulEmptyState(t *testing.T) {
	state, _ := nativeWorldHistoryState(t)
	state.Cities = nil
	state.Units = nil
	state.Pollution = nil
	for n := range state.Nations {
		state.Nations[n].NativeEconomy = nil
	}
	state.Revision = 9
	state.EventSequence = 12
	if err := InitializeNativeEconomyWorld(&state); err == nil || state.Pollution != nil {
		t.Fatal("eventful old empty world gained fabricated fresh history", err)
	}
}

func TestNativeWorldHistoryCannotBeHiddenByRepeatedStateEnvelope(t *testing.T) {
	state, _ := nativeWorldHistoryState(t)
	raw, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	forged := append(append([]byte{}, raw[:len(raw)-1]...), []byte(`,"pollution":{"phase":0}}`)...)
	if _, err := DecodeCanonicalStateJSON(forged); err == nil {
		t.Fatal("duplicate legacy envelope discarded native world history")
	}
}

func TestNativeWorldOptionalMetadataCannotDisappearThroughNullOrDuplicate(t *testing.T) {
	state, _ := nativeWorldHistoryState(t)
	raw, err := json.Marshal(state.Pollution)
	if err != nil {
		t.Fatal(err)
	}
	for _, forged := range [][]byte{
		[]byte(`{"native":null}`),
		append(append([]byte{}, raw[:len(raw)-1]...), []byte(`,"native":null}`)...),
	} {
		var restored PollutionState
		if err := json.Unmarshal(forged, &restored); err == nil {
			t.Fatalf("native world metadata disappeared: %s", bytes.TrimSpace(forged))
		}
	}
}
