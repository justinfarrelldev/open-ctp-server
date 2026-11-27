package engine

import (
	"context"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

func TestUnseenExploreBidEveryTargetMatchesCold(t *testing.T) {
	for _, shape := range []string{topology.Flat, topology.Earth, topology.Donut} {
		for _, mixed := range []bool{false, true} {
			b := hugeExploreBids(t, context.Background())
			grid, err := topology.New(shape, 8, 6)
			if err != nil {
				t.Fatal(err)
			}
			b.state.Topology = &grid
			b.state.Tiles = b.state.Tiles[:48]
			for i := range b.state.Tiles {
				p := &b.state.Tiles[i]
				p.X, p.Y = i%8, i/8
				if mixed && i%3 == 0 {
					p.OwnerID = "other"
				}
			}
			u := b.state.Units[0]
			u.ID, u.TileID, u.ArmyID = "other-army-unit", "28", "second"
			army := b.state.Armies[0]
			army.ID, army.UnitIDs = "second", []string{u.ID}
			b.state.Units = append(b.state.Units, u)
			b.state.Armies = append(b.state.Armies, army)
			for i := 0; i < 48; i++ {
				g := NativeSourceGoal{X: (47 - i) % 8, Y: (47 - i) / 8}
				for _, army := range []string{"army", "second"} {
					cold := nativeExploreBids{ctx: struct{ context.Context }{context.Background()}, actor: b.actor, state: b.state, runtime: b.runtime}
					_, want, we := cold.explore(g, army, true)
					_, got, e := b.explore(g, army, true)
					if want != got || !reflect.DeepEqual(we, e) {
						t.Fatalf("%s mixed=%t army=%s tile=%d got=(%v,%v) want=(%v,%v)", shape, mixed, army, 47-i, got, e, want, we)
					}
				}
			}
		}
	}
}

func TestUnseenExploreBidsReuseOnlyReachability(t *testing.T) {
	for _, mode := range []string{"uniform", "foreign-step", "borrowed", "ambiguous"} {
		t.Run(mode, func(t *testing.T) {
			ctx := context.Background()
			var c context.Context = ctx
			if mode == "borrowed" {
				c = struct{ context.Context }{ctx}
			}
			b := hugeExploreBids(t, c)
			if mode == "foreign-step" {
				b.state.Tiles[1].OwnerID = "foreign"
			}
			if mode == "ambiguous" {
				b.state.Tiles[len(b.state.Tiles)-1].X = b.state.Tiles[len(b.state.Tiles)-2].X
			}
			for _, x := range []int{63, 123, 1, 0, 45} {
				g := NativeSourceGoal{X: x}
				ref := nativeExploreBids{ctx: struct{ context.Context }{ctx}, actor: b.actor, runtime: b.runtime, state: b.state}
				_, want, we := ref.explore(g, "army", true)
				_, got, err := b.explore(g, "army", true)
				if want != got || !reflect.DeepEqual(err, we) {
					t.Fatal(x, got, err, want, we)
				}
				if x == 63 && mode == "uniform" && !got {
					t.Fatal("fixture lacks a reachable unseen target")
				}
				step, ok, err := b.step(g, "army")
				expected, ready, e := ref.step(g, "army")
				if ok != ready || !reflect.DeepEqual(err, e) || step.ID != expected.ID {
					t.Fatal("bid changed physical step", x, step.ID, expected.ID)
				}
			}
			if b.unseenReachable["u"] != (mode == "uniform") {
				t.Fatal("wrong bid-only admission", mode)
			}
		})
	}
}
