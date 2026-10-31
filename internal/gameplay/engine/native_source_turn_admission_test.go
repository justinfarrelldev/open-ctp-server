package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
)

func TestNativeSourceFrameClosedHeaderMissingHistoryAndNoRawInitialActorSubstitution(t *testing.T) {
	state := nativeSourceTurnFixture(t, turns.ModeSequential)
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil {
		t.Fatal(err)
	}
	header := object["native_source_turn"]
	for _, replacement := range []string{`null`, string(header[:len(header)-1]) + `,"stage":"physical-resolution"}`, string(header[:len(header)-1]) + `,"foreign":true}`, `{}`} {
		object["native_source_turn"] = json.RawMessage(replacement)
		forged, _ := json.Marshal(object)
		if _, err := DecodeCanonicalStateJSON(forged); err == nil {
			t.Fatal("malformed/duplicate source frame metadata admitted", replacement)
		}
	}
	corrupt := state
	copy := *state.NativeSourceTurn
	copy.Actor = "aaa"
	corrupt.NativeSourceTurn = &copy
	if _, err := CurrentNativeSourceExecutionFrame(corrupt); err == nil {
		t.Fatal("lexically first participant replaced actual first native birth")
	}
	missing := state
	missing.NativeSourceTurn = nil
	if _, err := CanonicalStateJSON(missing); err != nil {
		t.Fatal("selected nil pre-constructor UNKNOWN was invalid", err)
	}
	command := Command{SchemaVersion: CommandSchemaV1, ID: "missing", ActorPlayerID: "zzz", Type: CommandMoveUnit, Payload: []byte(`{"unit_id":"mover","path":["t1"]}`)}
	if _, _, _, err := ApplyContext(context.Background(), missing, command, missing.Rules, fixtureSources()); err == nil {
		t.Fatal("selected missing source history used legacy fallback")
	}
}
func TestNativeSourceTurnUnavailableEndCallbacksRejectActualOrdinaryResolutionAtomically(t *testing.T) {
	state := nativeSourceTurnFixture(t, turns.ModeSimultaneous)
	sources := fixtureSources()
	queued := Command{SchemaVersion: CommandSchemaV1, ID: "queued", ActorPlayerID: "zzz", Type: CommandMoveUnit, Payload: []byte(`{"unit_id":"mover","path":["t1"]}`)}
	var err error
	state, _, _, err = ApplyContext(context.Background(), state, queued, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	state, _, _, err = ApplyContext(context.Background(), state, Command{SchemaVersion: CommandSchemaV1, ID: "first-close", ActorPlayerID: "zzz", Type: CommandRoundComplete}, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := CanonicalStateJSON(state)
	oldIDs := sources.IDs.(*sequenceIDs).next
	_, events, _, err := ApplyContext(context.Background(), state, Command{SchemaVersion: CommandSchemaV1, ID: "actual-resolve", ActorPlayerID: "aaa", Type: CommandRoundComplete}, state.Rules, sources)
	if !errors.Is(err, ErrNativeSourceTurnCallbacksUnavailable) || len(events) != 0 {
		t.Fatal("unimplemented source end/begin became legacy successful next year", err, events)
	}
	after, _ := CanonicalStateJSON(state)
	if !bytes.Equal(before, after) || state.Phase.Turn != 1 || state.Units[0].TileID != "t0" || sources.IDs.(*sequenceIDs).next != oldIDs {
		t.Fatal("failed source callback graph committed body/year/frame/ID/RNG")
	}
}

type cancelNativeSourceClock struct{ cancel context.CancelFunc }

func (c cancelNativeSourceClock) Now() time.Time { c.cancel(); return time.Unix(100, 0) }
func TestApplyContextCancellationAfterActualBodyDoesNotAllocateEventIdentity(t *testing.T) {
	state := nativeSourceTurnFixture(t, turns.ModeSequential)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sources := fixtureSources()
	sources.Clock = cancelNativeSourceClock{cancel: cancel}
	before, _ := CanonicalStateJSON(state)
	command := Command{SchemaVersion: CommandSchemaV1, ID: "body-before-cancel", ActorPlayerID: "zzz", Type: CommandMoveUnit, Payload: []byte(`{"unit_id":"mover","path":["t1"]}`)}
	if _, _, _, err := ApplyContext(ctx, state, command, state.Rules, sources); err != context.Canceled {
		t.Fatal("actual post-body context not checked", err)
	}
	after, _ := CanonicalStateJSON(state)
	if !bytes.Equal(before, after) || sources.IDs.(*sequenceIDs).next != 0 {
		t.Fatal("canceled actual source body published identity/state/RNG")
	}
}
