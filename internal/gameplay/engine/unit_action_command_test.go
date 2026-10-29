package engine

import (
	"bytes"
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"reflect"
	"testing"
)

func pinNativeActionTracking(t *testing.T, s *State) rules.RuntimeRules {
	t.Helper()
	rt, err := rules.CompileRuntime(s.Rules.Definitions, s.Rules.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	rt.UnitActionStateVersion = rules.OriginalUnitActionStateVersion
	rt.Movement.Configured = true
	rt.Movement.RetailMovementVersion = 1
	if len(rt.Movement.Terrains) == 0 {
		rt.Movement.Terrains = []rules.RuntimeTerrain{{ID: TerrainPlains, Cost: 100, Domains: []string{DomainLand}}, {ID: TerrainForest, Cost: 100, Domains: []string{DomainLand}}}
	}
	rt.Constants.SpecialActionMoveCost = 100
	raw, hash, err := rules.CanonicalRuntimeDefinitions(rt)
	if err != nil {
		t.Fatal(err)
	}
	s.Rules.Definitions, s.Rules.ContentHash = raw, hash
	return rt
}
func TestOrdinarySpecialActionCommitsActualOwnedFlagsWithNoAIPrivilegeAndRestarts(t *testing.T) {
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		t.Run(controller, func(t *testing.T) {
			s := runtimeStartedState(t)
			rt := pinNativeActionTracking(t, &s)
			s.Nations[0].Gold = 150
			s.Cities = []City{{ID: "foreign", OwnerID: "player-b", TileID: "tile-b"}}
			s.Units = []Unit{{ID: "diplomat", OwnerID: "player-a", TileID: "tile-a", Movement: 300, FirstMove: NewFirstMove(&rt), ActionState: NewUnitActionState(&rt), Effects: []Effect{{Kind: EffectThrowParty}}}}
			for i := range s.Players {
				if s.Players[i].ID == "player-a" {
					s.Players[i].Controller = controller
				}
			}
			cmd := Command{SchemaVersion: CommandSchemaV1, ID: "native-party", ActorPlayerID: "player-a", Type: CommandThrowParty, Payload: mustPayload(t, SpecialActionPayload{UnitID: "diplomat", CityID: "foreign"})}
			before, _ := CanonicalStateJSON(s)
			bad := cmd
			bad.Payload = mustPayload(t, SpecialActionPayload{UnitID: "diplomat", CityID: "missing"})
			if _, _, _, err := Apply(s, bad, s.Rules, fixtureSources()); err == nil {
				t.Fatal("invalid target accepted")
			}
			afterRejected, _ := CanonicalStateJSON(s)
			if !bytes.Equal(before, afterRejected) || *s.Units[0].ActionState.UsedSpecial {
				t.Fatal("rejected action mutated canonical flags/state")
			}
			next, _, _, err := Apply(s, cmd, s.Rules, fixtureSources())
			if err != nil {
				t.Fatal(err)
			}
			if len(next.Units) != 1 || next.Units[0].ActionState == nil || !*next.Units[0].ActionState.UsedSpecial || *next.Units[0].ActionState.Fought || next.Units[0].Movement != 200 || *next.Units[0].FirstMove {
				t.Fatalf("accepted ordinary state %+v", next.Units)
			}
			for _, domain := range s.RNG {
				after, ok := next.RNGState(domain.Domain)
				if !ok || !reflect.DeepEqual(after, domain) {
					t.Fatal("tracking consumed random state")
				}
			}
			if *s.Units[0].ActionState.UsedSpecial {
				t.Fatal("accepted trial aliased caller flags")
			}
			raw, err := CanonicalStateJSON(next)
			if err != nil {
				t.Fatal(err)
			}
			restarted, err := DecodeCanonicalStateJSON(raw)
			if err != nil {
				t.Fatal(err)
			}
			roundtrip, _ := CanonicalStateJSON(restarted)
			if !bytes.Equal(raw, roundtrip) || !*restarted.Units[0].ActionState.UsedSpecial {
				t.Fatal("restart lost accepted actual history")
			}
		})
	}
}
func TestActualBattleTracksAllParticipatingArmiesEvenWhenNobodyHits(t *testing.T) {
	s := runtimeStartedState(t)
	rt := pinNativeActionTracking(t, &s)
	base := combatState()
	s.Units, s.Armies, s.Cities, s.Tiles, s.Fog = base.Units, base.Armies, base.Cities, base.Tiles, base.Fog
	// Test-only defense makes the integer hit threshold zero despite the
	// fixture's ordinary combat modifiers; both sides must remain observable.
	for i := range s.Units {
		s.Units[i].Attack = 1
		s.Units[i].Ranged = 0
		s.Units[i].Defense = 1000000000
		s.Units[i].Health = 1000000
		s.Units[i].MaxHealth = 1000000
		s.Units[i].ActionState = NewUnitActionState(&rt)
	}
	next, _, _, err := Apply(s, combatCommand(), s.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	if len(next.Units) != 3 {
		t.Fatal("battle fixture must retain both sides")
	}
	for _, u := range next.Units {
		if u.Health != 1000000 {
			t.Fatal("miss-only fixture unexpectedly took a hit")
		}
		if u.ActionState == nil || !*u.ActionState.Fought || *u.ActionState.UsedSpecial {
			t.Fatal("actual miss-only fight failed to record both participating sides")
		}
	}
	for _, u := range s.Units {
		if *u.ActionState.Fought {
			t.Fatal("battle aliased caller participant flags")
		}
	}
	raw, err := CanonicalStateJSON(next)
	if err != nil {
		t.Fatal(err)
	}
	var saved State
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	for _, u := range saved.Units {
		if !*u.ActionState.Fought {
			t.Fatal("battle history did not survive ordinary save")
		}
	}
}
