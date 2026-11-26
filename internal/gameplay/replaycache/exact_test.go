package replaycache

import (
	"bytes"
	"strings"
	"testing"
)

func TestTieredConfiguredLargeWindow(t *testing.T) {
	c := NewTiered[int](2, MaxBytes+1)
	digest := strings.Repeat("a", 64)
	raw := bytes.Repeat([]byte{'a'}, MaxBytes+1)
	// Deliberately reuse the caller's backing array and the same digest.
	put := func(b byte) {
		raw[0] = b
		c.Put(raw, digest, int(b))
	}
	check := func(b byte, want bool) {
		t.Helper()
		raw[0] = b
		v, ok := c.Get(raw, digest)
		if ok != want || ok && v != int(b) {
			t.Fatalf("entry %q: (%d,%v), want present=%v", b, v, ok, want)
		}
	}
	put('a')
	put('b')
	put('a')
	put('c')
	check('a', false)
	check('b', true)
	check('c', true)
	over := append(raw, 'x')
	c.Put(over, digest, 1)
	if c.Eligible(over, digest) {
		t.Fatal("over-budget input eligible")
	}
	if _, ok := c.Get(over, digest); ok {
		t.Fatal("over-budget input cached")
	}
	check('b', true)
	if _, ok := c.Get(raw, strings.Repeat("f", 64)); ok {
		t.Fatal("wrong digest matched")
	}
}
