package visibility

import (
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"reflect"
	"strings"
	"testing"
)

func TestUnitActionStateProjectsOnlyOwnedFlagsWithExactFalseAndUnknown(t *testing.T) {
	state := fixtureState()
	rt := &rules.RuntimeRules{UnitActionStateVersion: rules.OriginalUnitActionStateVersion}
	state.Units[0].ActionState = engine.NewUnitActionState(rt)
	state.Units[1].TileID = "1,0"
	state.Units[1].ActionState = engine.NewUnitActionState(rt)
	*state.Units[1].ActionState.Fought = true
	p, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	own, foreign := false, false
	for _, unit := range p.Units {
		if unit.OwnerID == "a" {
			own = true
			raw, _ := json.Marshal(unit.ActionState)
			if string(raw) != `{"version":"ctp2-2003-unit-action-state-v1","used_special":false,"fought":false}` {
				t.Fatalf("known fresh own flags lost %s", raw)
			}
		} else {
			foreign = true
			if unit.ActionState != nil {
				t.Fatal("foreign per-turn history disclosed")
			}
		}
	}
	if !own || !foreign {
		t.Fatal("fixture missing ownership branches")
	}
	*state.Units[1].ActionState.UsedSpecial = true
	*state.Units[1].ActionState.Fought = false
	other, err := Project(state, "a")
	if err != nil || !reflect.DeepEqual(p, other) {
		t.Fatal("foreign actual flags changed observer output")
	}
	for _, unit := range p.Units {
		if unit.OwnerID == "a" {
			*unit.ActionState.UsedSpecial = true
			*unit.ActionState.Fought = true
		}
	}
	if *state.Units[0].ActionState.UsedSpecial || *state.Units[0].ActionState.Fought {
		t.Fatal("projection aliases canonical flags")
	}
	state.Units[0].ActionState.Fought = nil
	missing, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range missing.Units {
		if u.OwnerID == "a" && (u.ActionState == nil || u.ActionState.Fought != nil) {
			t.Fatal("unavailable history fabricated as fresh")
		}
	}
	state.Units[0].ActionState = nil
	legacy, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(legacy)
	if strings.Contains(string(raw), `"action_state"`) {
		t.Fatal("legacy/foreign state no longer omitted")
	}
}
