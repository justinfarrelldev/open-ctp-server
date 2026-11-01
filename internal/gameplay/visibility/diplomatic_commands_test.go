package visibility

import (
	"bytes"
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func TestDiplomaticCommandsRulesVersionPublicForBothControllersAndOmittedLegacy(t *testing.T) {
	state := visibleWarHistoryState(t)
	var r rules.RuntimeRules
	if err := json.Unmarshal(state.Rules.Definitions, &r); err != nil {
		t.Fatal(err)
	}
	r.DiplomaticCommandsVersion = rules.OriginalDiplomaticCommandsVersion
	raw, hash, err := rules.CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	for _, owner := range []string{"a", "c"} {
		view, err := Project(state, owner)
		if err != nil || view.Rules == nil || view.Rules.DiplomaticCommandsVersion != rules.OriginalDiplomaticCommandsVersion {
			t.Fatal("new shared protocol not public equally", owner, err)
		}
	}
	r.DiplomaticCommandsVersion = ""
	raw, hash, err = rules.CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	view, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(view)
	if bytes.Contains(encoded, []byte("diplomatic_commands_version")) {
		t.Fatal("legacy projection acquired new negotiation semantics")
	}
}
