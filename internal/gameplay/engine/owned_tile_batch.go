package engine

import (
	"reflect"
	"unicode/utf8"
)

// A trial owns every writable field, even where its input repeats a pointer.
// Allocate each kind of leaf in a packed array rather than thousands of tiny
// objects. Invalid text and out-of-bound inventories need codec semantics.
func copyOwnedTileBatch(v reflect.Value) (reflect.Value, bool, error) {
	src := v.Interface().([]Tile)
	if src == nil {
		return v, true, nil
	}
	if !canCloneTileBatch(src) {
		return reflect.Value{}, false, nil
	}
	return reflect.ValueOf(cloneTileBatch(src)), true, nil
}

// True only when packed cloning has the owned copier's exact semantics.
func canCloneTileBatch(src []Tile) bool {
	for i := range src {
		t := &src[i]
		if !validTileText(t.ID, t.OwnerID, t.GoodID, t.InfluenceCityID, t.Terrain) {
			return false
		}
		if e := t.NativeEnvironment; e != nil {
			if !validTileText(e.Version, e.TileID, e.TerrainID, e.RulesHash) {
				return false
			}
			if e.Categories != nil {
				if !utf8.ValidString(e.Categories.Version) {
					return false
				}
			}
		}
		if p := t.NativeCellObjects; p != nil {
			if !copyableCellInventory(p) {
				return false
			}
		}
		if t.Ruin != nil {
			if !utf8.ValidString(t.Ruin.Profile) {
				return false
			}
		}
	}
	return true
}

func cloneTileBatch(src []Tile) []Tile { return cloneTileStorage(src, false) }

// Normalization materializes empty collections. A rollback guard, unlike
// normalization, must retain the distinction between null and [].
func cloneTileStorage(src []Tile, preserveNil bool) []Tile {
	if preserveNil && src == nil {
		return nil
	}
	var envN, catN, costN, invN, objN, ruinN int
	for i := range src {
		t := &src[i]
		if e := t.NativeEnvironment; e != nil {
			envN++
			if e.Categories != nil {
				catN++
			}
			if e.TerrainMoveCost != nil {
				costN++
			}
		}
		if p := t.NativeCellObjects; p != nil {
			invN++
			objN += len(p.Objects)
		}
		if t.Ruin != nil {
			ruinN++
		}
	}
	dst := make([]Tile, len(src))
	copy(dst, src)
	envs := make([]NativeCellEnvironment, envN)
	cats := make([]NativeCellCategories, catN)
	costs := make([]int, costN)
	invs := make([]NativeCellObjects, invN)
	objs := make([]NativeCellObject, objN)
	ruins := make([]Ruin, ruinN)
	for i := range dst {
		t := &dst[i]
		if e := t.NativeEnvironment; e != nil {
			t.NativeEnvironment = takeTileLeaf(&envs, *e)
			if e.Categories != nil {
				t.NativeEnvironment.Categories = takeTileLeaf(&cats, *e.Categories)
			}
			if e.TerrainMoveCost != nil {
				t.NativeEnvironment.TerrainMoveCost = takeTileLeaf(&costs, *e.TerrainMoveCost)
			}
		}
		if p := t.NativeCellObjects; p != nil {
			t.NativeCellObjects = takeTileLeaf(&invs, *p)
			n := len(p.Objects)
			if !preserveNil || p.Objects != nil {
				t.NativeCellObjects.Objects = objs[:n:n]
			}
			copy(objs, p.Objects)
			objs = objs[n:]
		}
		if t.Ruin != nil {
			t.Ruin = takeTileLeaf(&ruins, *t.Ruin)
		}
	}
	return dst
}

func validTileText(values ...string) bool {
	for _, s := range values {
		if !utf8.ValidString(s) {
			return false
		}
	}
	return true
}
func takeTileLeaf[T any](pool *[]T, v T) *T {
	first := &(*pool)[0]
	*first = v
	*pool = (*pool)[1:]
	return first
}
