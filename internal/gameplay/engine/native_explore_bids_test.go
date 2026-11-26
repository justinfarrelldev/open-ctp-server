package engine

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"strconv"
	"testing"
)

func BenchmarkHugeExploreBidRouteSetup(b *testing.B) {
	s := State{Units: []Unit{{ID: "u", OwnerID: "own", TileID: "0", Domain: DomainLand, Movement: 1, MaxMovement: 1}}}
	for i := 0; i < 9800; i++ {
		s.Tiles = append(s.Tiles, Tile{ID: strconv.Itoa(i), X: i % 140, Y: i / 140, Terrain: TerrainPlains})
	}
	r := &rules.RuntimeRules{}
	order := MovementOrder{PlayerID: "own", UnitID: "u", ArmyID: "a", UnitIDs: []string{"u"}, TileID: "0"}
	for _, reuse := range []bool{false, true} {
		b.Run(map[bool]string{false: "fresh", true: "shared"}[reuse], func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				bids := nativeExploreBids{ctx: context.Background(), state: &s, actor: "own", runtime: r}
				for goal := 0; goal < 8; goal++ {
					order.TargetX = goal
					var ok bool
					if reuse {
						_, ok = bids.route(order)
					} else {
						_, ok = prepareMovementRoute(s, order, r, nil)
					}
					if !ok {
						b.Fatal("missing route")
					}
				}
			}
		})
	}
}

func TestExploreBidRoutesShareOnlyFixedMoverInputs(t *testing.T) {
	s := State{Tiles: []Tile{{ID: "home", Terrain: TerrainPlains}, {ID: "east", X: 1, Terrain: TerrainPlains}, {ID: "west", X: -1, Terrain: TerrainPlains}}, Units: []Unit{{ID: "u", OwnerID: "own", TileID: "home", Domain: DomainLand, Movement: 1, MaxMovement: 1}}}
	r := &rules.RuntimeRules{Movement: rules.RuntimeMovement{Configured: true, Terrains: []rules.RuntimeTerrain{{ID: TerrainPlains, Domains: []string{DomainLand}, Cost: 1}}}}
	order := MovementOrder{PlayerID: "own", UnitID: "u", ArmyID: "a", UnitIDs: []string{"u"}, TileID: "home", TargetX: 1}
	b := nativeExploreBids{ctx: context.Background(), state: &s, actor: "own", runtime: r}
	one, ok := b.route(order)
	if !ok {
		t.Fatal("missing first route")
	}
	one.path = []string{"stale"}
	order.TargetX = -1
	two, ok := b.route(order)
	if !ok || two.spatial != one.spatial || two.order.TargetX != -1 || one.order.TargetX != 1 || len(two.path) != 0 {
		t.Fatal("did not isolate searches or reuse geometry")
	}
	want, _ := prepareMovementRoute(s, order, r, nil)
	step, ready := two.search()
	expected, possible := want.search()
	if step.ID != expected.ID || ready != possible {
		t.Fatal("search differs")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	b.ctx = ctx
	again, ok := b.route(order)
	if !ok || again.spatial == two.spatial {
		t.Fatal("borrowed context reused mover data")
	}
}

func TestCancellableExploreGeometryReusesOnlyMatchingKeys(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := State{Tiles: []Tile{{ID: "home"}, {ID: "east", X: 1}}, Units: []Unit{{ID: "u"}}}
	bids := nativeExploreBids{ctx: ctx, state: &s, runtime: &rules.RuntimeRules{}}
	order := MovementOrder{UnitID: "u", UnitIDs: []string{"u"}}
	route := func() *preparedMovementRoute {
		r, ok := bids.route(order)
		if !ok {
			t.Fatal("missing route")
		}
		return r
	}
	first := route()
	if len(bids.geometry.keys) != 0 {
		t.Fatal("singleton route recorded an unused comparison window")
	}
	next := route()
	if len(bids.geometry.keys) != len(s.Tiles) {
		t.Fatal("repeat route did not prepare detached ordered keys")
	}
	if first.spatial.geometry != next.spatial.geometry || first.spatial == next.spatial {
		t.Fatal("expected shared geometry and fresh observer")
	}
	for _, mutate := range []func(){
		func() { s.Tiles[0].ID = "changed" },
		func() { s.Tiles[0].Y = 9 },
		func() { s.Tiles[1].X = 2 },
		func() { s.Tiles = append([]Tile(nil), s.Tiles...) },
		func() { s.Tiles[0], s.Tiles[1] = s.Tiles[1], s.Tiles[0] },
		func() { s.Tiles[0].ID = s.Tiles[1].ID },
	} {
		mutate()
		current := route()
		if current.spatial.geometry == next.spatial.geometry {
			t.Fatal("stale geometry after mutation")
		}
		next = current
	}
	if route().spatial.geometry == next.spatial.geometry {
		t.Fatal("ambiguous geometry reused")
	}
}
