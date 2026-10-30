package engine

import (
	"bytes"
	"encoding/json"
	"sync"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestPlayerBuildabilityInspectorReusesOneImmutableOwnerFrameAcrossCatalogs(t *testing.T) {
	_, inspector := playerBuildFixture(t, nil)
	first := inspector.playerBuildFactsFor("player-a")
	if first == nil || !first.known || first != inspector.playerBuildFactsFor("player-a") {
		t.Fatal("per-city catalog rebuilt unchanged owner frame")
	}
	if first == inspector.playerBuildFactsFor("player-b") {
		t.Fatal("owner frames aliased across actors")
	}
	var wg sync.WaitGroup
	for n := 0; n < 8; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for k := 0; k < 10; k++ {
				quote := inspector.PlayerUnitBuildability("player-a")
				if quote == nil || !quote.Units[0].CanBuild {
					t.Error("concurrent immutable owner frame changed")
				}
				inspector.ProductionOptions("home", "player-a", true)
			}
		}()
	}
	wg.Wait()
}

func TestPlayerBuildabilityIgnoresUnrelatedForeignPrivateRosterAndOwnsQuote(t *testing.T) {
	state, inspector := playerBuildFixture(t, nil)
	quote := inspector.PlayerUnitBuildability("player-a")
	raw, _ := json.Marshal(quote)
	state.Units = []Unit{{ID: "FOREIGN_TYPE_CANARY", TypeID: "UNSUPPORTED_PRIVATE_TYPE", OwnerID: "player-b", TileID: "c", Health: 1, Domain: DomainLand}}
	state.Cities = append(state.Cities, City{ID: "FOREIGN_CITY_CANARY", OwnerID: "player-b", TileID: "c", Population: 999, Specialists: map[string]int{"POP_SLAVE": 998}})
	state.Nations[1].Advances = []string{"FOREIGN_ADVANCE_CANARY"}
	changed, err := NewInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	other, _ := json.Marshal(changed.PlayerUnitBuildability("player-a"))
	if !bytes.Equal(raw, other) || bytes.Contains(other, []byte("CANARY")) {
		t.Fatal("unrelated foreign private facts changed owner eligibility")
	}
	quote.Units[0].CanBuild = false
	if !inspector.PlayerUnitBuildability("player-a").Units[0].CanBuild {
		t.Fatal("returned quote aliases cached canonical flags")
	}
	if inspector.PlayerUnitBuildability("missing") != nil {
		t.Fatal("unknown player became an empty native actor")
	}
}
func TestPlayerBuildabilityMissingNativeOwnerFactsRemainUnavailable(t *testing.T) {
	for _, kind := range []string{"government", "own-unit-type", "nation"} {
		t.Run(kind, func(t *testing.T) {
			state, inspector := playerBuildFixture(t, func(s *State, r *rules.RuntimeRules) {
				switch kind {
				case "government":
					s.Nations[0].GovernmentID = ""
					r.Units[0].RequiredGovernmentIDs = []string{"g1"}
				case "own-unit-type":
					s.Units = []Unit{{ID: "old", OwnerID: "player-a", TileID: "a", Domain: DomainLand, Health: 1}}
				case "nation":
					s.Nations = nil
				}
			})
			quote := inspector.PlayerUnitBuildability("player-a")
			if kind == "government" {
				if quote == nil || quote.Units[0].Known || quote.Units[0].CanBuild {
					t.Fatal("missing government became a known boolean")
				}
			} else if quote != nil {
				t.Fatal("missing native owner facts treated as zero/false/none")
			}
			if kind != "nation" {
				if _, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "missing-player-build", ActorPlayerID: "player-a", Type: CommandQueueProduction, Payload: []byte(`{"city_id":"home","item":{"id":"candidate","kind":"unit","cost":5}}`)}, state.Rules, fixtureSources()); err == nil {
					t.Fatal("unknown source player facts authorized native body")
				}
			}
		})
	}
}
func TestPlayerBuildabilityMissingGovernmentCannotHideIndependentOrEarlierKnownGates(t *testing.T) {
	for _, locked := range []bool{false, true} {
		_, inspector := playerBuildFixture(t, func(s *State, r *rules.RuntimeRules) {
			s.Nations[0].GovernmentID = ""
			r.Units[1].RequiredGovernmentIDs = []string{"g1"}
			if locked {
				r.Units[1].Prerequisites = []string{"not-known"}
			}
		})
		quote := inspector.PlayerUnitBuildability("player-a")
		if quote == nil || !quote.Units[0].Known || !quote.Units[0].CanBuild {
			t.Fatal("missing unrelated government suppressed independently eligible unit")
		}
		if quote.Units[1].Known != locked || quote.Units[1].CanBuild {
			t.Fatal("dependent government guessed, or prior missing advance failed to prove false")
		}
	}
}

func TestPlayerBuildabilitySharedHumanAIAndBothSlaveryInsertionDirections(t *testing.T) {
	for _, ai := range []bool{false, true} {
		for _, slaver := range []bool{false, true} {
			for _, settlerOnly := range []bool{false, true} {
				state, _ := playerBuildFixture(t, func(s *State, r *rules.RuntimeRules) {
					if ai {
						s.Players[0].Controller = ControllerAI
					} else {
						s.Players[0].Controller = ControllerHuman
					}
					if slaver {
						r.Units[0].Buildability.SlaveRaids = !settlerOnly
						r.Units[0].Buildability.SettlerSlaveRaids = settlerOnly
						r.Units[1].Buildability.NoSlaves = true
					} else {
						r.Units[0].Buildability.NoSlaves = true
						r.Units[1].Buildability.SlaveRaids = !settlerOnly
						r.Units[1].Buildability.SettlerSlaveRaids = settlerOnly
					}
					s.Units = []Unit{{ID: "own-existing", TypeID: "owned", OwnerID: "player-a", TileID: "a", Domain: DomainLand, Health: 1}}
				})
				if _, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "incompatible", ActorPlayerID: "player-a", Type: CommandQueueProduction, Payload: []byte(`{"city_id":"home","item":{"id":"candidate","kind":"unit","cost":5}}`)}, state.Rules, fixtureSources()); err == nil {
					t.Fatal("controller type or insertion direction bypassed own NoSlaves/slaver invariant")
				}
			}
		}
	}
}
