package ai

import (
	"bytes"
	"encoding/json"
	"fmt"
	"testing"
)

var controllerEncodedSink []byte

func TestControllerEnvelopeEncodingOwnsExactlyOneOutputAllocation(t *testing.T) {
	envelope := controllerComponentEnvelope{Data: bytes.Repeat([]byte{0, 255, 128, 1}, 32), SHA256: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}
	expected, err := json.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}
	allocations := testing.AllocsPerRun(100, func() {
		controllerEncodedSink, err = marshalControllerEnvelope(envelope)
		if err != nil {
			t.Fatal(err)
		}
	})
	if !bytes.Equal(controllerEncodedSink, expected) {
		t.Fatal("encoding differs from original json.Marshal")
	}
	if allocations > 1 {
		t.Fatalf("private envelope encoding allocates %g times; budget1owned output", allocations)
	}
}

func BenchmarkControllerEnvelopeEncoding(b *testing.B) {
	for _, size := range []int{112, 3584, 28672} {
		data := bytes.Repeat([]byte{0, 255, 128, '<'}, size/4)
		envelope := controllerComponentEnvelope{Data: data, SHA256: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				var err error
				controllerEncodedSink, err = marshalControllerEnvelope(envelope)
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
