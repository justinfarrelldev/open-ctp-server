package engine

import (
	"context"
	"fmt"
	"reflect"
	"sort"
	"sync"
	"testing"
)

// Frozen pre-cohort complete display calculation, not a second mechanics model.
func unpreparedRuleInspection(i *Inspector, tileID string) *TileInspection {
	tile, ok := i.inspectionTile(tileID)
	if !ok {
		return nil
	}
	result := &TileInspection{Pollution: tile.Pollution, YieldContext: "terrain", RiverGeometry: i.riverGeometry(tile)}
	var yield Yield
	var err error
	if _, city := cityByTile(i.state, tileID); city {
		result.YieldContext = "city-center"
		yield, err = cityTileYieldAtTile(i.state, tile, i.runtime)
	} else {
		yield, err = terrainYieldAtTile(i.state, tile, i.runtime)
	}
	if err == nil {
		result.Yields = &TileYield{Food: yield.Food, Production: yield.Production, Gold: yield.Gold}
	} else {
		result.YieldContext = ""
	}
	if cost, known := terrainCostAtTile(i.state, i.runtime, tile); known {
		result.MovementCost = &cost
	}
	for _, overlay := range i.state.Overlays {
		if overlay.TileID == tileID {
			result.Overlays = append(result.Overlays, ObservedOverlay{Kind: overlay.Kind, ImprovementID: overlay.ImprovementID, Remaining: overlay.Remaining})
		}
	}
	sort.Slice(result.Overlays, func(a, b int) bool {
		left, right := result.Overlays[a], result.Overlays[b]
		if left.Kind != right.Kind {
			return left.Kind < right.Kind
		}
		if left.ImprovementID != right.ImprovementID {
			return left.ImprovementID < right.ImprovementID
		}
		return left.Remaining < right.Remaining
	})
	return result
}

func inspectionRuleWorld(dense bool) State {
	state := inspectionWorkWorld()
	state.Cities = nil
	state.Overlays = nil
	step := 139
	if dense {
		step = 1
	}
	for index := 0; index < len(state.Tiles); index += step {
		tile := state.Tiles[index]
		if index%19 == 0 {
			state.Cities = append(state.Cities, City{ID: fmt.Sprint("city-", index), TileID: tile.ID, OwnerID: "player-a"})
		}
		state.Overlays = append(state.Overlays, TileOverlay{TileID: tile.ID, Kind: "improvement", ImprovementID: "first", YieldFood: 2, YieldProduction: 3, MovementCostDelta: -1}, TileOverlay{TileID: tile.ID, Kind: "terraform", TargetTerrain: TerrainForest}, TileOverlay{TileID: tile.ID, Kind: "improvement", ImprovementID: "pending", Remaining: 2, YieldGold: 99})
	}
	return state
}

func TestInspectorRuleCohortsAreLazyOrderedAndSnapshotLocal(t *testing.T) {
	state := inspectionRuleWorld(false)
	inspector, err := NewInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	if inspector.ruleOverlays != nil || inspector.ruleCities != nil {
		t.Fatal("nonspatial inspector eagerly retained rule cohorts")
	}
	scoped := inspector.tileRuleState("0")
	if len(scoped.Overlays) != 3 || len(scoped.Cities) != 1 || scoped.Overlays[0].ImprovementID != "first" || scoped.Overlays[1].Kind != "terraform" {
		t.Fatal("cohort changed FIRST precedence or city presence", scoped.Overlays, scoped.Cities)
	}
	if scoped.Tiles[0].ID != state.Tiles[0].ID || len(scoped.Tiles) != 9800 {
		t.Fatal("rule cohorts replaced unrelated authority")
	}
	// New inspector, same IDs/revision but different current facts: no global memo.
	changed := state
	changed.Overlays = append([]TileOverlay(nil), state.Overlays...)
	changed.Overlays[0].YieldFood = 8
	next, err := NewInspector(changed)
	if err != nil {
		t.Fatal(err)
	}
	if next.tileRuleState("0").Overlays[0].YieldFood != 8 || inspector.tileRuleState("0").Overlays[0].YieldFood != 2 {
		t.Fatal("rule cache crossed snapshot boundary")
	}
}

func TestInspectorRuleCohortsMatchCompleteLegacyInspection9800(t *testing.T) {
	for _, dense := range []bool{false, true} {
		t.Run(fmt.Sprint(dense), func(t *testing.T) {
			state := inspectionRuleWorld(dense)
			ids := make([]string, len(state.Tiles))
			for n, tile := range state.Tiles {
				ids[n] = tile.ID
			}
			// Fixed exhaustive spatial shards permit bounded actual race execution.
			// Every shard retains the SAME full 9800-cell snapshot and all checks;
			// the union still queries every cell, not shortened event histories.
			for shard := 0; shard < 8; shard++ {
				t.Run(fmt.Sprint(shard), func(t *testing.T) {
					inspector, err := NewInspector(state)
					if err != nil {
						t.Fatal(err)
					}
					if err := inspector.PrepareTileInspections(context.Background(), ids); err != nil {
						t.Fatal(err)
					}
					before := append([]TileOverlay(nil), state.Overlays...)
					start, end := shard*len(ids)/8, (shard+1)*len(ids)/8
					for _, id := range append(ids[start:end:end], "missing") {
						want := unpreparedRuleInspection(inspector, id)
						got := inspector.Tile(id)
						if !reflect.DeepEqual(got, want) {
							t.Fatalf("tile %s differs: got%+v want%+v", id, got, want)
						}
						if tile, known := tileByID(state, id); known {
							if got := inspector.EffectiveTerrain(id); got != effectiveTerrainAtTile(state, tile) {
								t.Fatal("FIRST overlay terrain changed", id)
							}
							cost, known := terrainCostAtTile(state, inspector.runtime, tile)
							actual := inspector.MovementCost(id)
							if (actual != nil) != known || actual != nil && *actual != cost {
								t.Fatal("movement cost changed", id, actual, cost, known)
							}
						}
					}
					if !reflect.DeepEqual(state.Overlays, before) {
						t.Fatal("read mutated canonical overlay order/data")
					}
					result := inspector.Tile("0")
					result.Overlays[0].Kind = "caller-mutated"
					if reflect.DeepEqual(result, inspector.Tile("0")) {
						t.Fatal("output overlays borrowed cached storage")
					}
				})
			}
		})
	}
}

func TestInspectorRuleCohortsConcurrentAndEmptyAliasCompatibility(t *testing.T) {
	state := inspectionWorkWorld()
	state.Cities = []City{{ID: "first", TileID: "0"}, {ID: "second", TileID: "0"}, {ID: "empty", TileID: ""}}
	state.Overlays = []TileOverlay{{TileID: "0", Kind: "terraform", TargetTerrain: TerrainForest}, {TileID: "0", Kind: "improvement", YieldFood: 9}, {TileID: "", Kind: "improvement"}}
	inspector, err := NewInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	var group sync.WaitGroup
	for n := 0; n < 16; n++ {
		group.Add(1)
		go func() {
			defer group.Done()
			scoped := inspector.tileRuleState("0")
			if len(scoped.Cities) != 1 || scoped.Cities[0].ID != "first" || len(scoped.Overlays) != 2 || scoped.Overlays[0].Kind != "terraform" {
				t.Error("cohort aliases or ordering changed")
			}
		}()
	}
	group.Wait()
	scoped := inspector.tileRuleState("")
	if len(scoped.Cities) != 1 || len(scoped.Overlays) != 1 {
		t.Fatal("empty aliases were silently discarded")
	}
	empty, err := NewInspector(inspectionWorkWorld())
	if err != nil {
		t.Fatal(err)
	}
	empty.state.Cities = nil
	empty.state.Overlays = nil
	if got := empty.tileRuleState("0"); len(got.Cities) != 0 || len(got.Overlays) != 0 {
		t.Fatal("empty cohorts fabricated facts")
	}
}

// Configured legacy rules and native cached-history cases both retain exact shared
// kernels. Native reads use full state, never a synthetic per-tile validation root.
func TestInspectorRuleCohortsConfiguredAndNativeHistoryEquivalence(t *testing.T) {
	legacy := runtimeStartedState(t)
	native, _ := nativeCellObjectsFixture(t)
	for _, base := range []State{legacy, native} {
		for _, malformed := range []bool{false, true} {
			state := base
			state.Tiles = append([]Tile(nil), base.Tiles...)
			state.Tiles[0].River = true
			id := state.Tiles[0].ID
			state.Cities = []City{{ID: "unrelated", TileID: "not-this-tile"}, {ID: "first", TileID: id}, {ID: "duplicate", TileID: id}}
			state.Overlays = []TileOverlay{{TileID: "unrelated", Kind: "improvement", YieldFood: 500, MovementCostDelta: -500}, {TileID: id, Kind: "terraform", TargetTerrain: TerrainForest}, {TileID: id, Kind: "improvement", YieldFood: 2, MovementCostDelta: -2}, {TileID: id, Kind: "improvement", YieldFood: 99, Remaining: 1}}
			if state.Tiles[0].NativeEnvironment != nil {
				state.Tiles[0].NativeEnvironment = cloneNativeCellEnvironment(state.Tiles[0].NativeEnvironment)
				cost := 37
				state.Tiles[0].NativeEnvironment.TerrainMoveCost = &cost
				if malformed {
					state.Tiles[0].NativeEnvironment.TileID = "wrong-source-binding"
				}
			} else if malformed {
				state.Tiles[0].Terrain = "UNKNOWN_TERRAIN"
				state.Overlays[1].TargetTerrain = "UNKNOWN_TERRAIN"
			}
			inspector, err := NewInspector(state)
			if err != nil {
				t.Fatal(err)
			}
			if got, want := inspector.Tile(id), unpreparedRuleInspection(inspector, id); !reflect.DeepEqual(got, want) {
				t.Fatal("configured/native complete inspection changed", got, want)
			}
			cost, known := terrainCostAtTile(state, inspector.runtime, state.Tiles[0])
			actual := inspector.MovementCost(id)
			if (actual != nil) != known || actual != nil && *actual != cost {
				t.Fatal("configured/native cached movement cost changed", actual, cost, known)
			}
			if state.Tiles[0].NativeEnvironment != nil && ((!malformed && (actual == nil || *actual != 37)) || malformed && actual != nil) {
				t.Fatal("native cache was recomputed or malformed history repaired", actual)
			}
		}
	}
}

// Warm comparisons exclude index preparation on BOTH paths. The separate cold
// batch includes construction/indices, avoiding mixed cold/warm sample claims.
func BenchmarkInspectionRuleCohorts9800(b *testing.B) {
	for _, dense := range []bool{false, true} {
		b.Run(fmt.Sprint(dense), func(b *testing.B) {
			state := inspectionRuleWorld(dense)
			ids := make([]string, len(state.Tiles))
			for n, tile := range state.Tiles {
				ids[n] = tile.ID
			}
			for _, prepared := range []bool{false, true} {
				b.Run(fmt.Sprint(prepared), func(b *testing.B) {
					inspector, err := NewInspector(state)
					if err != nil {
						b.Fatal(err)
					}
					if err := inspector.PrepareTileInspections(context.Background(), ids); err != nil {
						b.Fatal(err)
					}
					if prepared {
						_ = inspector.tileRuleState(ids[0])
					}
					b.ReportAllocs()
					b.ResetTimer()
					for n := 0; n < b.N; n++ {
						for _, id := range ids {
							var got *TileInspection
							if prepared {
								got = inspector.Tile(id)
							} else {
								got = unpreparedRuleInspection(inspector, id)
							}
							if got == nil {
								b.Fatal("known tile missing")
							}
						}
					}
				})
			}
		})
	}
}
