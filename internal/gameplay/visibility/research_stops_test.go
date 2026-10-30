package visibility

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeResearchStopsProjectionOwnCompleteBaselineForeignIsolationAndCancelAuthority(t *testing.T) {
	state := visibleWarHistoryState(t)
	state.Revision = 0
	state.EventSequence = 0
	state.Phase.BaseRevision = 0
	state.Phase.Turn = 1
	state.Diplomacy = nil
	state.Policy.Wars = nil
	runtime, _ := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	runtime.ResearchStopsVersion = rules.OriginalResearchStopsVersion
	runtime.Advances = []rules.RuntimeAdvanceDefinition{{ID: "Z", Cost: 5}, {ID: "PRIVATE_FOREIGN_TECH", Cost: 5}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	unknown, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	if unknown.Diplomacy != nil && unknown.Diplomacy.OwnResearchStops != nil {
		t.Fatal("missing baseline became empty known native matrix")
	}
	state, err = engine.InitializeResearchStops(state)
	if err != nil {
		t.Fatal(err)
	}
	empty, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	if empty.Diplomacy == nil || empty.Diplomacy.OwnResearchStops == nil || !empty.Diplomacy.OwnResearchStops.Complete || len(empty.Diplomacy.OwnResearchStops.Agreements) != 0 {
		t.Fatal("actual explicit native empty baseline missing")
	}
	state.Diplomacy = []engine.DiplomaticRelation{{ID: "a:b", PlayerAID: "a", PlayerBID: "b", Contact: true, ResearchStops: []engine.ResearchStopAgreement{{Version: rules.OriginalResearchStopsVersion, ResearcherID: "a", PartnerID: "b", AdvanceID: "Z", StartedTurn: 1}}}, {ID: "b:c", PlayerAID: "b", PlayerBID: "c", Contact: true, ResearchStops: []engine.ResearchStopAgreement{{Version: rules.OriginalResearchStopsVersion, ResearcherID: "b", PartnerID: "c", AdvanceID: "PRIVATE_FOREIGN_TECH", StartedTurn: 1}}}}
	own, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	facts := own.Diplomacy.OwnResearchStops
	if facts.PlayerID != "a" || facts.Revision != state.Revision || facts.Turn != 1 || len(facts.Agreements) != 1 {
		t.Fatal("own accepted matrix projection bound foreign history")
	}
	before, _ := json.Marshal(facts)
	if bytes.Contains(before, []byte("PRIVATE")) {
		t.Fatal("foreign stop terms leaked")
	}
	facts.Agreements[0].AdvanceID = "changed"
	end := 1
	state.Diplomacy[1].ResearchStops[0].EndedTurn = &end
	after, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(after.Diplomacy.OwnResearchStops)
	if !bytes.Equal(before, encoded) {
		t.Fatal("foreign history/returned source snapshot mutated own facts")
	}
	found := false
	for _, action := range after.LegalActions {
		if action.Command == engine.CommandCancelResearchStop && action.TargetID == "b" {
			found = true
		}
	}
	if !found {
		t.Fatal("active own commitment did not advertise ordinary cancellation")
	}
}
