package engine

import "testing"

// World admission needs uniqueness, not an ID-to-row lookup table. Physical
// row order is not constrained: an unordered sparse world is still valid.
func TestCellAdmissionChecksIDsWithoutIndexingOrderedWorld(t *testing.T) {
	s := capturedBatchState(t)
	if n := testing.AllocsPerRun(3, func() {
		if err := validateNativeCellIDs(s.Tiles); err != nil {
			t.Fatal(err)
		}
	}); n != 0 {
		t.Fatalf("allocated ordered tile index: %v", n)
	}
	for _, tc := range []struct {
		ids   []string
		valid bool
	}{{[]string{"b", "a", "c"}, true}, {[]string{"b", "a", "b"}, false}, {[]string{"a", "b", "b"}, false}, {[]string{"a", "b", ""}, false}} {
		var tiles []Tile
		for _, id := range tc.ids {
			tiles = append(tiles, Tile{ID: id})
		}
		if (validateNativeCellIDs(tiles) == nil) != tc.valid {
			t.Fatalf("IDs %q", tc.ids)
		}
	}
}

func TestOnlyCompleteObjectAdmissionCoversCellEnvironment(t *testing.T) {
	s := capturedBatchState(t)
	rt, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	prepared := stateValidationRules{pin: s.Rules, runtime: *rt, loaded: true}
	check := func(want bool, bad bool) {
		t.Helper()
		got, e := validateNativeCellObjectsPrepared(s, &prepared)
		if got != want || (e != nil) != bad {
			t.Fatalf("got %t/%v, expected complete=%t error=%t", got, e, want, bad)
		}
	}
	check(true, false)
	last := &s.Tiles[len(s.Tiles)-1]
	last.NativeEnvironment.Version = "wrong"
	check(false, true)
	last.NativeCellObjects = nil
	check(false, true)
	for i := range s.Tiles {
		s.Tiles[i].NativeCellObjects = nil
		s.Tiles[i].NativeEnvironment.Categories = nil
		s.Tiles[i].NativeEnvironment.TerrainMoveCost = nil
	}
	check(false, false)
	if err := validateSourceCellEnvironmentsPrepared(s, &prepared); err == nil {
		t.Fatal("partial legacy environment escaped its own admission")
	}
}
