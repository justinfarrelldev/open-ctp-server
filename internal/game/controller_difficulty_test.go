package game

import (
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/world"
)

// Source: gameinit.cpp starting-unit difficulty branch, Player::InitPlayer gold
// and CtpAi neutral map access. Chosen exclusion: controllers cannot receive
// distinct units/gold/materials. Same location compensation applies to ALL
// controllers; explicit network settler counts still override it. Seed is the
// fixed startingAdvanceSnapshot seed. Legacy source policy is tested separately.
func TestControllerNeutralNewGameHasNoAIResourceGrants(t *testing.T) {
	t.Setenv(retailRulesModeEnv, "retail")
	t.Setenv(retailGameDataEnv, startingAdvanceGameDataRoot(t))
	pin, err := serverRuntimePinForSetupRules(`["difficulty:impossible"]`)
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := rules.CompileRuntime(pin.Definitions, pin.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	for i := range runtime.StartingAdvances.Difficulties {
		runtime.StartingAdvances.Difficulties[i].Effects.ControllerPolicy = "ctp2-controller-neutral-v1"
	}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	pin.Definitions, pin.ContentHash = raw, hash
	snapshot := startingAdvanceSnapshot()
	snapshot.GeneratorVersion = world.RetailSettingsGeneratorVersion
	snapshot.Config.StartingGold = 37
	var reference []engine.Unit
	for _, controller := range []string{engine.ControllerHuman, engine.ControllerAI} {
		state, err := initialGameplayState(snapshot, "sequential", pin, []GamePlayer{{AccountID: 7}, {AccountID: 8, Controller: controller}})
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range state.Nations {
			if n.Gold != 37 || n.PublicWorks != 0 {
				t.Fatalf("%s nation resources=%d/%d want37/0", controller, n.Gold, n.PublicWorks)
			}
		}
		if reference == nil {
			reference = state.Units
		} else if !reflect.DeepEqual(reference, state.Units) {
			t.Fatal("changing controller changed initial unit roster")
		}
		if state.Barbarians != nil && state.Barbarians.NationTemplate != nil {
			n := state.Barbarians.NationTemplate
			if n.Gold != runtime.DifficultyEffects().StartingGold || n.PublicWorks != 0 {
				t.Fatalf("neutral private grant=%d/%d", n.Gold, n.PublicWorks)
			}
		}
		if state.Barbarians != nil {
			for _, fact := range state.Fog {
				if fact.PlayerID == state.Barbarians.PlayerID {
					t.Fatal("neutral actor received map exploration without actual observation")
				}
			}
		}
	}
}
