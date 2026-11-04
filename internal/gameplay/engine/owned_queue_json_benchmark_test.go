package engine

import (
	"encoding/json"
	"reflect"
	"testing"
)

type originalQueueJSONReference TurnPolicyCommand

func (q *originalQueueJSONReference) UnmarshalJSON(raw []byte) error {
	value, err := originalQueueEnvelopeDecode(raw)
	if err == nil {
		*q = originalQueueJSONReference(value)
	}
	return err
}

func BenchmarkQueuedEnvelopeJSONWork(b *testing.B) {
	queue := make([]TurnPolicyCommand, 128)
	old := make([]originalQueueJSONReference, len(queue))
	for n := range queue {
		queue[n] = TurnPolicyCommand{Kind: "action", ActorID: "own", CommandID: "queued", ReceiptSequence: 9007199254740993, Payload: json.RawMessage(`{"type":"queue-production","payload":{"city_id":"city","item":{"id":"U0","kind":"unit","cost":5}}}`)}
		old[n] = originalQueueJSONReference(queue[n])
	}
	b.Run("OwnedOriginal", func(b *testing.B) {
		b.ReportAllocs()
		v := reflect.ValueOf(old)
		for n := 0; n < b.N; n++ {
			if _, err := jsonCodecCopy(v); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("OwnedPrepared", func(b *testing.B) {
		b.ReportAllocs()
		v := reflect.ValueOf(queue)
		for n := 0; n < b.N; n++ {
			if _, err := copyJSONValue(v); err != nil {
				b.Fatal(err)
			}
		}
	})
	raw, err := json.Marshal(queue)
	if err != nil {
		b.Fatal(err)
	}
	b.Run("DecodeOriginal", func(b *testing.B) {
		b.ReportAllocs()
		for n := 0; n < b.N; n++ {
			var next []originalQueueJSONReference
			if err := json.Unmarshal(raw, &next); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("DecodeAbsentGuard", func(b *testing.B) {
		b.ReportAllocs()
		for n := 0; n < b.N; n++ {
			var next []TurnPolicyCommand
			if err := json.Unmarshal(raw, &next); err != nil {
				b.Fatal(err)
			}
		}
	})
}
