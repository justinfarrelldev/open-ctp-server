package visibility

import (
	"container/heap"
	"fmt"
	"math/rand"
	"reflect"
	"runtime"
	"sync"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func navigationFixture(width, height int) Projection {
	ready := true
	p := Projection{Revision: 1, Rules: &RulesProjection{Movement: &rules.RuntimeMovement{RetailMovementVersion: 1}}, Units: []UnitProjection{{ID: "u", TypeID: "walker", OwnerID: "a", TileID: "t-0000", Domain: engine.DomainLand, Movement: 300, MaxMovement: 300, FirstMove: &ready}}}
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			p.Tiles = append(p.Tiles, TileProjection{ID: fmt.Sprintf("t-%04d", y*width+x), X: x, Y: y, Planning: &TilePlanning{Cost: 100, Domains: []string{"land", "air", "sea"}, Accessible: true}})
		}
	}
	return p
}

func sameNavigationResult(t *testing.T, p Projection, unit, target string, pretty bool) {
	t.Helper()
	want, wantErr := referenceMovement(p, unit, target, pretty)
	planner := NewMovementPlanner(p)
	var got []string
	var err error
	if pretty {
		got, err = planner.Plan(unit, target)
	} else {
		got, err = planner.PlanForAI(unit, target)
	}
	if (err != nil) != (wantErr != nil) || !reflect.DeepEqual(got, want) {
		t.Fatalf("route %s pretty=%v = %v %v; want %v %v", target, pretty, got, err, want, wantErr)
	}
	if err != nil && err.Error() != wantErr.Error() {
		t.Fatalf("error=%q, want %q", err, wantErr)
	}
}

// Purpose: retain exact target-dependent paths across the orthogonal axes of
// movement policy. Source: unitastar.cpp::ComputeValidMovCost and ordinary
// engine/movement_policy.go; independent scan/sort search checks cost and ties.
// Human ties intentionally exclude skew-map DecayOrtho under SERVER-PATH-001.
// Each named subtest isolates a pin/topology/domain/first-move combination.
func TestPreparedMovementPolicyMatrix(t *testing.T) {
	for _, shape := range []string{"legacy-bounded", "flat", "earth", "donut"} {
		for _, version := range []int{0, 1} {
			for _, domain := range []string{"land", "air", "amphibious"} {
				for _, first := range []string{"unknown", "fresh", "spent"} {
					for _, pretty := range []bool{false, true} {
						name := fmt.Sprintf("%s/pin%d/%s/%s/pretty%v", shape, version, domain, first, pretty)
						t.Run(name, func(t *testing.T) {
							t.Log("Purpose: identical legal reachability and exact first-hop ordering without human path preference leaking into AI; source: released UnitAstar/Astar and movement policy")
							p := navigationFixture(5, 4)
							p.Rules.Movement.RetailMovementVersion = version
							p.Units[0].Domain = domain
							switch first {
							case "unknown":
								p.Units[0].FirstMove = nil
							case "fresh":
								v := true
								p.Units[0].FirstMove = &v
							case "spent":
								v := false
								p.Units[0].FirstMove = &v
							}
							if shape != "legacy-bounded" {
								p.World = &WorldProjection{MapShape: shape, Width: 5, Height: 4, WrapX: shape != "flat", WrapY: shape == "donut"}
							}
							// Exercise weighted alternatives, a terminal-only ZOC and unknown knowledge.
							p.Tiles[6].Planning.Cost = 200
							p.Tiles[12].Planning.EnemyZOC = true
							p.Tiles[13].Stale = true
							p.Tiles[13].Planning = nil
							p.Tiles[7].Planning.Accessible = false
							for _, target := range []string{"t-0000", "t-0001", "t-0006", "t-0012", "t-0013", "t-0019", "absent"} {
								sameNavigationResult(t, p, "u", target, pretty)
							}
						})
					}
				}
			}
		}
	}
}

// Purpose: rule-specific failures must remain failures after occupancy and army
// checks are indexed. Source: movement_policy.go::canEnterMovementTile and the
// released UnitAstar movement intersection; checks are per member, not leader.
func TestPreparedMovementArmyAndOccupancy(t *testing.T) {
	for _, condition := range []string{"mixed-army", "slow-army", "fresh-slow-army", "enemy", "full-stack", "cargo-not-counted", "civilian-foreign-city", "stationary", "transported-member", "zoc-terminal", "zoc-transit", "stale-origin", "bad-cost", "no-domain", "negative-budget", "missing-unit"} {
		t.Run(condition, func(t *testing.T) {
			t.Log("Purpose: preserve per-member budget/domain, stack, occupancy, visibility and ZOC gates; no use of hidden canonical objects")
			p := navigationFixture(4, 1)
			target := "t-0002"
			unit := "u"
			switch condition {
			case "mixed-army", "slow-army", "fresh-slow-army", "transported-member":
				p.Units[0].ArmyID = "army"
				member := p.Units[0]
				member.ID = "member"
				member.Domain = "air"
				p.Units = append(p.Units, member)
				if condition == "slow-army" || condition == "fresh-slow-army" {
					p.Units[1].Movement = 0
					v := condition == "fresh-slow-army"
					p.Units[1].FirstMove = &v
				}
				if condition == "transported-member" {
					p.Units[1].TransportID = "transport"
				}
			case "enemy":
				p.Units = append(p.Units, UnitProjection{ID: "enemy", OwnerID: "b", TileID: "t-0001"})
			case "full-stack", "cargo-not-counted":
				for i := 0; i < 12; i++ {
					u := UnitProjection{ID: fmt.Sprint("other", i), OwnerID: "a", TileID: "t-0001"}
					if condition == "cargo-not-counted" {
						u.TransportID = "ship"
					}
					p.Units = append(p.Units, u)
				}
			case "civilian-foreign-city":
				p.Units[0].Effects = []engine.Effect{{Kind: engine.EffectCantCaptureCity}}
				p.Cities = []CityProjection{{ID: "city", OwnerID: "b", TileID: "t-0001"}}
			case "stationary":
				p.Rules.Units = []rules.RuntimeUnitDefinition{{ID: "walker", Movement: 0}}
			case "zoc-terminal":
				p.Tiles[2].Planning.EnemyZOC = true
			case "zoc-transit":
				p.Tiles[1].Planning.EnemyZOC = true
			case "stale-origin":
				p.Tiles[0].Stale = true
			case "bad-cost":
				p.Tiles[1].Planning.Cost = 0
			case "no-domain":
				p.Tiles[1].Planning.Domains = nil
			case "negative-budget":
				p.Units[0].Movement = -1
			case "missing-unit":
				unit = "missing"
			}
			sameNavigationResult(t, p, unit, target, false)
			sameNavigationResult(t, p, unit, target, true)
		})
	}
}

// Purpose: exact direct outcomes supplement the compatibility oracle, so a
// shared mistake cannot make every test pass. RobotAstar2 explicitly disables
// pretty paths; nonvisible cells are not legal live tactical routes.
func TestPreparedMovementExactPaths(t *testing.T) {
	p := Projection{Rules: &RulesProjection{Movement: &rules.RuntimeMovement{RetailMovementVersion: 1}}, Units: []UnitProjection{{ID: "u", OwnerID: "a", TileID: "o", Domain: "land", Movement: 3, MaxMovement: 1}}, Tiles: []TileProjection{{ID: "o", Planning: &TilePlanning{Cost: 1, Accessible: true, Domains: []string{"land"}}}, {ID: "forest", Y: 1, Planning: &TilePlanning{Cost: 2, Accessible: true, Domains: []string{"land"}}}, {ID: "target", Y: 2, Planning: &TilePlanning{Cost: 1, Accessible: true, Domains: []string{"land"}}}, {ID: "detour", X: 1, Y: 1, Planning: &TilePlanning{Cost: 1, Accessible: true, Domains: []string{"land"}}}}}
	planner := NewMovementPlanner(p)
	aiPath, err := planner.PlanForAI("u", "target")
	if err != nil || !reflect.DeepEqual(aiPath, []string{"detour", "target"}) {
		t.Fatalf("AI path=%v %v", aiPath, err)
	}
	humanPath, err := planner.Plan("u", "target")
	if err != nil || !reflect.DeepEqual(humanPath, []string{"forest", "target"}) {
		t.Fatalf("human path=%v %v", humanPath, err)
	}
	empty, err := planner.PlanForAI("u", "o")
	if err != nil || empty != nil {
		t.Fatalf("origin path=%v %v", empty, err)
	}
	p.Tiles[2].Stale = true
	p.Tiles[2].Planning = nil
	if _, err := NewMovementPlanner(p).PlanForAI("u", "target"); err == nil {
		t.Fatal("read hidden/stale target")
	}
}

// Purpose: a retained indexed snapshot must neither change when its caller
// mutates inputs nor mutate a prior returned path on the next search. This is
// an ownership/security contract; source data are only the viewer projection.
func TestPreparedMovementOwnsSnapshotAndResults(t *testing.T) {
	p := navigationFixture(4, 1)
	p.Units[0].Movement = 200
	planner := NewMovementPlanner(p)
	want := []string{"t-0001", "t-0002"}
	before, err := planner.PlanForAI("u", "t-0002")
	if err != nil || !reflect.DeepEqual(before, want) {
		t.Fatalf("initial=%v %v", before, err)
	}
	p.Tiles[1].Planning.Accessible = false
	p.Tiles[1].Planning.Domains[0] = "space"
	p.Tiles[1].ID = "changed"
	p.Units[0].Movement = -1
	*p.Units[0].FirstMove = false
	p.Rules.Movement.RetailMovementVersion = 0
	p.World = &WorldProjection{Width: 1, Height: 1}
	again, err := planner.PlanForAI("u", "t-0002")
	if err != nil || !reflect.DeepEqual(again, want) {
		t.Fatalf("snapshot changed=%v %v", again, err)
	}
	again[0] = "caller mutation"
	if !reflect.DeepEqual(before, want) {
		t.Fatalf("previous result aliased=%v", before)
	}
	last, err := planner.PlanForAI("u", "t-0002")
	if err != nil || !reflect.DeepEqual(last, want) {
		t.Fatalf("returned path mutated planner=%v %v", last, err)
	}
}

// Purpose: interleaved humans/AI and failed searches must not share a search
// generation/best score, even on the same viewer snapshot. Tests must run -race.
func TestPreparedMovementConcurrentReuse(t *testing.T) {
	p := navigationFixture(5, 4)
	planner := NewMovementPlanner(p)
	var wg sync.WaitGroup
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			target := fmt.Sprintf("t-%04d", i%20)
			pretty := i%2 == 0
			want, we := referenceMovement(p, "u", target, pretty)
			for j := 0; j < 5; j++ {
				var got []string
				var err error
				if pretty {
					got, err = planner.Plan("u", target)
				} else {
					got, err = planner.PlanForAI("u", target)
				}
				if (err != nil) != (we != nil) || !reflect.DeepEqual(got, want) {
					t.Errorf("concurrent %s=%v %v, want %v %v", target, got, err, want, we)
					return
				}
			}
		}(i)
	}
	wg.Wait()
}

// Purpose: enormous remembered maps must not be recopied for each target search.
// This is a byte-allocation bound, not a fragile wall-clock performance test.
// Retail Astar uses indexed cells and reusable per-cell search stamps.
func TestPreparedMovementWarmHugeMapDoesNotAllocateAWorldPerTarget(t *testing.T) {
	p := navigationFixture(70, 140)
	p.Units[0].Movement = 100
	planner := NewMovementPlanner(p)
	if _, err := planner.PlanForAI("u", "t-9799"); err == nil {
		t.Fatal("unreachable fixture target reached")
	}
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for i := 0; i < 20; i++ {
		if _, err := planner.PlanForAI("u", "t-9799"); err == nil {
			t.Fatal("unreachable target reached")
		}
	}
	runtime.ReadMemStats(&after)
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 256<<10 {
		t.Fatalf("20 warm searches allocated %d bytes; copied world/index per target", allocated)
	}
}

// Purpose: legacy pins did not reject coincident coordinates or duplicate IDs;
// preserve last eligible tile lookup and sorted neighbor selection on old saves.
func TestPreparedMovementLegacyDuplicateCoordinates(t *testing.T) {
	p := navigationFixture(3, 2)
	p.Rules = nil
	p.Tiles = append(p.Tiles, TileProjection{ID: "alias", X: 1, Y: 0, Planning: &TilePlanning{Cost: 50, Accessible: true, Domains: []string{"land"}}})
	for _, target := range []string{"alias", "t-0002", "t-0005"} {
		sameNavigationResult(t, p, "u", target, false)
		sameNavigationResult(t, p, "u", target, true)
	}
}

// Purpose: legacy duplicate IDs have distinct entry and replay lookups. A route
// can legally end on one but fail when extended; retain that exact behavior.
func TestPreparedMovementLegacyDuplicateIDReplayCosts(t *testing.T) {
	for _, costs := range [][2]int{{200, 50}, {50, 200}, {0, 50}, {100, 100}} {
		p := navigationFixture(3, 1)
		p.Units[0].Movement = 100
		p.Units[0].FirstMove = nil
		p.Tiles[1].Planning.Cost = costs[0]
		p.Tiles = append(p.Tiles, TileProjection{ID: "t-0001", X: 1, Planning: &TilePlanning{Cost: costs[1], Accessible: true, Domains: []string{"land"}}})
		for _, target := range []string{"t-0001", "t-0002"} {
			sameNavigationResult(t, p, "u", target, false)
			sameNavigationResult(t, p, "u", target, true)
		}
	}
}

// Purpose: independently exercise all fields of the open-queue ordering and its
// reusable storage, including ties. Source: retail DAPriorityQueue and the exact
// server (f, g, ID) tie contract; enqueue order must not alter extraction order.
func TestPreparedMovementPriorityQueueOrder(t *testing.T) {
	q := movementRouteHeap{}
	for _, entry := range []movementHeapEntry{{tileID: "z", estimate: 10, spent: 1}, {tileID: "b", estimate: 5, spent: 2}, {tileID: "a", estimate: 5, spent: 2}, {tileID: "c", estimate: 5, spent: 1}} {
		heap.Push(&q, entry)
	}
	for _, want := range []string{"c", "a", "b", "z"} {
		if got := heap.Pop(&q).(movementHeapEntry).tileID; got != want {
			t.Fatalf("priority=%q, want %q", got, want)
		}
	}
	if len(q) != 0 {
		t.Fatal("queue not drained")
	}
}

// Purpose: retail search stamps must remain correct after their finite counter
// wraps, and a failed or completed search must not leave a stale best cost.
func TestPreparedMovementSearchStampWrap(t *testing.T) {
	p := navigationFixture(3, 1)
	planner := NewMovementPlanner(p)
	if _, err := planner.PlanForAI("u", "t-0002"); err != nil {
		t.Fatal(err)
	}
	mover := planner.movers["u"]
	mover.generation = ^uint32(0)
	for i := range mover.stamps {
		mover.stamps[i], mover.best[i] = 1, -1
	}
	path, err := planner.PlanForAI("u", "t-0002")
	if err != nil || !reflect.DeepEqual(path, []string{"t-0001", "t-0002"}) {
		t.Fatalf("wrapped generation path=%v %v", path, err)
	}
}

// Purpose: adversarial weighted maps and target order must preserve exact routes
// across repeated human/robot searches, not merely reachability or path cost.
// The independent frozen server search is a compatibility oracle only.
func TestPreparedMovementSeededCompatibility(t *testing.T) {
	for seed := int64(0); seed < 48; seed++ {
		t.Run(fmt.Sprintf("seed-%02d", seed), func(t *testing.T) {
			t.Log("Purpose: target-sensitive ties, mixed terrain and repeated search reuse; source: existing pinned movement contract, not a full retail-AI outcome")
			rng := rand.New(rand.NewSource(seed))
			p := navigationFixture(4, 4)
			p.Rules.Movement.RetailMovementVersion = int(seed % 2)
			p.Units[0].Movement = 200 + int(seed%5)*100
			if seed%3 == 0 {
				p.Units[0].FirstMove = nil
			}
			if seed%4 != 0 {
				p.World = &WorldProjection{Width: 4, Height: 4, WrapX: true, WrapY: seed%4 == 3}
			}
			for i := 1; i < len(p.Tiles); i++ {
				p.Tiles[i].Planning.Cost = []int{1, 50, 100, 200}[rng.Intn(4)]
				p.Tiles[i].Planning.Accessible = rng.Intn(5) != 0
				p.Tiles[i].Planning.EnemyZOC = rng.Intn(7) == 0
			}
			// Permute input without changing ID tie order.
			rng.Shuffle(len(p.Tiles), func(i, j int) { p.Tiles[i], p.Tiles[j] = p.Tiles[j], p.Tiles[i] })
			planner := NewMovementPlanner(p)
			for _, target := range rng.Perm(16) {
				id := fmt.Sprintf("t-%04d", target)
				for _, pretty := range []bool{false, true} {
					want, we := referenceMovement(p, "u", id, pretty)
					var got []string
					var err error
					if pretty {
						got, err = planner.Plan("u", id)
					} else {
						got, err = planner.PlanForAI("u", id)
					}
					if (err != nil) != (we != nil) || !reflect.DeepEqual(got, want) {
						t.Fatalf("target=%s pretty=%v: %v %v, want %v %v", id, pretty, got, err, want, we)
					}
				}
			}
		})
	}
}

func BenchmarkPreparedMovementHugeMapTargets(b *testing.B) {
	p := navigationFixture(70, 140)
	p.Units[0].Movement = 100
	planner := NewMovementPlanner(p)
	_, _ = planner.PlanForAI("u", "t-9799")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = planner.PlanForAI("u", "t-9799")
	}
}
