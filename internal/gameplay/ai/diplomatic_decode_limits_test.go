package ai

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestDiplomaticRecordDecodeCurrentBoundsErrorsAndCancellationMatchOriginal(t *testing.T) {
	raw := diplomaticDecodeEnvelope(t, diplomaticDecodeFixture())
	memo := newDiplomaticDecodedMemo(4, diplomaticDecodedLimit)
	if _, err := memo.decode(context.Background(), raw, maxPersistentDiplomaticCheckpointBytes); err != nil {
		t.Fatal(err)
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	for _, ctx := range []context.Context{nil, canceled, context.Background()} {
		for _, bound := range []int{-1, 0, 1, len(raw) / 4, maxPersistentDiplomaticCheckpointBytes, engine.MaxAIWorkBytes + 1} {
			for _, input := range [][]byte{nil, []byte(`{`), []byte(`null`), []byte(`{"data":"bad","sha256":"bad"}`), raw, append(append([]byte(nil), raw...), []byte(` {}`)...)} {
				want, we := originalDiplomaticRecordDecode(ctx, input, bound)
				got, ge := memo.decode(ctx, input, bound)
				if (we == nil) != (ge == nil) || we != nil && we.Error() != ge.Error() || we == nil && !reflect.DeepEqual(want, got) {
					t.Fatalf("current bound/context/codec changed: max=%d original=%v actual=%v", bound, we, ge)
				}
			}
		}
	}
	// Valid envelope/checksum around strict-target attacks, not merely outer errors.
	for _, mutate := range []func([]byte) []byte{func(b []byte) []byte { return append(b, []byte(` {}`)...) }, func(b []byte) []byte { return bytes.Replace(b, []byte(`"state":`), []byte(`"unknown":0,"state":`), 1) }, func(b []byte) []byte { return append([]byte(" "), b...) }, func(b []byte) []byte { return bytes.Replace(b, []byte(`"read_turn":1`), []byte(`"read_turn":null`), 1) }} {
		data, _ := json.Marshal(diplomaticDecodeFixture())
		data = mutate(data)
		attack := diplomaticEnvelopeBytes(t, data)
		_, we := originalDiplomaticRecordDecode(context.Background(), attack, maxPersistentDiplomaticCheckpointBytes)
		_, ge := memo.decode(context.Background(), attack, maxPersistentDiplomaticCheckpointBytes)
		if we == nil || ge == nil || we.Error() != ge.Error() {
			t.Fatal("strict target attack changed", we, ge)
		}
	}
}
func diplomaticEnvelopeBytes(t testing.TB, data []byte) []byte {
	t.Helper()
	sum := sha256.Sum256(data)
	raw, err := json.Marshal(controllerComponentEnvelope{Data: data, SHA256: hex.EncodeToString(sum[:])})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
func TestDiplomaticRecordDecodeFIFOAccountingAndNoErrorRetention(t *testing.T) {
	memo := newDiplomaticDecodedMemo(2, diplomaticDecodedLimit)
	keys := [][]byte{}
	for n := 0; n < 3; n++ {
		r := diplomaticDecodeFixture()
		r.ReadRevision = int64(n)
		raw := diplomaticDecodeEnvelope(t, r)
		keys = append(keys, raw)
		if _, err := memo.decode(context.Background(), raw, maxPersistentDiplomaticCheckpointBytes); err != nil {
			t.Fatal(err)
		}
		if n == 1 {
			if _, err := memo.decode(context.Background(), keys[0], maxPersistentDiplomaticCheckpointBytes); err != nil {
				t.Fatal(err)
			}
		}
	}
	first, _ := preparedControllerEnvelopeData(keys[0], maxPersistentDiplomaticCheckpointBytes)
	second, _ := preparedControllerEnvelopeData(keys[1], maxPersistentDiplomaticCheckpointBytes)
	if _, ok := memo.load(first); ok {
		t.Fatal("hit incorrectly refreshed FIFO lifetime")
	}
	if _, ok := memo.load(second); !ok {
		t.Fatal("FIFO evicted newer entry")
	}
	var total uint64
	for _, entry := range memo.fifo {
		weight, ok := diplomaticRecordWeight(entry.record, uint64(len(entry.key)), memo.limit)
		if !ok || weight != entry.weight {
			t.Fatal("retained graph/key accounting changed")
		}
		total += weight
	}
	if total != memo.used || memo.used > memo.limit || len(memo.entries) != 2 {
		t.Fatal("unbounded/incorrect retention accounting")
	}
	for _, m := range []*diplomaticDecodedMemo{newDiplomaticDecodedMemo(0, diplomaticDecodedLimit), newDiplomaticDecodedMemo(4, 1)} {
		if _, err := m.decode(context.Background(), keys[0], maxPersistentDiplomaticCheckpointBytes); err != nil || len(m.entries) != 0 || m.used != 0 {
			t.Fatal("disabled/oversized fallback failed", err)
		}
	}
	used := memo.used
	for n := 0; n < 3; n++ {
		if _, err := memo.decode(context.Background(), []byte(`{"data":"?"}`), maxPersistentDiplomaticCheckpointBytes); err == nil {
			t.Fatal("malformed envelope admitted")
		}
	}
	if memo.used != used {
		t.Fatal("error result retained")
	}
	r := diplomaticDecodeFixture()
	r.State.Participants = []string{strings.Repeat("x", 5000)}
	w, ok := diplomaticRecordWeight(r, 100, 1<<20)
	if !ok || w <= uint64(reflect.TypeOf(r).Size())+5000 {
		t.Fatal("typed strings/backing ignored")
	}
	if _, ok := diplomaticRecordWeight(r, 100, w-1); ok {
		t.Fatal("typed graph exceeded retention bound")
	}
}
func TestDiplomaticRecordDecodeConcurrentEvictionAndIndependentOutputs(t *testing.T) {
	memo := newDiplomaticDecodedMemo(2, diplomaticDecodedLimit)
	var wg sync.WaitGroup
	for n := 0; n < 8; n++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			r := diplomaticDecodeFixture()
			r.ReadRevision = int64(n)
			raw := diplomaticDecodeEnvelope(t, r)
			want, e := originalDiplomaticRecordDecode(context.Background(), raw, maxPersistentDiplomaticCheckpointBytes)
			if e != nil {
				t.Error(e)
				return
			}
			for j := 0; j < 12; j++ {
				got, e := memo.decode(context.Background(), raw, maxPersistentDiplomaticCheckpointBytes)
				if e != nil || !reflect.DeepEqual(got, want) {
					t.Error("concurrent decode changed", e)
					return
				}
				got.State.Participants[0] = "owned mutation"
			}
		}(n)
	}
	wg.Wait()
	if len(memo.entries) > 2 || memo.used > memo.limit {
		t.Fatal("concurrent retention exceeded limit")
	}
}
func TestDiplomaticParsedMemoNeverApprovesCurrentActorOrSourceReplay(t *testing.T) {
	ctx := context.Background()
	p := persistentDiplomacyProgram(t)
	in := diplomaticRuntimeInput(p)
	in.Projection.Diplomacy.DiplomaticHistoryVersion = engine.AIDiplomaticObservationVersion2
	m, err := NewPersistentDiplomacy(ctx, in, p, "P", PersistentDiplomacyVersion)
	if err != nil {
		t.Fatal(err)
	}
	tr, err := PreparePersistentDiplomacyCheckpoint(ctx, in, p, m)
	if err != nil {
		t.Fatal(err)
	}
	in.Work = &tr.Next
	root, err := controllerWorkRoot(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	for n := 0; n < 2; n++ {
		if _, err := persistentDiplomaticRecordFromRoot(ctx, in, root); err != nil {
			t.Fatal(err)
		}
	}
	for name, change := range map[string]func(*ControllerInput){"game": func(i *ControllerInput) { i.GameID++ }, "actor": func(i *ControllerInput) { i.Projection.ViewerPlayerID = "other" }, "turn": func(i *ControllerInput) { i.Projection.Turn = 0 }, "rules": func(i *ControllerInput) { i.RulesHash = strings.Repeat("1", 64) }, "catalog": func(i *ControllerInput) { i.CatalogHash = strings.Repeat("2", 64) }} {
		t.Run(name, func(t *testing.T) {
			bad := in
			change(&bad)
			if _, err := persistentDiplomaticRecordFromRoot(ctx, bad, root); err == nil {
				t.Fatal("pure parsed representation laundered changed current binding")
			}
		})
	}
	record, err := preparedPersistentDiplomaticRecord(ctx, root[persistentDiplomaticWorkKey], maxPersistentDiplomaticCheckpointBytes)
	if err != nil {
		t.Fatal(err)
	}
	record.State.FriendCount = 1
	forged := diplomaticDecodeEnvelope(t, record)
	for n := 0; n < 2; n++ {
		if _, err := preparedPersistentDiplomaticRecord(ctx, forged, maxPersistentDiplomaticCheckpointBytes); err != nil {
			t.Fatal("representation fixture not parseable", err)
		}
	}
	badRoot := map[string]json.RawMessage{persistentDiplomaticWorkKey: forged}
	if _, err := persistentDiplomaticRecordFromRoot(ctx, in, badRoot); err == nil {
		t.Fatal("parsed bytes laundered a fabricated source state")
	}
}
