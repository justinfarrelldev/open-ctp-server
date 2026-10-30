package engine

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestResearchGoalOptionsTypedAliasesUseOwnNativeHistoryNoBuildabilityGates(t *testing.T) {
	state := nativeResearchGoalAliasFixture(t)
	r := mustNativeGoalRules(t, state)
	r.Units[0].RequiredGovernmentID = "ALIAS_G"
	raw, hash, err := rules.CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	inspector, err := NewInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	options := inspector.ResearchGoalOptions("player-a")
	found := map[string]bool{}
	for _, choice := range options.Objects {
		if choice.AdvanceID == "DIRECT" {
			found[choice.Database] = true
		}
	}
	for _, kind := range []string{"unit", "building", "wonder", "government", "advance"} {
		if !found[kind] {
			t.Fatal("actual native DB goal alias suppressed by irrelevant buildability/ordering gate", kind, options)
		}
	}
	if bad := inspector.ResearchGoalOptions("missing"); len(bad.Advances) != 0 || len(bad.Objects) != 0 {
		t.Fatal("unknown actor got private goal choices")
	}
	nationForID(&state, "nation-a").ResearchOffers = nil
	unknown, err := NewInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	if got := unknown.ResearchGoalOptions("player-a"); len(got.Advances) != 0 || len(got.Objects) != 0 {
		t.Fatal("missing actual native history became reconstructed research DB choices")
	}
}
