package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"
)

// Frozen first-admission validator, before the performance wrapper.
func originalAIWorkDataAdmission(data json.RawMessage) error {
	if len(data) == 0 || len(data) > MaxAIWorkBytes || !utf8.Valid(data) {
		return fmt.Errorf("invalid private AI work size/encoding")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var object map[string]any
	if err := decoder.Decode(&object); err != nil || object == nil {
		return fmt.Errorf("private AI work must be a versioned object")
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("private AI work has trailing data")
	}
	if object["schema"] != AIControllerVersion {
		return fmt.Errorf("unsupported private AI work schema")
	}
	canonical, err := json.Marshal(object)
	if err != nil || !bytes.Equal(canonical, data) {
		return fmt.Errorf("private AI work is not canonical")
	}
	return nil
}

func preparedAdmissionObject(n int) json.RawMessage {
	raw, _ := json.Marshal(map[string]any{"schema": AIControllerVersion, "z": n})
	return raw
}

func TestPrivateWorkAdmissionMemoPreservesEveryFirstAdmissionErrorAndBytes(t *testing.T) {
	cache := newAIWorkAdmissionCache(4, 4096)
	corpus := []json.RawMessage{canonicalPreparedWorkData(), preparedAdmissionObject(1), nil, {}, []byte(`null`), []byte(`[]`), []byte(`true`), []byte(`42`), []byte(`{}`), []byte(`{"schema":"wrong"}`), []byte(`{"schema":"` + AIControllerVersion + `"} `), []byte(`{"schema":"` + AIControllerVersion + `"} {}`), []byte(`{"schema":"` + AIControllerVersion + `","schema":"` + AIControllerVersion + `"}`), []byte(`{"z":1,"schema":"` + AIControllerVersion + `"}`), []byte(`{"schema":"` + AIControllerVersion + `","z":1e0}`), []byte(`{"schema":"` + AIControllerVersion + `","z":"\u003c"}`), []byte{0xff}, bytes.Repeat([]byte{'a'}, MaxAIWorkBytes+1)}
	for _, raw := range corpus {
		before := append([]byte(nil), raw...)
		want := originalAIWorkDataAdmission(raw)
		for n := 0; n < 2; n++ {
			got := cache.validate(raw)
			if (want == nil) != (got == nil) || want != nil && want.Error() != got.Error() {
				t.Fatal("first-admission behavior changed", want, got)
			}
			if !bytes.Equal(raw, before) {
				t.Fatal("admission mutated raw work")
			}
		}
		if want != nil {
			if _, found := cache.entries[string(raw)]; found {
				t.Fatal("failed admission retained")
			}
		}
	}
}

func TestPrivateWorkAdmissionMemoOwnsKeysBoundsFIFOAndDoesNotRefreshHits(t *testing.T) {
	cache := newAIWorkAdmissionCache(2, 4096)
	one, two, three := preparedAdmissionObject(1), preparedAdmissionObject(2), preparedAdmissionObject(3)
	for _, raw := range []json.RawMessage{one, two, one, three} {
		if err := cache.validate(raw); err != nil {
			t.Fatal(err)
		}
	}
	if len(cache.entries) != 2 || cache.bytes != len(two)+len(three) || len(cache.order) != 2 {
		t.Fatal("FIFO/aggregate bound changed")
	}
	if _, found := cache.entries[string(one)]; found {
		t.Fatal("hit refreshed FIFO oldest")
	}
	owned := newAIWorkAdmissionCache(2, 4096)
	raw := append(json.RawMessage(nil), one...)
	if err := owned.validate(raw); err != nil {
		t.Fatal(err)
	}
	changedSchema := bytes.Replace(one, []byte("controller-v1"), []byte("controller-v9"), 1)
	if bytes.Equal(changedSchema, one) || owned.validate(changedSchema) == nil {
		t.Fatal("same-length changed schema borrowed a cached admission")
	}
	raw[len(raw)-2] = '9'
	if err := owned.validate(raw); err != nil {
		t.Fatal(err)
	}
	if len(owned.entries) != 2 {
		t.Fatal("cache borrowed changed caller key")
	}
	if _, found := owned.entries[string(one)]; !found {
		t.Fatal("old exact owned key disappeared after caller edit")
	}
	sizeBound := newAIWorkAdmissionCache(4, len(one)+len(two)-1)
	if err := sizeBound.validate(one); err != nil {
		t.Fatal(err)
	}
	if err := sizeBound.validate(two); err != nil {
		t.Fatal(err)
	}
	if len(sizeBound.entries) != 1 || sizeBound.bytes != len(two) {
		t.Fatal("aggregate byte bound not enforced")
	}
	for _, disabled := range []*aiWorkAdmissionCache{newAIWorkAdmissionCache(0, 4096), newAIWorkAdmissionCache(2, len(one)-1), newAIWorkAdmissionCache(2, 0)} {
		if err := disabled.validate(one); err != nil {
			t.Fatal("valid oversized/disabled work became unavailable", err)
		}
		if len(disabled.entries) != 0 || disabled.bytes != 0 {
			t.Fatal("disabled or oversized work retained")
		}
	}
}

func TestPrivateWorkAdmissionMemoConcurrentDuplicatesAndEviction(t *testing.T) {
	cache := newAIWorkAdmissionCache(4, 4096)
	var wg sync.WaitGroup
	errors := make(chan error, 8)
	for worker := 0; worker < 8; worker++ {
		wg.Add(1)
		go func(offset int) {
			defer wg.Done()
			for n := 0; n < 80; n++ {
				if err := cache.validate(preparedAdmissionObject((n + offset) % 7)); err != nil {
					errors <- err
					return
				}
			}
		}(worker)
	}
	wg.Wait()
	close(errors)
	for err := range errors {
		t.Fatal(err)
	}
	if len(cache.entries) > 4 || cache.bytes > 4096 || len(cache.order) != len(cache.entries) {
		t.Fatal("concurrent misses escaped memo bounds")
	}
	sum := 0
	for _, key := range cache.order {
		if _, found := cache.entries[key]; !found {
			t.Fatal("FIFO key missing after concurrent eviction")
		}
		sum += len(key)
	}
	if sum != cache.bytes {
		t.Fatal("memo byte accounting differs from owned keys")
	}
}

func TestPrivateWorkAdmittedBytesCannotBypassActorDigestOrCurrentWorld(t *testing.T) {
	work, err := NewAIPlayerWork("player-b", 1, 1, canonicalPreparedWorkData())
	if err != nil {
		t.Fatal(err)
	}
	if err := validateAIPlayerWork(work); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*AIPlayerWork){func(w *AIPlayerWork) { w.PlayerID = " " }, func(w *AIPlayerWork) { w.Sequence = 0 }, func(w *AIPlayerWork) { w.Turn = -1 }, func(w *AIPlayerWork) { w.ContentHash = strings.Repeat("0", 64) }} {
		bad := work
		mutate(&bad)
		if err := validateAIPlayerWork(bad); err == nil {
			t.Fatal("memo authorized changed actor/turn/sequence/digest")
		}
	}
	state := fixtureState()
	state.Players[0].Controller = ControllerAI
	state.AIControl = &AIControlState{Version: AIControllerVersion, GameID: 7, RulesHash: state.Rules.ContentHash, CatalogHash: strings.Repeat("a", 64), Players: []AIPlayerWork{work}}
	if err := validateAIControl(state); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*State){func(s *State) { s.Players[0].Controller = ControllerHuman }, func(s *State) { s.Players[0].Lifecycle = PlayerLeft }, func(s *State) { s.Terminal.Ended = true }, func(s *State) { s.Phase.Turn = 0 }, func(s *State) { s.AIControl.RulesHash = "changed" }} {
		bad := state
		bad.Players = append([]Player(nil), state.Players...)
		control := *state.AIControl
		bad.AIControl = &control
		change(&bad)
		if err := validateAIControl(bad); err == nil {
			t.Fatal("memo authorized incompatible current world")
		}
	}
}
