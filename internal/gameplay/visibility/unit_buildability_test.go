package visibility

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestPlayerBuildabilityProjectionContainsOnlyCurrentViewerNativeEligibility(t *testing.T) {
	state := visibleWarHistoryState(t)
	var runtime rules.RuntimeRules
	if err := json.Unmarshal(state.Rules.Definitions, &runtime); err != nil {
		t.Fatal(err)
	}
	runtime.UnitBuildPolicyVersion = rules.OriginalUnitBuildPolicyVersion
	for n := range runtime.Units {
		runtime.Units[n].Buildability = &rules.RuntimeUnitBuildability{}
		runtime.Units[n].Prerequisites = []string{"needed"}
	}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	for n := range state.Units {
		state.Units[n].TypeID = "unit"
	}
	state.Nations[1].Advances = []string{"needed"}
	own, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	other, err := Project(state, "b")
	if err != nil {
		t.Fatal(err)
	}
	if own.Rules.UnitBuildPolicyVersion != rules.OriginalUnitBuildPolicyVersion || own.UnitBuildability == nil || own.UnitBuildability.PlayerID != "a" || own.UnitBuildability.Units[0].CanBuild || other.UnitBuildability == nil || !other.UnitBuildability.Units[0].CanBuild {
		t.Fatal("own/foreign advances substituted in native player quote")
	}
	original, _ := json.Marshal(own.UnitBuildability)
	state.Nations[1].Advances = []string{"FOREIGN_ADVANCE_CANARY"}
	state.Units = append(state.Units, engine.Unit{ID: "FOREIGN_UNIT_CANARY", TypeID: "unsupported-foreign", OwnerID: "b", TileID: "unknown", Domain: engine.DomainLand, Health: 1})
	// The valid canonical foreign unit can stay on any existing foreign tile.
	state.Units[len(state.Units)-1].TileID = state.Units[0].TileID
	changed, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(changed.UnitBuildability)
	if !bytes.Equal(original, encoded) || bytes.Contains(encoded, []byte("CANARY")) {
		t.Fatal("foreign knowledge/roster leaked through own eligibility")
	}
	// Old pins are not migrated by viewing them.
	legacy := visibleWarHistoryState(t)
	old, err := Project(legacy, "a")
	if err != nil {
		t.Fatal(err)
	}
	if old.UnitBuildability != nil || old.Rules.UnitBuildPolicyVersion != "" {
		t.Fatal("legacy owner acquired native build facts")
	}
}
