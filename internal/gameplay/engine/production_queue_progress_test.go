package engine

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func productionQueueProgressFixture(t *testing.T) (State, *rules.RuntimeRules) {
	t.Helper()
	s, r := additiveCityFixture(t, "TERRAIN_MOUNTAIN")
	r.ManagementTimingVersion = rules.OriginalManagementTimingVersion
	r.ProductionTimingVersion = rules.OwnerProductionCadenceVersion
	r.ProductionQueuePolicy = &rules.RuntimeProductionQueuePolicy{Version: rules.ProductionQueuePolicyVersion, SourceSHA256: strings.Repeat("a", 64), ChangePenaltyPercent: 25}
	r.Units = []rules.RuntimeUnitDefinition{{ID: "UNIT_WARRIOR", Domain: DomainLand, Movement: 100, Health: 10, ProductionCost: 160}, {ID: "UNIT_CATAMARAN", Domain: DomainSea, Movement: 100, Health: 10, ProductionCost: 225, TransportCapacity: 1}}
	r.Production = []rules.RuntimeProduction{{ID: "UNIT_WARRIOR", Kind: ProductionUnit, Cost: 160}, {ID: "UNIT_CATAMARAN", Kind: ProductionUnit, Cost: 225}, {ID: "BUILDING", Kind: ProductionBuilding, Cost: 300}, {ID: "WONDER", Kind: ProductionWonder, Cost: 400}, {ID: "CAPITALIZATION", Kind: ProductionCapitalization, Cost: 1}, {ID: "INFRASTRUCTURE", Kind: ProductionInfrastructure, Cost: 1}}
	for n := range r.Movement.Terrains {
		if r.Movement.Terrains[n].ID == "TERRAIN_MOUNTAIN" {
			r.Movement.Terrains[n].Production = 10
		}
	}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(*r)
	if err != nil {
		t.Fatal(err)
	}
	compiled, err := rules.CompileRuntime(raw, hash)
	if err != nil {
		t.Fatal(err)
	}
	s.Rules.Definitions = raw
	s.Rules.ContentHash = hash
	s.Cities[0].StoredProduction = 75
	s.Cities[0].Queue = []ProductionItem{{ID: "UNIT_WARRIOR", EntryID: "retained-warrior", Kind: ProductionUnit, Cost: 160}}
	return s, &compiled
}

func TestSourceQueueInsertWarriorToCoracleRetains75ProductionAndSixTurns(t *testing.T) {
	s, _ := productionQueueProgressFixture(t)
	payload, err := json.Marshal(EditProductionPayload{CityID: "home", Entries: []QueueSelection{{ItemID: "UNIT_CATAMARAN"}, {EntryID: "retained-warrior"}}})
	if err != nil {
		t.Fatal(err)
	}
	next, _, _, err := Apply(s, Command{SchemaVersion: CommandSchemaV1, ID: "insert-coracle", ActorPlayerID: "player-a", Type: CommandEditProduction, Payload: payload}, s.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	if next.Cities[0].StoredProduction != 75 {
		t.Fatal("source InsertBefore destroyed Warrior75stock", next.Cities[0].StoredProduction)
	}
	if len(next.Cities[0].Queue) != 2 || next.Cities[0].Queue[0].ID != "UNIT_CATAMARAN" || next.Cities[0].Queue[1].EntryID != "retained-warrior" {
		t.Fatal("insertion changed retained identity", next.Cities[0].Queue)
	}
	i, err := NewInspector(next)
	if err != nil {
		t.Fatal(err)
	}
	f := i.Production("home", "player-a")
	if f == nil || f.Rate == nil || *f.Rate != 25 || f.Turns == nil || *f.Turns != 6 {
		t.Fatal("Coracle225cost/75stock/25rate must have6remaining", f)
	}
	options := i.ProductionOptions("home", "player-a", true)
	if options == nil || options.CandidateForecasts == nil {
		t.Fatal("full-cost candidate estimates are unavailable")
	}
	for _, candidate := range options.CandidateForecasts.Estimates {
		if candidate.ItemID == "UNIT_CATAMARAN" {
			if candidate.Turns == nil || *candidate.Turns != 9 {
				t.Fatal("candidate must not inherit current stock", candidate)
			}
			return
		}
	}
	t.Fatal("Coracle candidate absent")
}

func TestSourceQueueOwnerEndFundingCannotTransferAcrossBlockedBegin(t *testing.T) {
	s, r := productionQueueProgressFixture(t)
	s.Nations[0].Gold = 1000
	s = ownerProductionApply(t, s, "player-a", "buy-front", CommandRushBuy, json.RawMessage(`{"city_id":"home"}`))
	gold := s.Nations[0].Gold
	if err := endOwnerProduction(&s, "player-a", r); err != nil {
		t.Fatal(err)
	}
	s.Cities[0].Effects = []Effect{{ID: "test-injunction", Kind: EffectInjunction, Value: 1}}
	if err := beginOwnerProduction(&s, "player-a", r); err != nil {
		t.Fatal(err)
	}
	if s.Cities[0].StoredProduction != 160 || s.Cities[0].PaidRush == nil || s.Cities[0].ProductionBaseline == nil || s.Cities[0].ProductionBaseline.Stock != 75 {
		t.Fatal("blocked begin lost the exact funded front or made paid shields replaceable", s.Cities[0])
	}
	var err error
	s, err = DecodeCanonicalStateJSON(mustCanonicalQueueState(t, s))
	if err != nil {
		t.Fatal(err)
	}
	if err := endOwnerProduction(&s, "player-a", r); err != nil || s.Cities[0].StoredProduction != 160 || s.Cities[0].PaidRush == nil {
		t.Fatal("another end after restart changed funded front", err, s.Cities[0])
	}
	edit := EditProductionPayload{CityID: "home", Entries: []QueueSelection{{ItemID: "UNIT_CATAMARAN"}, {EntryID: "retained-warrior"}}}
	if err := editProduction(&s, "player-a", edit, r); err == nil {
		t.Fatal("funded shields could transfer to a new head")
	}
	if _, err := captureCityAt(&s, "player-b", s.Cities[0].TileID, r); err != nil {
		t.Fatal(err)
	}
	if s.Cities[0].OwnerID != "player-b" || s.Cities[0].PaidRush != nil || s.Cities[0].StoredProduction != 75 || s.Nations[0].Gold != gold {
		t.Fatal("capture transferred paid funding, destroyed ordinary shields or refunded gold", s.Cities[0])
	}
}
