package engine

import (
	"strings"
	"testing"
)

func TestAIHashAlphabetAndWork(t *testing.T) {
	base := strings.Repeat("0123456789abcdef", 4)
	if aiHashValid(base[:63]) || aiHashValid(base+"0") {
		t.Fatal("wrong digest width")
	}
	b := []byte(base)
	for i := range b {
		for c := 0; c < 256; c++ {
			b[i] = byte(c)
			want := c >= '0' && c <= '9' || c >= 'a' && c <= 'f'
			if aiHashValid(string(b)) != want {
				t.Fatalf("offset %d byte %02x", i, c)
			}
		}
		b[i] = base[i]
	}
	if n := testing.AllocsPerRun(50, func() {
		if !aiHashValid(base) {
			t.Fatal("rejected digest")
		}
	}); n != 0 {
		t.Fatalf("digest syntax check allocated %.0f times", n)
	}
}
