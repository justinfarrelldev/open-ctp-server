package visibility

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeSingletonFoundingViewFixture(t *testing.T, controller, mode string) engine.State {
	t.Helper()
	files := map[string][]byte{}
	for _, name := range rules.OriginalAIFilenames() {
		files[name] = []byte(`ROOT {}`)
	}
	catalog, err := rules.CompileOriginalAI(rules.OriginalAIInput{Files: files})
	if err != nil {
		t.Fatal(err)
	}
	program, err := rules.NewOriginalAIProgram(catalog)
	if err != nil {
		t.Fatal(err)
	}
	set, err := rules.ServerOwnedSyntheticRuleset()
	if err != nil {
		t.Fatal(err)
	}
	rt, err := rules.CompileRuntime(set.CanonicalJSON, set.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	rt.PlayerIndexVersion = rules.OriginalPlayerIndexVersion
	rt.NativePhysicalOrderVersion = rules.NativePhysicalOrderVersion
	rt.NativeArmyRosterVersion = rules.NativeArmyRosterVersion
	rt.NativePersonalities = &rules.RuntimeNativePersonalities{Version: rules.NativeCivilizationPersonalitiesVersion, CatalogHash: program.ContentHash(), SourceHash: strings.Repeat("a", 64), Civilizations: []rules.NativeCivilizationPersonalities{{ID: "CIV", Male: "ROOT", Female: "ROOT"}}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(rt)
	if err != nil {
		t.Fatal(err)
	}
	state := fixtureState()
	state.Rules = engine.RulesPin{Version: rt.CompatibilityVersion, ContentHash: hash, Definitions: raw}
	state.Revision, state.EventSequence, state.Phase.Turn = 0, 0, 1
	state.Phase.Mode = mode
	state.Units, state.Cities = nil, nil
	state.Nations = []engine.Nation{{ID: "a", CivilizationID: "CIV"}, {ID: "b", CivilizationID: "CIV"}}
	state.AIControl = &engine.AIControlState{Version: engine.AIControllerVersion, GameID: 44, RulesHash: hash, CatalogHash: program.ContentHash()}
	for n := range state.Players {
		slot := n + 1
		state.Players[n].NativeIndex = &slot
		if n == 0 {
			state.Players[n].Controller = controller
		}
		if err := engine.InitializeNativePlayerIdentity(&state, state.Players[n].ID, rules.NativeGenderMale, program); err != nil {
			t.Fatal(err)
		}
	}
	if err := engine.InitializeNativeDiplomaticGenesis(&state, program); err != nil {
		t.Fatal(err)
	}
	if err := engine.InitializeNativePhysicalOrder(&state); err != nil {
		t.Fatal(err)
	}
	if err := engine.InitializeNativeArmyRoster(&state); err != nil {
		t.Fatal(err)
	}
	state.Units = []engine.Unit{{ID: "founder", OwnerID: "a", TileID: "0,0", Domain: engine.DomainLand, Movement: 100, MaxMovement: 100, Health: 10, MaxHealth: 10, Effects: []engine.Effect{{Kind: engine.EffectSettler}}}}
	if err := engine.NativePhysicalUnitAppended(&state, "founder"); err != nil {
		t.Fatal(err)
	}
	return state
}
func TestNativeSingletonFoundingAdvertisesSameCanonicalSubjectAndOrdinaryBody(t *testing.T) {
	for _, controller := range []string{engine.ControllerHuman, engine.ControllerAI} {
		for _, mode := range []string{"sequential", "long_turn", "simultaneous", "hybrid"} {
			t.Run(controller+"/"+mode, func(t *testing.T) {
				state := nativeSingletonFoundingViewFixture(t, controller, mode)
				p, err := Project(state, "a")
				if err != nil {
					t.Fatal(err)
				}
				var candidate *ActionProjection
				for n := range p.LegalActions {
					if p.LegalActions[n].Command == engine.CommandFoundCity {
						candidate = &p.LegalActions[n]
						break
					}
				}
				if candidate == nil {
					t.Fatal("genuine source singleton founding was not advertised")
				}
				sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("native-found"), RNG: topologyRNG{}}
				next, _, _, err := engine.ApplyContext(context.Background(), state, engine.Command{SchemaVersion: 1, ID: "found-body", ActorPlayerID: "a", Type: candidate.Command, Payload: candidate.Payload}, state.Rules, sources)
				if err != nil {
					t.Fatal("advertised canonical singleton failed ordinary command", err)
				}
				if (mode == "sequential" || mode == "long_turn") && (len(next.Units) != 0 || len(next.Cities) != 1) {
					t.Fatal("ordinary founding not consumed")
				}
				if mode != "sequential" && mode != "long_turn" && (len(next.Units) != 1 || len(next.Cities) != 0 || len(next.Policy.Queue) != 1) {
					t.Fatal("queue acceptance became body consumption")
				}
			})
		}
	}
}

func TestNativeSingletonCreateAndLoadAdvertisementsUseActualOrdinarySubjects(t *testing.T) {
	for _, controller := range []string{engine.ControllerHuman, engine.ControllerAI} {
		for _, mode := range []string{"sequential", "long_turn", "simultaneous", "hybrid"} {
			for _, kind := range []string{engine.CommandArmyCreate, engine.CommandEmbark} {
				t.Run(controller+"/"+mode+"/"+kind, func(t *testing.T) {
					state := nativeSingletonFoundingViewFixture(t, controller, mode)
					if kind == engine.CommandEmbark {
						state.Units = append(state.Units, engine.Unit{ID: "carrier", OwnerID: "a", TileID: "0,0", Domain: engine.DomainLand, Movement: 100, MaxMovement: 100, Health: 10, MaxHealth: 10, CargoCapacity: 2, CargoDomains: []string{engine.DomainLand}})
						if err := engine.NativePhysicalUnitAppended(&state, "carrier"); err != nil {
							t.Fatal(err)
						}
					}
					p, err := Project(state, "a")
					if err != nil {
						t.Fatal(err)
					}
					var candidate *ActionProjection
					for n := range p.LegalActions {
						if p.LegalActions[n].Command == kind && p.LegalActions[n].EntityID == "founder" {
							candidate = &p.LegalActions[n]
							break
						}
					}
					if candidate == nil {
						t.Fatal("native singleton blocked by legacy advertisement guard", kind)
					}
					sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("native-subject"), RNG: topologyRNG{}}
					next, _, _, err := engine.ApplyContext(context.Background(), state, engine.Command{SchemaVersion: 1, ID: "actual-subject", ActorPlayerID: "a", Type: kind, Payload: candidate.Payload}, state.Rules, sources)
					if err != nil {
						t.Fatal("advertisement does not share actual ordinary subject admission", err)
					}
					if mode == "simultaneous" || mode == "hybrid" {
						founderArmy := ""
						for _, u := range next.Units {
							if u.ID == "founder" {
								founderArmy = u.ArmyID
							}
						}
						if len(next.Policy.Queue) != 1 || founderArmy != state.Units[0].ArmyID {
							t.Fatal("queued quote performed source detach")
						}
						return
					}
					if kind == engine.CommandArmyCreate {
						if len(next.Armies) != 1 || next.Armies[0].ID != "client-army-founder" {
							t.Fatal("ordinary source regroup did not replace singleton", next.Armies)
						}
					} else {
						for _, u := range next.Units {
							if u.ID == "founder" && (u.TransportID != "carrier" || u.ArmyID != "") {
								t.Fatal("load failed real detach/cargo transition", u)
							}
						}
					}
				})
			}
		}
	}
}

func TestNativeSingletonCreateLoadUnknownSelectedAuthorityNeverFallsBackToLegacy(t *testing.T) {
	state := nativeSingletonFoundingViewFixture(t, engine.ControllerHuman, "sequential")
	state.Units = append(state.Units, engine.Unit{ID: "carrier", OwnerID: "a", TileID: "0,0", Domain: engine.DomainLand, Movement: 100, MaxMovement: 100, Health: 10, MaxHealth: 10, CargoCapacity: 2, CargoDomains: []string{engine.DomainLand}})
	if err := engine.NativePhysicalUnitAppended(&state, "carrier"); err != nil {
		t.Fatal(err)
	}
	// UNKNOWN old/constructor metadata, not an invented source actor array.
	state.NativeArmyRoster = nil
	state.Armies = nil
	for n := range state.Units {
		state.Units[n].ArmyID = ""
	}
	p, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	for _, action := range p.LegalActions {
		if action.Command == engine.CommandArmyCreate || action.Command == engine.CommandEmbark {
			t.Fatal("unknown selected source singleton fell back to legacy ungrouped permission", action)
		}
	}
}
