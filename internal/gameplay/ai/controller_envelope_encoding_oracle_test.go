package ai

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
)

func checkControllerEnvelopeEncoding(t testing.TB, envelope controllerComponentEnvelope) {
	t.Helper()
	expected, oldErr := json.Marshal(envelope)
	actual, err := marshalControllerEnvelope(envelope)
	if fmt.Sprint(err) != fmt.Sprint(oldErr) || !bytes.Equal(actual, expected) {
		t.Fatalf("encoding differs from stdJSON: hash=%q dataLength=%d actual=%q expected=%q errors=%v/%v", envelope.SHA256, len(envelope.Data), actual, expected, err, oldErr)
	}
	if len(actual) > 0 {
		before := bytes.Clone(envelope.Data)
		actual[0] = '!'
		if !bytes.Equal(before, envelope.Data) {
			t.Fatal("output aliases source bytes")
		}
		again, err := marshalControllerEnvelope(envelope)
		if err != nil || !bytes.Equal(again, expected) {
			t.Fatal("output mutation poisoned later encoding", err)
		}
	}
}

func TestControllerEnvelopeEncodingExactOriginalWireAndOwnership(t *testing.T) {
	valid := strings.Repeat("a", 64)
	for _, length := range []int{0, 1, 2, 3, 4, 5, 6, 31, 32, 33, 112, 3584, 28672} {
		data := make([]byte, length)
		for n := range data {
			data[n] = byte(n)
		}
		checkControllerEnvelopeEncoding(t, controllerComponentEnvelope{Data: data, SHA256: valid})
	}
	checkControllerEnvelopeEncoding(t, controllerComponentEnvelope{Data: nil, SHA256: valid})
	for _, hash := range []string{"", strings.Repeat("A", 64), valid + "a", valid[:63], "<>&\u2028\u2029", string([]byte{255, 0, 128}), "quote\"\\\n"} {
		checkControllerEnvelopeEncoding(t, controllerComponentEnvelope{Data: []byte{0, 255, 128}, SHA256: hash})
	}
}

func TestControllerEnvelopeEncodingEveryHashByteAndPosition(t *testing.T) {
	valid := []byte(strings.Repeat("a", 64))
	for at := range valid {
		for b := 0; b < 256; b++ {
			hash := bytes.Clone(valid)
			hash[at] = byte(b)
			checkControllerEnvelopeEncoding(t, controllerComponentEnvelope{Data: []byte{0, 1, 255}, SHA256: string(hash)})
		}
	}
}

func TestControllerEnvelopeEncodingFullBoundAndOriginalOversizeFallback(t *testing.T) {
	for _, n := range []int{maxFastControllerEnvelopeBytes, maxFastControllerEnvelopeBytes + 1} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			data := make([]byte, n)
			for at := range data {
				data[at] = byte(at)
			}
			checkControllerEnvelopeEncoding(t, controllerComponentEnvelope{Data: data, SHA256: strings.Repeat("f", 64)})
		})
	}
}

func TestControllerEnvelopeEncodingConcurrentDetachedOutputs(t *testing.T) {
	envelope := controllerComponentEnvelope{Data: bytes.Repeat([]byte{0, 1, 255, 128}, 128), SHA256: strings.Repeat("b", 64)}
	before := bytes.Clone(envelope.Data)
	var workers sync.WaitGroup
	for range 16 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for range 32 {
				checkControllerEnvelopeEncoding(t, envelope)
			}
		}()
	}
	workers.Wait()
	if !bytes.Equal(before, envelope.Data) {
		t.Fatal("concurrent output mutation poisoned original")
	}
}

func FuzzControllerEnvelopeEncodingExactStdJSON(f *testing.F) {
	f.Add([]byte{0, 1, 255, 128}, strings.Repeat("c", 64))
	f.Add([]byte{}, "<>&\u2028")
	f.Add([]byte{3, 4}, string([]byte{255, 0, 128}))
	f.Fuzz(func(t *testing.T, data []byte, hash string) {
		if len(data) > 64<<10 {
			data = data[:64<<10]
		}
		if len(hash) > 128 {
			hash = hash[:128]
		}
		checkControllerEnvelopeEncoding(t, controllerComponentEnvelope{Data: data, SHA256: hash})
		checkControllerEnvelopeEncoding(t, controllerComponentEnvelope{Data: data, SHA256: strings.Repeat("d", 64)})
	})
}
