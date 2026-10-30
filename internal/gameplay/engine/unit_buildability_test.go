package engine

import (
	"bytes"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func playerBuildFixture(t *testing.T, change func(*State, *rules.RuntimeRules)) (State, *Inspector) {
	t.Helper()
	state := task10State()
	state.Units = nil
	state.Cities = []City{{ID: "home", OwnerID: "player-a", TileID: "a", Population: 3}}
	state.Nations = []Nation{{ID: nationForPlayer(state, "player-a"), GovernmentID: "g1"}, {ID: nationForPlayer(state, "player-b"), GovernmentID: "g1"}}
	runtime := rules.RuntimeRules{UnitBuildPolicyVersion: rules.OriginalUnitBuildPolicyVersion, CompatibilityVersion: rules.CTP2CompatibilityVersion, Starter: rules.RuntimeStarter{Domain: DomainLand, Movement: 1, Health: 1}, Units: []rules.RuntimeUnitDefinition{{ID: "candidate", Domain: DomainLand, Movement: 1, Health: 1, ProductionCost: 5, Buildability: &rules.RuntimeUnitBuildability{}}, {ID: "owned", Domain: DomainLand, Movement: 1, Health: 1, Buildability: &rules.RuntimeUnitBuildability{}}}, Production: []rules.RuntimeProduction{{ID: "candidate", Kind: ProductionUnit, Cost: 5}}}
	if change != nil {
		change(&state, &runtime)
	}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules = RulesPin{Version: rules.CTP2CompatibilityVersion, Definitions: raw, ContentHash: hash}
	inspector, err := NewInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	return state, inspector
}

// Player::CanBuildUnit is not CityData::CanBuildUnit: queue capacity, city goods,
// population, placement, and retained head errors do not imply player false.
func TestPlayerBuildabilityActualOwnNativeGatesAndSharedCommandAuthority(t *testing.T) {
	for _, tc := range []struct {
		name    string
		allowed bool
		change  func(*State, *rules.RuntimeRules)
	}{
		{"ordinary", true, func(*State, *rules.RuntimeRules) {}},
		{"excluded", false, func(s *State, r *rules.RuntimeRules) { r.Units[0].Buildability.Excluded = true }},
		{"cant", false, func(s *State, r *rules.RuntimeRules) { r.Units[0].Buildability.CantBuild = true }},
		{"missing-advance", false, func(s *State, r *rules.RuntimeRules) { r.Units[0].Prerequisites = []string{"a"} }},
		{"known-advance", true, func(s *State, r *rules.RuntimeRules) {
			r.Units[0].Prerequisites = []string{"a"}
			s.Nations[0].Advances = []string{"a"}
		}},
		{"obsolete", false, func(s *State, r *rules.RuntimeRules) {
			r.Units[0].ObsoleteBy = []string{"old"}
			s.Nations[0].Advances = []string{"old"}
		}},
		{"government", false, func(s *State, r *rules.RuntimeRules) { r.Units[0].RequiredGovernmentIDs = []string{"g2"} }},
		{"government-match", true, func(s *State, r *rules.RuntimeRules) { r.Units[0].RequiredGovernmentIDs = []string{"g2", "g1"} }},
		{"own-slaves", false, func(s *State, r *rules.RuntimeRules) {
			r.Units[0].Buildability.NoSlaves = true
			s.Cities[0].Specialists = map[string]int{"POP_SLAVE": 1}
		}},
		{"own-no-slaves", false, func(s *State, r *rules.RuntimeRules) {
			r.Units[0].Buildability.SlaveRaids = true
			r.Units[1].Buildability.NoSlaves = true
			s.Units = []Unit{{ID: "own", TypeID: "owned", OwnerID: "player-a", TileID: "a", Domain: DomainLand, Health: 1}}
		}},
		{"own-settler-slaver", false, func(s *State, r *rules.RuntimeRules) {
			r.Units[0].Buildability.NoSlaves = true
			r.Units[1].Buildability.SettlerSlaveRaids = true
			s.Units = []Unit{{ID: "own", TypeID: "owned", OwnerID: "player-a", TileID: "a", Domain: DomainLand, Health: 1}}
		}},
		{"foreign-no-slaves", true, func(s *State, r *rules.RuntimeRules) {
			r.Units[0].Buildability.SlaveRaids = true
			r.Units[1].Buildability.NoSlaves = true
			s.Units = []Unit{{ID: "foreign", TypeID: "owned", OwnerID: "player-b", TileID: "c", Domain: DomainLand, Health: 1}}
		}},
		{"nuclear-ban", false, func(s *State, r *rules.RuntimeRules) {
			r.Units[0].Buildability.NuclearAttack = true
			s.Wonders = []Wonder{{ID: "ban", OwnerID: "player-b", CityID: "home", Effects: []Effect{{ID: "ban", Kind: EffectEliminateNukes}}}}
		}},
		{"free-slaves", false, func(s *State, r *rules.RuntimeRules) {
			r.Units[0].Buildability.SlaveUprising = true
			s.Wonders = []Wonder{{ID: "free", OwnerID: "player-b", CityID: "home", Effects: []Effect{{ID: "free", Kind: EffectFreeSlaves}}}}
		}},
		{"park-locked", false, func(s *State, r *rules.RuntimeRules) { r.Units[0].Buildability.CreateParks = true }},
		{"park-enabled", true, func(s *State, r *rules.RuntimeRules) {
			r.Units[0].Buildability.CreateParks = true
			s.Wonders = []Wonder{{ID: "park", OwnerID: "player-b", CityID: "home", Effects: []Effect{{ID: "park", Kind: EffectEnableParkRangers}}}}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state, inspector := playerBuildFixture(t, tc.change)
			before, _ := CanonicalStateJSON(state)
			quote := inspector.PlayerUnitBuildability("player-a")
			if quote == nil || quote.Schema != PlayerUnitBuildabilityVersion || quote.PlayerID != "player-a" || quote.Revision != state.Revision || quote.Turn != state.Phase.Turn || quote.RulesHash != state.Rules.ContentHash || len(quote.Units) != 2 || quote.Units[0].ID != "candidate" || !quote.Units[0].Known || quote.Units[0].CanBuild != tc.allowed {
				t.Fatalf("player native gate mismatch: %+v", quote)
			}
			_, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "native-gate-queue", ActorPlayerID: "player-a", Type: CommandQueueProduction, Payload: []byte(`{"city_id":"home","item":{"id":"candidate","kind":"unit","cost":5}}`)}, state.Rules, fixtureSources())
			if (err == nil) != tc.allowed {
				t.Fatal("source player pretest differs from shared ordinary body", err)
			}
			after, _ := CanonicalStateJSON(state)
			if !bytes.Equal(before, after) {
				t.Fatal("read/trial mutated original state")
			}
		})
	}
}
func TestPlayerBuildabilityDoesNotInferFromFullQueueOrCityOnlyGoods(t *testing.T) {
	state, inspector := playerBuildFixture(t, func(s *State, r *rules.RuntimeRules) {
		r.Units[0].NeedsCityGoodID = "coffee"
		for n := 0; n < MaxProductionQueueEntries; n++ {
			s.Cities[0].Queue = append(s.Cities[0].Queue, ProductionItem{ID: "candidate", Kind: ProductionUnit, Cost: 5})
		}
	})
	quote := inspector.PlayerUnitBuildability("player-a")
	if quote == nil || !quote.Units[0].CanBuild {
		t.Fatal("city-only blocked unit treated as player unbuildable")
	}
	if options := inspector.ProductionOptions("home", "player-a", true); options == nil || len(options.Items) != 0 {
		t.Fatal("player quote granted actual append authority")
	}
	legacy, inspector := playerBuildFixture(t, func(s *State, r *rules.RuntimeRules) {
		r.UnitBuildPolicyVersion = ""
		for n := range r.Units {
			r.Units[n].Buildability = nil
		}
	})
	if inspector.PlayerUnitBuildability("player-a") != nil {
		t.Fatal("old pin acquired guessed native player gates")
	}
	raw, _ := CanonicalStateJSON(legacy)
	if bytes.Contains(raw, []byte("unit_build_policy_version")) {
		t.Fatal("old runtime pin migrated")
	}
	_ = state
}
