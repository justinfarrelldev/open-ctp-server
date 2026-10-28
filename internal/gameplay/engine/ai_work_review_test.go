package engine

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestAIWorkMechanicsRejectionDoesNotAdvanceProgress(t *testing.T) {
	// Review invariant: a real admitted command type can fail its mechanics after
	// cloning. No controller work, source IDs or RNG may be consumed by that failure.
	state := aiWorkFixture()
	command := aiWorkCommand(t, state)
	command.Type = CommandFoundCity
	command.Payload = json.RawMessage(`{"unit_id":"missing","city_name":"unused"}`)
	ids := &sequenceIDs{}
	sources := fixtureSources()
	sources.IDs = ids
	original, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := Apply(state, command, state.Rules, sources); err == nil {
		t.Fatal("missing settler was accepted")
	}
	after, err := CanonicalStateJSON(state)
	if err != nil || !reflect.DeepEqual(original, after) || ids.next != 0 {
		t.Fatal("mechanics failure consumed work/source IDs")
	}
}
func TestAIWorkIncludedInGameplayHashAndOwnedOnDecodedCacheHits(t *testing.T) {
	// Review invariants: private progress is deterministic authority, not an audit
	// field. Cached save reads must also own the new pointer/slice/byte fields.
	first := aiWorkFixture()
	first.AIControl.Players = []AIPlayerWork{aiWork(t, "player-a", 1, 1, "first")}
	second := aiWorkFixture()
	second.AIControl.Players = []AIPlayerWork{aiWork(t, "player-a", 1, 1, "second")}
	h1, err := CanonicalStateHash(first)
	if err != nil {
		t.Fatal(err)
	}
	h2, err := CanonicalStateHash(second)
	if err != nil || h1 == h2 {
		t.Fatal("private work absent from gameplay hash")
	}
	raw, err := CanonicalStateJSON(first)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	cached, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	decoded.AIControl.Players[0].Data[0] = 'x'
	decoded.AIControl.Players[0].PlayerID = "changed"
	decoded.AIControl.CatalogHash = "changed"
	if cached.AIControl.CatalogHash != first.AIControl.CatalogHash || cached.AIControl.Players[0].PlayerID != "player-a" || !json.Valid(cached.AIControl.Players[0].Data) {
		t.Fatal("decoded cache aliases private work")
	}
}
