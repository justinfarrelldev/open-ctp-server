package ai

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func diplomaticDecodeFixture() persistentDiplomaticCheckpoint {
	s := diplomaticSnapshotCopyFixture().state
	return persistentDiplomaticCheckpoint{State: s, Base: &s, ReadTurn: 1, ReadRevision: 2, ReadSequence: 3, WorkSequence: 9007199254740993}
}
func diplomaticDecodeEnvelope(t testing.TB, r persistentDiplomaticCheckpoint) []byte {
	t.Helper()
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	raw, err := json.Marshal(controllerComponentEnvelope{Data: data, SHA256: hex.EncodeToString(sum[:])})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// Frozen original context/envelope/strict-target/canonical decoder, no new cache.
func originalDiplomaticRecordDecode(ctx context.Context, raw []byte, maxBytes int) (r persistentDiplomaticCheckpoint, err error) {
	if ctx == nil {
		return r, fmt.Errorf("controller component requires context")
	}
	if err := ctx.Err(); err != nil {
		return r, err
	}
	if maxBytes < 1 || maxBytes > engine.MaxAIWorkBytes || len(raw) == 0 || len(raw) > 2*maxBytes+512 {
		return r, fmt.Errorf("controller component envelope exceeds bound")
	}
	data, err := preparedControllerEnvelopeData(raw, maxBytes)
	if err != nil {
		return r, err
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&r); err != nil {
		return r, err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return r, fmt.Errorf("trailing controller component JSON")
	}
	canonical, err := json.Marshal(&r)
	if err != nil || !bytes.Equal(canonical, data) {
		return r, fmt.Errorf("noncanonical controller component")
	}
	return r, ctx.Err()
}

func BenchmarkDiplomaticRecordDecode(b *testing.B) {
	raw := diplomaticDecodeEnvelope(b, diplomaticDecodeFixture())
	ctx := context.Background()
	for _, kind := range []string{"original", "hot", "cold"} {
		b.Run(kind, func(b *testing.B) {
			memo := newDiplomaticDecodedMemo(4, diplomaticDecodedLimit)
			b.ReportAllocs()
			for n := 0; n < b.N; n++ {
				var err error
				switch kind {
				case "original":
					diplomaticDecodeSink, err = originalDiplomaticRecordDecode(ctx, raw, maxPersistentDiplomaticCheckpointBytes)
				case "hot":
					diplomaticDecodeSink, err = memo.decode(ctx, raw, maxPersistentDiplomaticCheckpointBytes)
				case "cold":
					memo = newDiplomaticDecodedMemo(4, diplomaticDecodedLimit)
					diplomaticDecodeSink, err = memo.decode(ctx, raw, maxPersistentDiplomaticCheckpointBytes)
				}
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func FuzzDiplomaticRecordPreparedDecodeMatchesOriginal(f *testing.F) {
	f.Add(diplomaticDecodeEnvelope(f, diplomaticDecodeFixture()))
	f.Add([]byte(`{}`))
	memo := newDiplomaticDecodedMemo(4, diplomaticDecodedLimit)
	f.Fuzz(func(t *testing.T, raw []byte) {
		if len(raw) > 65536 {
			return
		}
		want, we := originalDiplomaticRecordDecode(context.Background(), raw, 32768)
		got, ge := memo.decode(context.Background(), raw, 32768)
		if (we == nil) != (ge == nil) || we != nil && we.Error() != ge.Error() || we == nil && !reflect.DeepEqual(want, got) {
			t.Fatal("prepared fixed-target decoder diverged from original", we, ge)
		}
	})
}

var diplomaticDecodeSink persistentDiplomaticCheckpoint

func TestDiplomaticRecordPreparationAvoidsRepeatedStrictTargetReparse(t *testing.T) {
	raw := diplomaticDecodeEnvelope(t, diplomaticDecodeFixture())
	ctx := context.Background()
	old := testing.AllocsPerRun(32, func() {
		var err error
		diplomaticDecodeSink, err = originalDiplomaticRecordDecode(ctx, raw, maxPersistentDiplomaticCheckpointBytes)
		if err != nil {
			panic(err)
		}
	})
	got := testing.AllocsPerRun(32, func() {
		var err error
		diplomaticDecodeSink, err = preparedPersistentDiplomaticRecord(ctx, raw, maxPersistentDiplomaticCheckpointBytes)
		if err != nil {
			panic(err)
		}
	})
	t.Logf("original target %.0falloc; actual %.0falloc", old, got)
	if got+16 >= old {
		t.Fatal("complete typed checkpoint reparsed on every read")
	}
}
func TestDiplomaticRecordPreparationColdMetadataDoesNotAllocatePerField(t *testing.T) {
	raw := diplomaticDecodeEnvelope(t, diplomaticDecodeFixture())
	ctx := context.Background()
	old := testing.AllocsPerRun(32, func() {
		diplomaticDecodeSink, _ = originalDiplomaticRecordDecode(ctx, raw, maxPersistentDiplomaticCheckpointBytes)
	})
	memo := newDiplomaticDecodedMemo(4, diplomaticDecodedLimit)
	_, _ = memo.decode(ctx, raw, maxPersistentDiplomaticCheckpointBytes)
	hot := testing.AllocsPerRun(32, func() { diplomaticDecodeSink, _ = memo.decode(ctx, raw, maxPersistentDiplomaticCheckpointBytes) })
	cold := testing.AllocsPerRun(32, func() {
		m := newDiplomaticDecodedMemo(4, diplomaticDecodedLimit)
		var err error
		diplomaticDecodeSink, err = m.decode(ctx, raw, maxPersistentDiplomaticCheckpointBytes)
		if err != nil {
			panic(err)
		}
	})
	t.Logf("old=%.0f hot=%.0f cold=%.0f", old, hot, cold)
	if cold > old+hot+64 {
		t.Fatal("typed heap accounting allocates per value/field")
	}
}
func TestDiplomaticRecordPreparationOwnsCompleteGraph(t *testing.T) {
	raw := diplomaticDecodeEnvelope(t, diplomaticDecodeFixture())
	input := append([]byte(nil), raw...)
	want, err := originalDiplomaticRecordDecode(context.Background(), raw, maxPersistentDiplomaticCheckpointBytes)
	if err != nil {
		t.Fatal(err)
	}
	got, err := preparedPersistentDiplomaticRecord(context.Background(), raw, maxPersistentDiplomaticCheckpointBytes)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal("whole original decoder output changed", err)
	}
	got.State.Peers[0].PlayerID = "changed"
	*got.State.Peers[0].LastIncursion = 98
	*got.Base.Source.Default.NoWarTrustBonus = 99
	got.Base.Participants[0] = "changed"
	again, err := preparedPersistentDiplomaticRecord(context.Background(), raw, maxPersistentDiplomaticCheckpointBytes)
	if err != nil || !reflect.DeepEqual(again, want) || !bytes.Equal(raw, input) {
		t.Fatal("parsed record borrowed mutable memory", err)
	}
}
