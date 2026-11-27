package engine

import (
	"context"
	"reflect"
	"strconv"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/goalpolicy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

func hugeExploreBids(t testing.TB, ctx context.Context) nativeExploreBids {
	t.Helper()
	grid, err := topology.New(topology.Flat, 140, 70)
	if err != nil {
		t.Fatal(err)
	}
	s := State{
		Topology: &grid,
		Players:  []Player{{ID: "own", NationID: "nation"}},
		Nations:  []Nation{{ID: "nation"}},
		Armies:   []Army{{ID: "army", OwnerID: "own", UnitIDs: []string{"u"}, NativeOrders: &NativeArmyOrders{Version: nativeArmyOrdersVersion, Empty: true}}},
		Units: []Unit{{
			ID: "u", TypeID: "scout", OwnerID: "own", ArmyID: "army",
			TileID: "0", Domain: DomainLand, Movement: 100, MaxMovement: 100,
			NativeMovement: &NativeUnitMovement{Version: NativeUnitMovementVersion, Current: 100},
			NativeHealth:   &NativeUnitHealth{Version: NativeUnitHealthVersion, Current: 10},
		}},
	}
	for i := 0; i < grid.Width*grid.Height; i++ {
		s.Tiles = append(s.Tiles, Tile{ID: strconv.Itoa(i), X: i % grid.Width, Y: i / grid.Width, Terrain: TerrainPlains})
	}
	r := &rules.RuntimeRules{
		Units:    []rules.RuntimeUnitDefinition{{ID: "scout", Movement: 100, TacticalClass: &rules.RuntimeUnitTacticalClass{Version: rules.TacticalClassVersion}}},
		Movement: rules.RuntimeMovement{Configured: true, Terrains: []rules.RuntimeTerrain{{ID: TerrainPlains, Domains: []string{DomainLand}, Cost: 1}}},
	}
	return nativeExploreBids{ctx: ctx, state: &s, actor: "own", runtime: r}
}

func exploreBidStrategy(b testing.TB) *rules.OriginalAIEffectiveRecord {
	b.Helper()
	files := map[string][]byte{}
	for _, name := range rules.OriginalAIFilenames() {
		files[name] = []byte("ROOT {}")
	}
	files["strategies.txt"] = []byte("ROOT { DistanceModifierFactor -1 }")
	catalog, err := rules.CompileOriginalAI(rules.OriginalAIInput{Files: files})
	if err != nil {
		b.Fatal(err)
	}
	p, err := rules.NewOriginalAIProgram(catalog)
	if err != nil {
		b.Fatal(err)
	}
	strategy, err := p.Strategy("ROOT", nil)
	if err != nil {
		b.Fatal(err)
	}
	return strategy
}

func TestLiveExploreBidReachability(t *testing.T) {
	for _, mode := range []string{"legal", "foreign-unit", "duplicate-position", "movement-mirror"} {
		t.Run(mode, func(t *testing.T) {
			bids := hugeExploreBids(t, context.Background())
			switch mode {
			case "foreign-unit":
				bids.state.Units[0].OwnerID = "other"
			case "duplicate-position":
				bids.state.Tiles[1].X = 0
			case "movement-mirror":
				bids.state.Units[0].Movement--
			}
			full := bids
			full.ctx = struct{ context.Context }{context.Background()}
			squad := retail.AllocationSquad{ID: "army", Agents: []retail.AllocationAgent{{ID: "army", Class: retail.ClassExplore, Executable: true}}}
			goal := NativeSourceGoal{X: 6, TypeID: "GOAL_EXPLORE", Evaluation: &NativeSourceGoalEvaluation{Explore: &NativeSourceExploreDecision{Priority: 100}}}
			policy, strategy := goalpolicy.OriginalGoalPolicy{RequiredClass: retail.ClassExplore}, exploreBidStrategy(t)
			wantBid, wantStrength, wantErr := full.bid(goal, squad, policy, strategy)
			bid, strength, err := bids.bid(goal, squad, policy, strategy)
			if bid != wantBid || strength != wantStrength || !reflect.DeepEqual(err, wantErr) {
				t.Fatal("different bid from full movement preference", bid, strength, err, wantBid, wantStrength, wantErr)
			}
			if mode == "movement-mirror" && err != ErrNativeUnitMovementUnavailable {
				t.Fatal("missing malformed movement admission", err)
			}
			if mode == "legal" && (err != nil || bid.Value == retail.BadUtility || strength.Strength.Agents != 1) {
				t.Fatal("missing legal bid", bid, strength, err)
			}
		})
	}
}

func BenchmarkHugeCancellableExploreBids(b *testing.B) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	template := hugeExploreBids(b, ctx)
	strategy := exploreBidStrategy(b)
	squad := retail.AllocationSquad{ID: "army", Agents: []retail.AllocationAgent{{ID: "army", Class: retail.ClassExplore, Executable: true}}}
	policy := goalpolicy.OriginalGoalPolicy{RequiredClass: retail.ClassExplore}
	goal := NativeSourceGoal{TypeID: "GOAL_EXPLORE", Evaluation: &NativeSourceGoalEvaluation{Explore: &NativeSourceExploreDecision{Priority: 100}}}
	for _, name := range []string{"fresh", "checked"} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				bids := template
				for n := 1; n <= 8; n++ {
					if name == "fresh" {
						bids = template
					}
					goal.X = n
					bid, strength, err := bids.bid(goal, squad, policy, strategy)
					if err != nil || bid.Value == retail.BadUtility || strength.Strength.Agents != 1 {
						b.Fatalf("missing live bid for goal %d: %+v %+v %v", n, bid, strength, err)
					}
				}
			}
		})
	}
}

type exploreCheckpoint struct {
	context.Context
	at   int
	hook func()
}

func (c *exploreCheckpoint) Err() error {
	c.at--
	if c.at == 0 {
		c.hook()
	}
	return c.Context.Err()
}

func TestHugeCancellableExploreStepsMatchFreshAfterCheckpointEdit(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	bids := hugeExploreBids(t, ctx)
	goal := NativeSourceGoal{X: 6}
	for _, x := range []int{6, 0, 4} {
		goal.X = x
		goal.Y = 6 - x
		got, ok, err := bids.step(goal, "army")
		want, ready, e := nativeSourceExploreStep(ctx, *bids.state, "own", goal, "army", bids.runtime)
		if err != nil || e != nil || !ok || !ready || !reflect.DeepEqual(got, want) {
			t.Fatalf("goal %d: %v %v, want %v %v", x, got.ID, err, want.ID, e)
		}
	}
	old := bids.geometry.index
	bids.ctx = &exploreCheckpoint{Context: ctx, at: 1, hook: func() { bids.state.Tiles[1], bids.state.Tiles[140] = bids.state.Tiles[140], bids.state.Tiles[1] }}
	got, ok, err := bids.step(goal, "army")
	want, ready, e := nativeSourceExploreStep(ctx, *bids.state, "own", goal, "army", bids.runtime)
	if old == bids.geometry.index || err != nil || e != nil || !ok || !ready || !reflect.DeepEqual(got, want) {
		t.Fatal("checkpoint edit escaped revalidation", got.ID, want.ID, err, e)
	}
	bids.ctx = &exploreCheckpoint{Context: ctx, at: 50, hook: cancel}
	if _, ok, err := bids.step(goal, "army"); ok || err != context.Canceled {
		t.Fatal("ignored cancellation during candidate scan", ok, err)
	}
}
