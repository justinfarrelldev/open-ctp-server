package visibility

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeResearchGoalAliasesAdvertiseExactOwnerTermsNotForeignHistory(t *testing.T) {
	state := visibleWarHistoryState(t)
	state.Revision = 0
	state.EventSequence = 0
	state.Phase.BaseRevision = 0
	state.Phase.Turn = 1
	state.Diplomacy = nil
	state.Policy.Wars = nil
	state.Cities = nil
	r, _ := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	minimum := 3
	r.Constants.AdvanceChoicesMin = &minimum
	r.RandomPolicy = ctp2rng.Version
	r.ResearchOffers = &rules.RuntimeResearchOfferPolicy{Version: rules.OriginalResearchOfferVersion, MinimumChoices: 3}
	r.ResearchCommandsVersion = rules.OriginalResearchCommandsVersion
	r.ResearchGoalAliasesVersion = rules.OriginalResearchGoalAliasesVersion
	r.Advances = []rules.RuntimeAdvanceDefinition{{ID: "Z", SourceIndex: 1, Cost: 5}, {ID: "A", SourceIndex: 2, Cost: 5}, {ID: "DIRECT", SourceIndex: 3, Cost: 5, Prerequisites: []string{"Z", "A"}}}
	r.Units[0].Prerequisites = []string{"DIRECT"}
	r.Production = append(r.Production, rules.RuntimeProduction{ID: "B_ALIAS", Kind: "building", Cost: 1, Prerequisites: []string{"DIRECT"}}, rules.RuntimeProduction{ID: "W_ALIAS", Kind: "wonder", Cost: 1, Prerequisites: []string{"DIRECT"}})
	r.Governments = []rules.RuntimeGovernmentDefinition{{ID: "G_ALIAS", EnableAdvanceID: "DIRECT"}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	rng := ctp2rng.New(123)
	state.RetailRNG = &rng
	none := ""
	state, err = engine.InitializePlayerResearchOffers(context.Background(), state, "a", &none)
	if err != nil {
		t.Fatal(err)
	}
	own, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	aliases := func(p Projection) []ActionProjection {
		out := []ActionProjection{}
		for _, a := range p.LegalActions {
			if a.Command == engine.CommandSetResearchObjectGoal {
				out = append(out, a)
			}
		}
		return out
	}
	before := aliases(own)
	for _, a := range before {
		var body map[string]string
		if err := json.Unmarshal(a.Payload, &body); err != nil || len(body) != 2 || a.EntityID != "a" || a.TargetID != body["database"]+":"+body["record_id"] {
			t.Fatal("native alias advertisement lost exact owner/body kind/record")
		}
		found[body["database"]] = true
	}
	for _, kind := range []string{"unit", "building", "wonder", "government", "advance"} {
		if !found[kind] {
			t.Fatal("missing native DB goal advertised kind", kind)
		}
	}
	if own.Rules.ResearchGoalAliasesVersion != rules.OriginalResearchGoalAliasesVersion {
		t.Fatal("native alias contract provenance missing")
	}
	for i := range state.Nations {
		if state.Nations[i].ID == "b" {
			state.Nations[i].ResearchProgress = 999
			state.Nations[i].ResearchGoalID = "DIRECT"
			state.Nations[i].ResearchTargetID = "A"
		}
	}
	after, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	left, _ := json.Marshal(before)
	right, _ := json.Marshal(aliases(after))
	if !bytes.Equal(left, right) {
		t.Fatal("foreign research changed own DB goal choices")
	}
	r.ResearchGoalAliasesVersion = ""
	raw, hash, err = rules.CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	legacy, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	if len(aliases(legacy)) != 0 {
		t.Fatal("previous research-command profile silently migrated to native DB goal aliases")
	}
}
