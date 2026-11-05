package engine

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestAIWorkReadOnlyValidationMatchesConstructorAndDigestWithoutCopy(t *testing.T) {
	raw, err := json.Marshal(map[string]string{"body": strings.Repeat("x", 32768), "schema": AIControllerVersion})
	if err != nil {
		t.Fatal(err)
	}
	work, err := NewAIPlayerWork("own", 1, 1, raw)
	if err != nil {
		t.Fatal(err)
	}
	before := append([]byte(nil), work.Data...)
	constructor := testing.AllocsPerRun(128, func() {
		if _, err := NewAIPlayerWork(work.PlayerID, work.Turn, work.Sequence, work.Data); err != nil {
			t.Fatal(err)
		}
	})
	readonly := testing.AllocsPerRun(128, func() {
		if err := ValidateAIPlayerWork(work); err != nil {
			t.Fatal(err)
		}
	})
	if readonly >= constructor {
		t.Fatal("read-only validation still copies discarded work bytes", readonly, constructor)
	}
	for _, change := range []func(*AIPlayerWork){func(*AIPlayerWork) {}, func(w *AIPlayerWork) { w.PlayerID = " " }, func(w *AIPlayerWork) { w.Turn = -1 }, func(w *AIPlayerWork) { w.Sequence = 0 }, func(w *AIPlayerWork) { w.ContentHash = strings.Repeat("0", 64) }, func(w *AIPlayerWork) { w.Data = append([]byte(nil), w.Data...); w.Data[0] = '!' }} {
		bad := work
		change(&bad)
		old, oldErr := NewAIPlayerWork(bad.PlayerID, bad.Turn, bad.Sequence, bad.Data)
		oldValid := oldErr == nil && old.ContentHash == bad.ContentHash
		newErr := ValidateAIPlayerWork(bad)
		if oldValid != (newErr == nil) {
			t.Fatal("readonly metadata/canonical/digest admission changed")
		}
	}
	if !bytes.Equal(before, work.Data) {
		t.Fatal("readonly validation mutated original work")
	}
}
