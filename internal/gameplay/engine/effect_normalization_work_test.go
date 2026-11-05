package engine

import (
	"fmt"
	"reflect"
	"sort"
	"testing"
)

func FuzzEffectNormalizationOriginalPermutation(f *testing.F) {
	f.Add([]byte{9, 1, 4, 1, 9, 0})
	f.Add([]byte("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"))
	f.Fuzz(func(t *testing.T, raw []byte) {
		if len(raw) > 4096 {
			return
		}
		a := make([]Effect, len(raw))
		for n, b := range raw {
			a[n] = Effect{ID: string([]byte{b}), Kind: fmt.Sprint(n), Value: n}
		}
		b := append([]Effect{}, a...)
		sort.Slice(b, func(i, j int) bool { return b[i].ID < b[j].ID })
		normalizeEffects(a)
		if !reflect.DeepEqual(a, b) {
			t.Fatal("typed sort changed original equal-key permutation")
		}
	})
}

func TestEffectNormalizationRetainsOriginalOrderWithoutReflectionAllocations(t *testing.T) {
	for _, n := range []int{0, 1, 2, 12, 49, 50, 51, 100, 1024} {
		for mode := 0; mode < 4; mode++ {
			effects := make([]Effect, n)
			for i := range effects {
				id := i
				switch mode {
				case 1:
					id = n - i
				case 2:
					id = i % 3
				case 3:
					id = (i*71 + 11) % 17
				}
				effects[i] = Effect{ID: string(rune('a' + id)), Kind: string(rune(i + 1)), Value: i}
			}
			original := append([]Effect{}, effects...)
			sort.Slice(original, func(i, j int) bool { return original[i].ID < original[j].ID })
			normalizeEffects(effects)
			if !reflect.DeepEqual(effects, original) {
				t.Fatal("normalization changed old tie permutation/order", n, mode)
			}
		}
	}
	input := []Effect{{ID: "c"}, {ID: "a"}, {ID: "b"}}
	a := testing.AllocsPerRun(100, func() { sort.Slice(input, func(i, j int) bool { return input[i].ID < input[j].ID }) })
	b := testing.AllocsPerRun(100, func() { normalizeEffects(input) })
	t.Logf("effect normalization original %.0f actual %.0f", a, b)
	if b != 0 || a == 0 {
		t.Fatal("effect normalization retains reflection allocations", a, b)
	}
}
