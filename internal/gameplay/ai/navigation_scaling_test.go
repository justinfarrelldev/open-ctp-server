package ai

import (
	"encoding/json"
	"fmt"
	"runtime"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

// Purpose: an operational AI turn must not construct a world per destination.
// Expected commands/ranking deliberately retain today's policy until the retail
// decision-policy oracle is complete. Source architecture: retail Astar indexes
// world cells and reuses search storage; this is NOT a retail-policy golden trace.
func TestAIExplorationReusesIndexedNavigation(t *testing.T) {
	ready := true
	p := visibility.Projection{Rules: &visibility.RulesProjection{Movement: &rules.RuntimeMovement{RetailMovementVersion: 1}}, Units: []visibility.UnitProjection{{ID: "u", OwnerID: "a", TileID: "t-0000", Domain: "land", Movement: 100, MaxMovement: 100, FirstMove: &ready}}}
	for y := 0; y < 50; y++ {
		for x := 0; x < 50; x++ {
			p.Tiles = append(p.Tiles, visibility.TileProjection{ID: fmt.Sprintf("t-%04d", y*50+x), X: x, Y: y, Planning: &visibility.TilePlanning{Cost: 100, Accessible: true, Domains: []string{"land"}}})
		}
	}
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	candidates, err := Plan(raw, "a")
	if err != nil {
		t.Fatal(err)
	}
	runtime.ReadMemStats(&after)
	want := []struct {
		kind, target string
		score        int
	}{{engine.CommandArmyCreate, "", 180}, {engine.CommandMoveUnit, "t-0050", 150}, {engine.CommandPass, "", 100}, {engine.CommandFortify, "t-0000", 20}}
	if len(candidates) != len(want) {
		t.Fatalf("candidates=%+v", candidates)
	}
	for i, w := range want {
		c := candidates[i]
		if c.Type != w.kind || c.TargetID != w.target || c.Score != w.score {
			t.Fatalf("candidate %d=%+v; want %+v", i, c, w)
		}
	}
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 64<<20 {
		t.Fatalf("candidate planning allocated %d bytes for 2500 cells/one unit; must reuse indexed viewer navigation", allocated)
	}
}
