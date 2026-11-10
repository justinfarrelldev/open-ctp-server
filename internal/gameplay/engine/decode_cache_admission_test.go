package engine

import (
	"fmt"
	"reflect"
	"testing"
)

type stateDecoder interface{ decode([]byte) (State, error) }

func BenchmarkDecodedStateCacheAdmission(b *testing.B) {
	raw, err := CanonicalStateJSON(richState())
	if err != nil {
		b.Fatal(err)
	}
	for _, repeats := range []int{1, 2, 4, 16} {
		for _, old := range []bool{true, false} {
			b.Run(fmt.Sprintf("reads%d/reference%t", repeats, old), func(b *testing.B) {
				b.ReportAllocs()
				for n := 0; n < b.N; n++ {
					var decoder stateDecoder
					if old {
						decoder = newOriginalDecodedStateCache(8, 8<<20)
					} else {
						decoder = newDecodedStateCache(8, 8<<20)
					}
					for j := 0; j < repeats; j++ {
						if _, err := decoder.decode(raw); err != nil {
							b.Fatal(err)
						}
					}
				}
			})
		}
	}
	for _, old := range []bool{true, false} {
		b.Run(fmt.Sprintf("warm/reference%t", old), func(b *testing.B) {
			var decoder stateDecoder
			if old {
				decoder = newOriginalDecodedStateCache(8, 8<<20)
			} else {
				decoder = newDecodedStateCache(8, 8<<20)
			}
			for n := 0; n < 3; n++ {
				if _, err := decoder.decode(raw); err != nil {
					b.Fatal(err)
				}
			}
			b.ResetTimer()
			b.ReportAllocs()
			for n := 0; n < b.N; n++ {
				if _, err := decoder.decode(raw); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func FuzzDecodedStateCacheParsedGraphMatchesOriginal(f *testing.F) {
	raw, err := CanonicalStateJSON(richState())
	if err != nil {
		f.Fatal(err)
	}
	f.Add(raw)
	f.Add([]byte(`{"units":[[1,2]]}`))
	f.Add([]byte(`{"schema_version":999}`))
	f.Add([]byte(`{"native_transit":null}`))
	f.Fuzz(func(t *testing.T, raw []byte) {
		if len(raw) > 1<<16 {
			return
		}
		old := newOriginalDecodedStateCache(2, 1<<20)
		next := newDecodedStateCache(2, 1<<20)
		for n := 0; n < 3; n++ {
			want, e1 := old.decode(raw)
			got, e2 := next.decode(raw)
			if !reflect.DeepEqual(got, want) || !reflect.DeepEqual(e1, e2) {
				t.Fatalf("first/warm state/error differ on read%d: %v / %v", n, e1, e2)
			}
			if e1 != nil {
				break
			}
		}
	})
}

func TestDecodedStateCacheOneOffRowsDoNotPayForRetainedGraphCopy(t *testing.T) {
	raw, err := CanonicalStateJSON(richState())
	if err != nil {
		t.Fatal(err)
	}
	baseline := testing.AllocsPerRun(10, func() {
		if _, err := decodeCanonicalStateJSON(raw); err != nil {
			t.Fatal(err)
		}
	})
	actual := testing.AllocsPerRun(10, func() {
		cache := newDecodedStateCache(8, 8<<20)
		if _, err := cache.decode(raw); err != nil {
			t.Fatal(err)
		}
	})
	if actual > baseline*1.05 {
		t.Fatalf("one-off exact row still duplicates the admitted graph: direct %.0f allocations, cache %.0f", baseline, actual)
	}
}

func TestDecodedStateCacheFirstSecondAndWarmReadsRemainOwned(t *testing.T) {
	raw, err := CanonicalStateJSON(richState())
	if err != nil {
		t.Fatal(err)
	}
	want, err := decodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	cache := newDecodedStateCache(2, 1<<20)
	for n := 0; n < 5; n++ {
		got, err := cache.decode(raw)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatal("first/promotion/warm result changed codec or borrowed previous caller", n, err)
		}
		got.Players[0].ID = "mutated"
		if len(got.Units) > 0 {
			got.Units[0].OwnerID = "mutated"
		}
	}
	if len(cache.entries) != 1 {
		t.Fatal("one exact row used more than one capacity slot")
	}
}

func TestDecodedStateCacheKeysAreOwnedAndEvictedWithGraphs(t *testing.T) {
	cache := newDecodedStateCache(1, 1<<20)
	raw, err := CanonicalStateJSON(richState())
	if err != nil {
		t.Fatal(err)
	}
	saved := append([]byte(nil), raw...)
	if _, err := cache.decode(raw); err != nil {
		t.Fatal(err)
	}
	raw[0] = 'x'
	if _, err := cache.decode(raw); err == nil {
		t.Fatal("mutated caller bytes borrowed valid first-seen authority")
	}
	if _, ok := cache.entries[string(saved)]; !ok {
		t.Fatal("cache key aliased caller bytes")
	}
	other := richState()
	other.Revision++
	next, err := CanonicalStateJSON(other)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cache.decode(next); err != nil {
		t.Fatal(err)
	}
	if _, ok := cache.entries[string(saved)]; ok {
		t.Fatal("retained graph escaped FIFO capacity")
	}
	if len(cache.entries) != 1 || len(cache.order) != 1 || cache.bytes != len(next) {
		t.Fatal("retained graphs used inconsistent accounting")
	}
	if _, err := cache.decode(next); err != nil {
		t.Fatal(err)
	}
	if cache.entries[string(next)] == nil {
		t.Fatal("second read lost private graph")
	}
	if _, err := cache.decode(saved); err != nil {
		t.Fatal(err)
	}
	if _, ok := cache.entries[string(next)]; ok {
		t.Fatal("promoted graph escaped shared FIFO capacity")
	}
}
