package engine

import (
	"bytes"
	"strings"
	"testing"
)

func TestPruningSummaryExactReplay(t *testing.T) {
	digest := strings.Repeat("d", 64)
	raw := []byte(`{"input":{"Goals":[{"ID":"g","TypeID":"move"},{"ID":"g","TypeID":"wait"}]},"allocation":{"PrunedGoalIDs":["g","g","unused"],"HighestUndercommitted":42}}`)
	raw = append(raw, bytes.Repeat([]byte{' '}, 190<<10)...)
	check := func(high int64) {
		got, err := readNativePruningSummary(raw, digest)
		if err != nil || got.highest != high || got.counts["move"] != 2 || got.counts["wait"] != 2 {
			t.Fatal(got, err)
		}
	}
	check(42)
	n := testing.AllocsPerRun(5, func() { check(42) })
	raw[bytes.Index(raw, []byte("42"))] = '3'
	check(32)
	raw[0] = '['
	if _, err := readNativePruningSummary(raw, digest); err == nil {
		t.Fatal("accepted edited checkpoint under old digest")
	}
	if _, err := readNativePruningSummary([]byte(`{"serial":"x"}`), digest); err == nil {
		t.Fatal("ignored malformed unused field")
	}
	if n > 1 {
		t.Fatalf("redecoded exact checkpoint: %.0f allocations", n)
	}
}
