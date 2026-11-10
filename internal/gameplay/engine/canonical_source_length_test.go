package engine

import (
	"bytes"
	"fmt"
	"strings"
	"sync"
	"testing"
)

// Frozen pre-length-plan implementation. This is still merely a one-sided
// absence proof; it never replaces successful typed decoding/raw error fallback.
func sourceKeysAbsentBeforeLengthPlan(raw []byte) bool {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return false
	}
	for _, b := range raw {
		if b == '\\' || b >= 0x80 {
			return false
		}
	}
	for index := 0; index < len(raw); {
		next := bytes.IndexByte(raw[index:], '"')
		if next < 0 {
			return true
		}
		index += next + 1
		end := bytes.IndexByte(raw[index:], '"')
		if end < 0 {
			return false
		}
		token := raw[index : index+end]
		for _, key := range canonicalSourceAbsenceKeys {
			if bytes.EqualFold(token, key) {
				return false
			}
		}
		index += end + 1
	}
	return true
}
func TestCanonicalSourceLengthPlanReducesUnrelatedComparisons(t *testing.T) {
	tokens := []string{"id", "owner_id", "revision", "rules", "schema_version", "UNIT_WARRIOR", "value", "health", "movement", strings.Repeat("x", 200)}
	oldWork, newWork := 0, 0
	for _, token := range tokens {
		oldWork += len(canonicalSourceAbsenceKeys)
		candidates := canonicalSourceKeyCandidates(len(token))
		newWork += len(candidates)
		for _, key := range candidates {
			if len(key) != len(token) {
				t.Fatal("source proof compared an unrelated-length key", token, string(key))
			}
		}
	}
	if newWork*4 >= oldWork {
		t.Fatal("protected-token preparation did not remove75percent unrelated comparisons", newWork, oldWork)
	}
}
func TestCanonicalSourceLengthPlanMatchesEveryKeyAndOriginalFallback(t *testing.T) {
	cases := [][]byte{nil, []byte("{}"), []byte(" []"), []byte(`{"id":"plain","units":[],"cities":[]}`), []byte(`{"id":"café"}`), []byte(`{"id":"\\u0061"}`), []byte(`{"unterminated`), []byte(`{"id":`), []byte("{\xff}"), []byte(`{x}`)}
	for _, key := range canonicalSourceAbsenceKeys {
		for _, spelling := range []string{string(key), strings.ToUpper(string(key))} {
			for _, raw := range []string{fmt.Sprintf(`{"%s":null}`, spelling), fmt.Sprintf(`{"id":"%s"}`, spelling), fmt.Sprintf(`{"nested":{"%s":0}}`, spelling)} {
				cases = append(cases, []byte(raw))
			}
		}
	}
	// Every high byte and escape at every word/tail alignment, including
	// outside quoted tokens. The hint is not an UTF-8 or JSON validity test.
	for alignment := 0; alignment < 24; alignment++ {
		for bad := 128; bad < 256; bad++ {
			cases = append(cases, append([]byte("{"+strings.Repeat(" ", alignment)), byte(bad), '}'))
		}
		cases = append(cases, []byte("{"+strings.Repeat(" ", alignment)+"\\\\}"))
	}
	for _, raw := range cases {
		if got, want := canonicalSourceKeysAbsent(raw), sourceKeysAbsentBeforeLengthPlan(raw); got != want {
			t.Fatalf("absence/fallback changed %q: %v != %v", raw, got, want)
		}
	}
	var wg sync.WaitGroup
	for n := 0; n < 16; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for repeat := 0; repeat < 30; repeat++ {
				for _, raw := range cases {
					if canonicalSourceKeysAbsent(raw) != sourceKeysAbsentBeforeLengthPlan(raw) {
						t.Error("concurrent immutable plan changed behavior")
						return
					}
				}
			}
		}()
	}
	wg.Wait()
}
func FuzzCanonicalSourceLengthPlanExactPreviousAbsence(f *testing.F) {
	for _, raw := range []string{`{}`, `{"id":"plain"}`, `{"production_baseline":null}`, `{"NATIVE_HEALTH":{}}`, `{"id":"é"}`, `{"native\\u005fhealth":null}`, `{"unterminated`} {
		f.Add([]byte(raw))
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		if canonicalSourceKeysAbsent(raw) != sourceKeysAbsentBeforeLengthPlan(raw) {
			t.Fatalf("source absence predicate changed %q", raw)
		}
	})
}
func BenchmarkCanonicalSourceKeyLengthPreparation(b *testing.B) {
	for _, count := range []int{8, 128, 9800} {
		raw := []byte(`{"values":[` + strings.Repeat(`"owner_id","health","movement","unprotected",`, count) + `"end"]}`)
		for _, prepared := range []bool{false, true} {
			b.Run(fmt.Sprintf("tokens%d/prepared%t", count, prepared), func(b *testing.B) {
				b.ReportAllocs()
				fn := sourceKeysAbsentBeforeLengthPlan
				if prepared {
					fn = canonicalSourceKeysAbsent
				}
				for n := 0; n < b.N; n++ {
					if !fn(raw) {
						b.Fatal("fixture must prove source-key absence")
					}
				}
			})
		}
	}
}
