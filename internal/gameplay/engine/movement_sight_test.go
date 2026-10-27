package engine

import (
	"fmt"
	"math"
	"reflect"
	"sync"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

func countedSightFixture(shape string) State {
	s := State{}
	for y := 0; y < 7; y++ {
		for x := 0; x < 9; x++ {
			s.Tiles = append(s.Tiles, Tile{ID: fmt.Sprintf("t-%02d", y*9+x), X: x, Y: y, Terrain: TerrainPlains})
		}
	}
	if shape != "legacy" {
		g, _ := topology.New(shape, 9, 7)
		s.Topology = &g
	}
	s.Units = []Unit{{ID: "a1", OwnerID: "a", TileID: "t-20"}, {ID: "a2", OwnerID: "a", TileID: "t-22"}, {ID: "b1", OwnerID: "b", TileID: "t-43"}}
	s.Cities = []City{{ID: "city", OwnerID: "a", TileID: "t-24"}}
	return s
}
func assertCountedSight(t *testing.T, cache *sightCache, s State) {
	t.Helper()
	for _, player := range []string{"a", "b", "unrelated"} {
		for _, radar := range []bool{false, true} {
			got := cache.query(s, player, radar)
			want := referenceMovementSight(s, player, radar)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("player=%s radar=%v sight=%v want=%v", player, radar, got, want)
			}
		}
	}
}

// Purpose: source visibility is reference-counted, not toggled by the last unit.
// Source: Vision::{AddVisible,RemoveVisible,DoFillCircleOp}; range/LOS uses the
// existing pinned server physics so old saves do not acquire a new sight rule.
func TestCountedSightLifecycleAndRebuild(t *testing.T) {
	for _, shape := range []string{"legacy", "flat", "earth", "donut"} {
		t.Run(shape, func(t *testing.T) {
			s := countedSightFixture(shape)
			cache := newSightCache(2)
			steps := []struct {
				name  string
				apply func(*State)
			}{
				{"initial", func(*State) {}},
				{"move", func(s *State) { s.Units[0].TileID = "t-29" }},
				{"range-effect", func(s *State) { s.Units[0].VisibilityRange = 4 }},
				{"death-overlap", func(s *State) { s.Units = s.Units[1:] }},
				{"city-capture", func(s *State) { s.Cities[0].OwnerID = "b" }},
				{"watch-under-construction", func(s *State) {
					s.Overlays = []TileOverlay{{ID: "watch", OwnerID: "a", TileID: "t-02", Kind: "improvement", Remaining: 1, VisionRange: 4}}
				}},
				{"watch-completed", func(s *State) { s.Overlays[0].Remaining = 0 }},
				{"watch-owner", func(s *State) { s.Overlays[0].OwnerID = "b" }},
				{"watch-destroyed", func(s *State) { s.Overlays = nil }},
				{"forest-blocker", func(s *State) { s.Tiles[23].Terrain = TerrainForest }},
				{"terraform-completed", func(s *State) {
					s.Overlays = []TileOverlay{{ID: "terraform", TileID: "t-23", Kind: "terraform", TargetTerrain: TerrainPlains}}
				}},
				{"global-radar", func(s *State) {
					s.Wonders = []Wonder{{ID: "radar", OwnerID: "a", Effects: []Effect{{Kind: EffectGlobalRadar}}}}
				}},
				{"radar-destroyed", func(s *State) { s.Wonders[0].Destroyed = true }},
				{"source-disappears", func(s *State) { s.Units = nil; s.Cities = nil }},
			}
			for _, step := range steps {
				t.Run(step.name, func(t *testing.T) {
					step.apply(&s)
					assertCountedSight(t, cache, s)
					assertCountedSight(t, newSightCache(1), s)
				})
			}
		})
	}
}

func TestCountedSightOwnershipConcurrencyAndOrder(t *testing.T) {
	// Purpose: a late old-revision read, different empire, changed slice order and
	// caller mutation may never borrow another viewer's sight or mutate cached data.
	cache := newSightCache(2)
	s := countedSightFixture("earth")
	want := referenceMovementSight(s, "a", false)
	got := cache.query(s, "a", false)
	for id := range got {
		delete(got, id)
	}
	if !reflect.DeepEqual(cache.query(s, "a", false), want) {
		t.Fatal("caller mutated cached sight")
	}
	moved := s
	moved.Units = append([]Unit(nil), s.Units...)
	moved.Units[0].TileID = "t-60"
	assertCountedSight(t, cache, moved)
	assertCountedSight(t, cache, s)
	reordered := s
	reordered.Units = append([]Unit(nil), s.Units...)
	reordered.Units[0], reordered.Units[1] = reordered.Units[1], reordered.Units[0]
	assertCountedSight(t, cache, reordered)
	var wg sync.WaitGroup
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			state := s
			if i%2 == 0 {
				state = moved
			}
			player := []string{"a", "b"}[i%2]
			expected := referenceMovementSight(state, player, false)
			for j := 0; j < 5; j++ {
				if actual := cache.query(state, player, false); !reflect.DeepEqual(actual, expected) {
					t.Errorf("cross-view/revision sight=%v want=%v", actual, expected)
					return
				}
			}
		}(i)
	}
	wg.Wait()
}

func TestCountedSightNoHiddenEnemySourceOrGhostSource(t *testing.T) {
	// Purpose: foreign units are not sight sources; a missing origin contributes
	// nothing; duplicate co-located own sources cannot cancel each other's sight.
	s := countedSightFixture("flat")
	s.Units = []Unit{{ID: "a", OwnerID: "a", TileID: "t-20"}, {ID: "same", OwnerID: "a", TileID: "t-20"}, {ID: "missing", OwnerID: "a", TileID: "absent"}}
	s.Cities = nil
	cache := newSightCache(1)
	before := cache.query(s, "a", false)
	s.Units = append(s.Units, Unit{ID: "hidden", OwnerID: "b", TileID: "t-62", VisibilityRange: 100})
	if !reflect.DeepEqual(before, cache.query(s, "a", false)) {
		t.Fatal("hidden enemy supplied own sight")
	}
	s.Units = s.Units[1:]
	if !reflect.DeepEqual(before, cache.query(s, "a", false)) {
		t.Fatal("overlapping source removal erased surviving sight")
	}
	s.Units = nil
	if len(cache.query(s, "a", false)) != 0 {
		t.Fatal("removed source left visibility behind")
	}
}

func TestCountedSightLegacyDuplicateIdentityAndCoordinates(t *testing.T) {
	// Purpose: preserve first-ID/first-coordinate lookup and any-visible-ID union
	// in legacy input. Canonical validation rejects duplicate pinned coordinates,
	// but old geometry-free saves must not accidentally use last-write maps.
	s := countedSightFixture("legacy")
	s.Tiles = append(s.Tiles, Tile{ID: "alias", X: 2, Y: 2, Terrain: TerrainPlains}, Tile{ID: "t-20", X: 8, Y: 6, Terrain: TerrainForest})
	s.Overlays = []TileOverlay{{ID: "first", TileID: "t-23", Kind: "improvement"}, {ID: "later", TileID: "t-23", Kind: "terraform", TargetTerrain: TerrainForest}}
	assertCountedSight(t, newSightCache(2), s)
}

func TestCountedSightCacheEvictionIsOnlyACost(t *testing.T) {
	// Purpose: bounded cache/view/footprint eviction may only change computation,
	// not sight, fog or replay. Identical IDs with changed terrain cannot hit stale
	// geometry even if revisions are equal or go backwards.
	cache := newSightCache(1)
	for i := 0; i < 6; i++ {
		s := countedSightFixture("flat")
		s.Tiles[i].Terrain = TerrainForest
		assertCountedSight(t, cache, s)
	}
	s := countedSightFixture("flat")
	assertCountedSight(t, cache, s)
	for i := 0; i < 80; i++ {
		player := fmt.Sprintf("viewer-%d", i)
		s.Units = []Unit{{ID: "v", OwnerID: player, TileID: "t-20"}}
		got := cache.query(s, player, false)
		if !reflect.DeepEqual(got, referenceMovementSight(s, player, false)) {
			t.Fatal("viewer eviction changed sight")
		}
	}
	if len(cache.worlds) > 1 {
		t.Fatal("world cache is not bounded")
	}
}

func TestCountedSightExtremeCoordinatesAndRadiusAreBounded(t *testing.T) {
	// Purpose: corrupt old coordinates/radii may not cause an overflowing range
	// calculation to run an effectively unbounded LOS trace. This is a deliberate
	// safety deviation outside representable old range arithmetic, not new vision.
	s := State{Tiles: []Tile{{ID: "origin", X: math.MinInt, Terrain: TerrainPlains}, {ID: "target", X: math.MaxInt, Terrain: TerrainPlains}}, Units: []Unit{{ID: "u", OwnerID: "a", TileID: "origin", VisibilityRange: math.MaxInt}}}
	got := newSightCache(1).query(s, "a", false)
	if len(got) != 1 || !got["origin"] {
		t.Fatalf("unrepresentable displacement exposed target=%v", got)
	}
	s = countedSightFixture("earth")
	s.Units[0].VisibilityRange = math.MaxInt
	assertCountedSight(t, newSightCache(1), s)
}

// Purpose: retail's packed 15-bit visible-reference count can wrap at extreme
// overlap. A server must not turn that into lost sight or an exploration bit
// corruption. Maintained uint64 counts preserve the actual surviving sources.
func TestCountedSightLargeOverlapDoesNotWrap(t *testing.T) {
	s := countedSightFixture("flat")
	s.Cities = nil
	s.Units = make([]Unit, 40000)
	for i := range s.Units {
		s.Units[i] = Unit{ID: fmt.Sprint(i), OwnerID: "a", TileID: "t-20"}
	}
	cache := newSightCache(1)
	want := referenceMovementSight(State{Tiles: s.Tiles, Topology: s.Topology, Units: s.Units[:1]}, "a", false)
	if got := cache.query(s, "a", false); !reflect.DeepEqual(got, want) {
		t.Fatal("overlapping references wrapped")
	}
	s.Units = s.Units[:32768]
	if got := cache.query(s, "a", false); !reflect.DeepEqual(got, want) {
		t.Fatal("packed 15-bit boundary lost visibility")
	}
	s.Units = s.Units[:1]
	if got := cache.query(s, "a", false); !reflect.DeepEqual(got, want) {
		t.Fatal("removing overlapping sources erased survivor")
	}
}

// Purpose: wrapped aliases on tiny grids are one footprint contribution per
// physical tile, and bounded footprint eviction must not leave ghost counts.
func TestCountedSightTinyWorldAndFootprintEviction(t *testing.T) {
	for _, shape := range []string{"flat", "earth", "donut"} {
		grid, _ := topology.New(shape, 1, 1)
		s := State{Topology: &grid, Tiles: []Tile{{ID: "one", Terrain: TerrainPlains}}, Units: []Unit{{ID: "u", OwnerID: "a", TileID: "one"}}}
		cache := newSightCache(1)
		for radius := 2; radius < sightFootprintLimit+5; radius++ {
			s.Units[0].VisibilityRange = radius
			got := cache.query(s, "a", false)
			if len(got) != 1 || !got["one"] {
				t.Fatal("wrapped footprint double-count/eviction changed sight")
			}
		}
		s.Units = nil
		if len(cache.query(s, "a", false)) != 0 {
			t.Fatal("evicted footprint left ghost count")
		}
	}
}

// Purpose: changing hidden remote terrain or foreign sources cannot change a
// local viewer's observable set, even when it invalidates a canonical-side cache.
func TestCountedSightHiddenChangesDoNotAffectLocalView(t *testing.T) {
	s := countedSightFixture("flat")
	s.Cities = nil
	s.Units = s.Units[:1]
	cache := newSightCache(1)
	before := cache.query(s, "a", false)
	s.Tiles[62].Terrain = TerrainForest
	s.Units = append(s.Units, Unit{ID: "enemy", OwnerID: "b", TileID: "t-62", VisibilityRange: 99})
	if got := cache.query(s, "a", false); !reflect.DeepEqual(got, before) {
		t.Fatal("hidden facts affected local sight")
	}
}

func hugeSightBenchmarkState() State {
	s := State{}
	for y := 0; y < 140; y++ {
		for x := 0; x < 70; x++ {
			s.Tiles = append(s.Tiles, Tile{ID: fmt.Sprintf("%d,%d", x, y), X: x, Y: y, Terrain: TerrainPlains})
		}
	}
	for i := 0; i < 100; i++ {
		s.Units = append(s.Units, Unit{ID: fmt.Sprint(i), OwnerID: "a", TileID: fmt.Sprintf("%d,%d", i%70, i*7%140)})
	}
	return s
}

// Purpose: an unchanged-layout read may scan/verify exact terrain inputs, but
// must not reallocate the entire terrain signature and first-ID map each time.
// Budget includes fresh ownership-safe output, not cache construction or sources.
func TestCountedSightWarmReadAllocationBudget(t *testing.T) {
	s := hugeSightBenchmarkState()
	cache := newSightCache(1)
	_ = cache.query(s, "a", false)
	measurement := testing.Benchmark(func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_ = cache.query(s, "a", false)
		}
	})
	if bytes := measurement.AllocedBytesPerOp(); bytes > 256<<10 {
		t.Fatalf("warm 9800-cell sight read allocates %d bytes, budget 256 KiB", bytes)
	}
}

func BenchmarkCountedSightHugeMapWarm(b *testing.B) {
	s := hugeSightBenchmarkState()
	cache := newSightCache(1)
	_ = cache.query(s, "a", false)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = cache.query(s, "a", false)
	}
}

func BenchmarkReferenceMovementSightHugeMap(b *testing.B) {
	s := hugeSightBenchmarkState()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = referenceMovementSight(s, "a", false)
	}
}
