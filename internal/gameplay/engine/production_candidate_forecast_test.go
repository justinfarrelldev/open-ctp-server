package engine

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestWarriorCandidateEightTurnsBeforeAnyQueueOrEconomicDevelopment(t *testing.T) {
	s, r := additiveCityFixture(t, "TERRAIN_MOUNTAIN")
	r.Units[0].ID = "UNIT_WARRIOR"
	r.Units[0].ProductionCost = 160
	r.Production = []rules.RuntimeProduction{{ID: "UNIT_WARRIOR", Kind: ProductionUnit, Cost: 160}}
	for n := range r.Movement.Terrains {
		if r.Movement.Terrains[n].ID == "TERRAIN_MOUNTAIN" {
			r.Movement.Terrains[n].Production = 5
		}
	}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(*r)
	if err != nil {
		t.Fatal(err)
	}
	s.Rules.Definitions = raw
	s.Rules.ContentHash = hash
	i, err := NewInspector(s)
	if err != nil {
		t.Fatal(err)
	}
	q := i.ProductionOptions("home", "player-a", true)
	if q == nil || q.CandidateForecasts == nil || len(q.CandidateForecasts.Estimates) != 1 {
		t.Fatal("empty queue lacks exact Warrior forecast", q)
	}
	f := q.CandidateForecasts
	e := f.Estimates[0]
	if e.ItemID != "UNIT_WARRIOR" || e.AdjustedCost == nil || *e.AdjustedCost != 160 || e.Turns == nil || *e.Turns != 8 || f.Rate == nil || *f.Rate != 20 {
		t.Fatal("Warrior emptyqueue rate20/cost160/8turn regression", f)
	}
	payload, err := json.Marshal(QueueProductionPayload{CityID: "home", Item: ProductionItem{ID: "UNIT_WARRIOR"}})
	if err != nil {
		t.Fatal(err)
	}
	next, _, _, err := Apply(s, Command{SchemaVersion: CommandSchemaV1, ID: "forecast-queue", ActorPlayerID: "player-a", Type: CommandQueueProduction, Payload: payload}, s.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	after, err := NewInspector(next)
	if err != nil {
		t.Fatal(err)
	}
	head := after.Production("home", "player-a")
	if head == nil || head.Rate == nil || *head.Rate != 20 || head.Turns == nil || *head.Turns != 8 || next.Phase.Turn != s.Phase.Turn || next.Cities[0].StoredProduction != s.Cities[0].StoredProduction {
		t.Fatal("queueing alone changed economics/duration", head)
	}
}

func TestEmptyQueueProductionChoicesHaveIndependentCandidateForecasts(t *testing.T) {
	s, _ := additiveCityFixture(t, "TERRAIN_MOUNTAIN")
	s.Cities[0].StoredProduction = 75
	before, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	i, err := NewInspector(s)
	if err != nil {
		t.Fatal(err)
	}
	if head := i.Production("home", "player-a"); head == nil || head.Status != "no-target" || head.Turns != nil {
		t.Fatal("empty queue must not invent a head forecast", head)
	}
	options := i.ProductionOptions("home", "player-a", true)
	if options == nil || options.Status != "complete" || len(options.Items) == 0 || options.CandidateForecasts == nil {
		t.Fatal("empty queue still withholds candidate build times", options)
	}
	f := options.CandidateForecasts
	if f.Version != ProductionCandidateForecastVersion || f.PlayerID != "player-a" || f.Turn != s.Phase.Turn || f.Status != "available" || f.Rate == nil || *f.Rate != 30 {
		t.Fatal("candidate observation not bound to actual city rate", f)
	}
	seen := map[string]int{}
	for _, e := range f.Estimates {
		if e.Status != "estimated" || e.AdjustedCost == nil || e.Turns == nil {
			t.Fatal("known candidate unavailable", e)
		}
		seen[e.ItemID] = *e.Turns
	}
	for id, turns := range map[string]int{"SAMURAI": 16, "PYRAMIDS": 72, "LYCEUM": 108} {
		if seen[id] != turns {
			t.Fatal("candidate fullcost durations differ/consume stock", id, seen[id], turns)
		}
	}
	after, err := CanonicalStateJSON(s)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("candidate forecast changed authority", err)
	}
}
