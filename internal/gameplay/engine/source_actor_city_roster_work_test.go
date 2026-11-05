package engine

import (
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func originalSourceActorCityRoster(state State, actor string) ([]string, error) {
	player, known := playerByIDValue(state, actor)
	if !known {
		return nil, ErrNativeEconomyUnavailable
	}
	nation := nationForID(&state, player.NationID)
	if nation == nil || nation.NativeEconomy == nil {
		return nil, ErrNativeEconomyUnavailable
	}
	p := nation.NativeEconomy
	if p.Version != rules.NativeEconomyVersionV2 || p.OwnerID != actor || p.NationID != nation.ID || p.RulesHash != state.Rules.ContentHash {
		return nil, ErrNativeEconomyUnavailable
	}
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		return nil, err
	}
	if !nativePipeline(runtime) {
		return nil, ErrNativeEconomyUnavailable
	}
	return nativePipelineCityOrder(state, actor)
}

var rosterWorkSink []string

func TestSourceActorCityRosterAvoidsCloningStaticRuleGraph(t *testing.T) {
	state, _ := nativePipelineState(t)
	if _, err := originalSourceActorCityRoster(state, "player-a"); err != nil {
		t.Fatal(err)
	}
	old := testing.AllocsPerRun(32, func() {
		ids, err := originalSourceActorCityRoster(state, "player-a")
		if err != nil {
			panic(err)
		}
		rosterWorkSink = ids
	})
	actual := testing.AllocsPerRun(32, func() {
		ids, err := SourceActorCityRoster(state, "player-a")
		if err != nil {
			panic(err)
		}
		rosterWorkSink = ids
	})
	t.Logf("old %.0f allocations; actual %.0f", old, actual)
	if actual >= old {
		t.Fatal("scalar rule selector still cloned complete runtime")
	}
}
func TestSourceActorCityRosterScalarReuseDoesNotCacheCurrentAdmission(t *testing.T) {
	for _, kind := range []string{"valid", "wrong-owner", "wrong-pin", "corrupt-definitions", "missing-roster", "changed-cohort", "unknown-actor", "no-runtime", "cold-whitespace"} {
		t.Run(kind, func(t *testing.T) {
			state, _ := nativePipelineState(t)
			if _, err := SourceActorCityRoster(state, "player-a"); err != nil {
				t.Fatal(err)
			}
			actor := "player-a"
			switch kind {
			case "wrong-owner":
				state.Nations[0].NativeEconomy.OwnerID = "player-b"
			case "wrong-pin":
				state.Rules.ContentHash = "bad"
			case "corrupt-definitions":
				state.Rules.Definitions = append(append([]byte(nil), state.Rules.Definitions...), []byte(` bad`)...)
			case "missing-roster":
				state.Nations[0].NativeEconomy.CityOrder = nil
			case "changed-cohort":
				state.Cities = nil
			case "unknown-actor":
				actor = "absent"
			case "no-runtime":
				state.Rules.Definitions = nil
			case "cold-whitespace":
				state.Rules.Definitions = append(append([]byte(nil), state.Rules.Definitions...), []byte(" \n\t ")...)
			}
			got, ge := SourceActorCityRoster(state, actor)
			want, we := originalSourceActorCityRoster(state, actor)
			if (we == nil) != (ge == nil) || we != nil && we.Error() != ge.Error() || !reflect.DeepEqual(got, want) {
				t.Fatal("full original result/error/current-source admission changed", want, we, got, ge)
			}
		})
	}
}
