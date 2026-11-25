package service

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestBoardingReceiptSelectionIncludesClearedQueueAtActualCloseout(t *testing.T) {
	prior := engine.State{Policy: engine.TurnPolicyState{Queue: []engine.TurnPolicyCommand{{Kind: "action", Payload: json.RawMessage(`{"type":"embark-unit","payload":{"boarding_version":"ctp2-army-boarding-v1"}}`)}}}}
	format, err := resultFormatForCommand(engine.State{}, CommandRequest{Type: engine.CommandRoundComplete}, prior.Policy.Queue)
	if err != nil || format != BoardingGameplayResultVersion {
		t.Fatal("actual deferred boarding closeout lost exact receipt selection", format, err)
	}
}
func TestBoardingExactReceiptOwnsFullProjectionThroughJSONBOrder(t *testing.T) {
	result := Result{ResultFormat: BoardingGameplayResultVersion, Revision: 9007199254740993, ReceiptID: "board", EventCursor: 9007199254740995, ViewerProjection: json.RawMessage(`{"z":9007199254740993,"cargo":["p2","p1"],"a":0}`)}
	public, stored, err := encodeStoredResult(result)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(stored, &fields); err != nil {
		t.Fatal(err)
	}
	reordered, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := decodeStoredResult(reordered)
	if err != nil {
		t.Fatal(err)
	}
	again, err := json.Marshal(decoded)
	if err != nil || !bytes.Equal(public, again) {
		t.Fatal("exact boarding receipt rounded or reordered owner projection", string(again), err)
	}
}
