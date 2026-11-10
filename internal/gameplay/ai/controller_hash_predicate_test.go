package ai

import (
	"encoding/hex"
	"strings"
	"sync"
	"testing"
)

// Frozen pre-optimization predicate, not a second implementation of the new
// ASCII loop. It retains the original Unicode case folding and hex decoder.
func originalControllerHashPredicate(value string) bool {
	if len(value) != 64 || value != strings.ToLower(value) {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func TestControllerHashPredicateAllocation(t *testing.T) {
	value := strings.Repeat("0123456789abcdef", 4)
	allocations := testing.AllocsPerRun(100, func() {
		if !controllerHashValid(value) {
			t.Fatal("valid digest rejected")
		}
	})
	if allocations != 0 {
		t.Fatalf("digest spelling recognition allocated %g times; want 0", allocations)
	}
}

func TestControllerHashPredicateOriginalByteLanguage(t *testing.T) {
	valid := strings.Repeat("0123456789abcdef", 4)
	compare := func(value string) {
		t.Helper()
		if got, want := controllerHashValid(value), originalControllerHashPredicate(value); got != want {
			t.Fatalf("recognition differs for %q: got %v want %v", value, got, want)
		}
	}
	for _, value := range []string{"", "null", strings.Repeat("0", 63), strings.Repeat("0", 65), valid, strings.ToUpper(valid), strings.Repeat("0", 62) + "İ", strings.Repeat("0", 61) + "K", strings.Repeat("0", 62) + "é", strings.Repeat("0", 62) + "\xff\xfe", strings.Repeat("0", 63) + "\x00", strings.Repeat("0", 1<<20)} {
		compare(value)
	}
	for position := 0; position < len(valid); position++ {
		for replacement := 0; replacement < 256; replacement++ {
			bytes := []byte(valid)
			bytes[position] = byte(replacement)
			compare(string(bytes))
		}
	}
}

func TestControllerHashPredicateConcurrentReaders(t *testing.T) {
	values := []string{strings.Repeat("f", 64), strings.Repeat("0", 64), strings.Repeat("F", 64), strings.Repeat("g", 64), strings.Repeat("a", 63)}
	var readers sync.WaitGroup
	for reader := 0; reader < 16; reader++ {
		readers.Add(1)
		go func() {
			defer readers.Done()
			for n := 0; n < 1000; n++ {
				for _, value := range values {
					if controllerHashValid(value) != originalControllerHashPredicate(value) {
						t.Errorf("concurrent recognition differs for %q", value)
						return
					}
				}
			}
		}()
	}
	readers.Wait()
}

func FuzzControllerHashPredicateOriginal(f *testing.F) {
	for _, value := range []string{"", strings.Repeat("0", 64), strings.Repeat("0123456789abcdef", 4), strings.Repeat("A", 64), strings.Repeat("0", 62) + "İ", strings.Repeat("0", 63) + "\xff"} {
		f.Add(value)
	}
	f.Fuzz(func(t *testing.T, value string) {
		if controllerHashValid(value) != originalControllerHashPredicate(value) {
			t.Fatalf("recognition differs for %q", value)
		}
	})
}

func BenchmarkControllerHashPredicate(b *testing.B) {
	for _, sample := range []struct{ name, value string }{
		{"valid", strings.Repeat("0123456789abcdef", 4)},
		{"uppercase", strings.Repeat("ABCDEF01", 8)},
		{"invalid-last", strings.Repeat("0", 63) + ":"},
	} {
		for _, implementation := range []struct {
			name string
			run  func(string) bool
		}{{"original", originalControllerHashPredicate}, {"current", controllerHashValid}} {
			b.Run(sample.name+"/"+implementation.name, func(b *testing.B) {
				b.ReportAllocs()
				for n := 0; n < b.N; n++ {
					if implementation.run(sample.value) != (sample.name == "valid") {
						b.Fatal("incorrect recognition")
					}
				}
			})
		}
	}
}
