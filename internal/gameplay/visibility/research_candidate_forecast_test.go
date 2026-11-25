package visibility

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestResearchChooserPublishesCandidateSpecificNotActiveTargetForecasts(t *testing.T) {
	r := rules.RuntimeRules{CompatibilityVersion: rules.CTP2CompatibilityVersion, Starter: rules.RuntimeStarter{Domain: engine.DomainLand, Movement: 1, Health: 1}, Advances: []rules.RuntimeAdvanceDefinition{{ID: "A", Cost: 10}, {ID: "B", Cost: 30}}, Units: []rules.RuntimeUnitDefinition{{ID: "U", Domain: engine.DomainLand, Movement: 1, Health: 1}}, Production: []rules.RuntimeProduction{{ID: "P", Kind: engine.ProductionBuilding, Cost: 10}}}
	s := projectionStateWithRuntime(t, r)
	s.Cities = nil
	s.Units = nil
	s.Nations = []engine.Nation{{ID: "a", ResearchTargetID: "A", ResearchProgress: 4}, {ID: "b"}}
	p, err := Project(s, "a")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(p.Research)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	var candidates []struct {
		CandidateID string `json:"candidate_id"`
		Turns       *int   `json:"turns"`
		Cost        *int   `json:"cost"`
		Progress    *int   `json:"progress"`
	}
	if err := json.Unmarshal(fields["candidate_forecasts"], &candidates); err != nil {
		t.Fatal("research chooser lacks candidate-specific contract", err)
	}
	if len(candidates) != 2 {
		t.Fatal("candidate forecasts missing", string(raw))
	}
	if !p.Contract.Features["candidate_research_forecasts"] {
		t.Fatal("candidate forecast capability absent")
	}
	// Foreign private progress/rates cannot change the viewer's candidates.
	s.Nations[1].ResearchTargetID = "B"
	s.Nations[1].ResearchProgress = 987654
	foreign, err := Project(s, "a")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p.Research.CandidateForecasts, foreign.Research.CandidateForecasts) {
		t.Fatal("private foreign research changed viewer forecast")
	}
	// Every new snapshot is rebound; an older result is not silently restamped.
	s.Revision++
	s.Nations[0].ResearchProgress = 7
	fresh, err := Project(s, "a")
	if err != nil {
		t.Fatal(err)
	}
	if fresh.Research.CandidateForecasts[0].Revision != s.Revision || *fresh.Research.CandidateForecasts[0].Turns != 3 || p.Research.CandidateForecasts[0].Revision == s.Revision || *p.Research.CandidateForecasts[0].Turns != 6 {
		t.Fatal("stale/revision-bound forecast mutated or reused")
	}
	if candidates[0].CandidateID != "A" || candidates[0].Turns == nil || *candidates[0].Turns != 6 || candidates[1].CandidateID != "B" || candidates[1].Turns == nil || *candidates[1].Turns != 30 {
		t.Fatal("active target remaining forecast reused for different candidate", string(raw))
	}
}
