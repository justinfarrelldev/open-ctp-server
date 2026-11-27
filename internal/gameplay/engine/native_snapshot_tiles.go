package engine

import (
	"bytes"
	"encoding/json"
	"slices"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// A guard compares the same wire-visible world and execution-only preflight
// bit as nativeWorldRuntimeSnapshot. Terrain is large and contains only
// strings, integers, booleans and their nullable/ordered aggregates, so its
// JSON encoding cannot fail. Keep an independent, packed copy instead.
type guardedWorld struct {
	runtimeWire string
	pin         *guardedRawPin
	tiles       []Tile
	rest        []byte
	checkpoints [][]byte
	sealed      []passCheckpoint
	explore     []guardedExploreRow
	geometry    []guardedGeometry
}

func captureGuardedWorld(state State, r *rules.RuntimeRules) (guardedWorld, error) {
	tiles := state.Tiles
	state.Tiles = nil
	checkpoints, sealed := separateGuardCheckpoints(&state, true)
	geometry := separateGuardGeometry(state)
	explore := captureGuardExplore(state)
	pin := separateGuardPin(&state.Rules)
	wire := guardRuntimeWire(r)
	if wire != "" {
		r = nil
	}
	rest, e := nativeWorldRuntimeSnapshot(state, r)
	if e != nil {
		return guardedWorld{}, e
	}
	return guardedWorld{runtimeWire: wire, tiles: cloneTileStorage(tiles, true), rest: rest, checkpoints: checkpoints, sealed: sealed, explore: explore, geometry: geometry, pin: pin}, nil
}
func (g guardedWorld) matches(state State, r *rules.RuntimeRules) (bool, error) {
	tiles := state.Tiles
	state.Tiles = nil
	checkpoints, sealed := separateGuardCheckpoints(&state, false)
	geometry := separateGuardGeometry(state)
	sameExplore := matchGuardExplore(state, g.explore)
	samePin := g.pin.separateMatch(&state.Rules)
	worldRuntime := r
	if g.runtimeWire != "" {
		worldRuntime = nil
	}
	raw, e := nativeWorldRuntimeSnapshot(state, worldRuntime)
	if e == nil && g.runtimeWire != "" {
		// World precedes Runtime in the envelope, including when both fail.
		if same, err := matchesGuardRuntimeWire(g.runtimeWire, r); err != nil || !same {
			return false, err
		}
	}
	if e != nil || !samePin || !sameExplore || !bytes.Equal(raw, g.rest) {
		return false, e
	}
	if !slices.Equal(g.sealed, sealed) || !slices.Equal(g.geometry, geometry) {
		return false, nil
	}
	if len(checkpoints) != len(g.checkpoints) {
		return false, nil
	}
	for i, p := range checkpoints {
		if !bytes.Equal(p, g.checkpoints[i]) {
			return false, nil
		}
	}
	if (tiles == nil) != (g.tiles == nil) || len(tiles) != len(g.tiles) {
		return false, nil
	}
	for i := range tiles {
		if sameGuardTile(tiles[i], g.tiles[i]) {
			continue
		} // Different Go strings can encode alike (invalid UTF-8). Preserve that wire equivalence without re-encoding the whole map.
		a, e := json.Marshal(tiles[i])
		if e != nil {
			return false, e
		}
		b, e := json.Marshal(g.tiles[i])
		if e != nil || !bytes.Equal(a, b) {
			return false, e
		}
	}
	return true, nil
}
func equalGuardLeaf[T comparable](a, b *T) bool { return a == b || a != nil && b != nil && *a == *b }
func sameGuardTile(a, b Tile) bool {
	if !equalGuardLeaf(a.Ruin, b.Ruin) {
		return false
	}
	a.Ruin, b.Ruin = nil, nil
	x, y := a.NativeEnvironment, b.NativeEnvironment
	if x != y {
		if x == nil || y == nil || !equalGuardLeaf(x.TerrainMoveCost, y.TerrainMoveCost) || !equalGuardLeaf(x.Categories, y.Categories) {
			return false
		}
		p, q := *x, *y
		p.TerrainMoveCost, q.TerrainMoveCost = nil, nil
		p.Categories, q.Categories = nil, nil
		if p != q {
			return false
		}
	}
	a.NativeEnvironment, b.NativeEnvironment = nil, nil
	m, n := a.NativeCellObjects, b.NativeCellObjects
	if m != n {
		if m == nil || n == nil {
			return false
		}
		type inventory struct {
			Version, RulesHash, TileID string
			Objects                    []NativeCellObject
		}
		p, q := inventory(*m), inventory(*n)
		if p.Version != q.Version || p.RulesHash != q.RulesHash || p.TileID != q.TileID || (p.Objects == nil) != (q.Objects == nil) || !slices.Equal(p.Objects, q.Objects) {
			return false
		}
	}
	a.NativeCellObjects, b.NativeCellObjects = nil, nil
	return a == b
}
