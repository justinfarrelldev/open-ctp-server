package visibility

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestProjectionRulesOwnOneGraphPerExactInput(t *testing.T) {
	r, err := rules.ServerOwnedSyntheticRuleset()
	if err != nil {
		t.Fatal(err)
	}
	pin := engine.RulesPin{Definitions: r.CanonicalJSON, ContentHash: r.ContentHash}
	var p, q projectionRules
	x, err := p.compile(pin)
	if err != nil {
		t.Fatal(err)
	}
	y, err := p.compile(pin)
	if err != nil || x != y {
		t.Fatal("duplicate graph", err)
	}
	z, err := q.compile(pin)
	if err != nil {
		t.Fatal(err)
	}
	projected := rulesProjection(engine.State{Rules: pin}, &p)
	projected.Movement.Terrains[0].Domains[0] = "changed"
	if z.Movement.Terrains[0].Domains[0] == "changed" {
		t.Fatal("separate projections share writable results")
	}
	variant := pin
	variant.Definitions = append([]byte(" "), pin.Definitions...)
	w, err := p.compile(variant)
	if err != nil || w == x || w.Movement.Terrains[0].Domains[0] == "changed" {
		t.Fatal("reused mutated graph for different bytes with same hash", err)
	}
	pin.Definitions[0] = '!'
	if _, err := p.compile(pin); err == nil {
		t.Fatal("changed definitions accepted")
	}
}
