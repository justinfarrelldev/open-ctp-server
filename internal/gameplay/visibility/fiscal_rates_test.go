package visibility

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeFiscalProjectionOwnActualRatesZeroOptionsAndForeignNoninterference(t *testing.T) {
	state := visibleWarHistoryState(t)
	r, _ := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	cap := 100
	r.Governments = []rules.RuntimeGovernmentDefinition{{ID: "G", MaxSciencePercent: &cap, Fiscal: &rules.RuntimeGovernmentFiscal{Version: rules.OriginalGovernmentFiscalVersion, MaxScienceRate: 1}}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	for i := range state.Nations {
		if state.Nations[i].ID == "a" {
			zero, pw := 0, 58
			state.Nations[i].GovernmentID = "G"
			state.Nations[i].SciencePercent = &zero
			state.Nations[i].PublicWorksPercent = &pw
		}
	}
	own, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	q := own.Diplomacy.FiscalRates
	if q == nil || q.PlayerID != "a" || q.SciencePercent == nil || *q.SciencePercent != 0 || q.MaxSciencePercent == nil || *q.MaxSciencePercent != 100 {
		t.Fatal("current source fiscal owner quote not projected")
	}
	before, _ := json.Marshal(q)
	foundZeroPW := false
	for _, action := range own.LegalActions {
		if action.Command == engine.CommandSetPublicWorksRate && action.TargetID == "0" {
			foundZeroPW = true
		}
	}
	if !foundZeroPW {
		t.Fatal("explicit source zero PW action unavailable under native fiscal profile")
	}
	*q.SciencePercent = 99
	for i := range state.Nations {
		if state.Nations[i].ID == "b" {
			secret := 91
			state.Nations[i].SciencePercent = &secret
			state.Nations[i].PublicWorksPercent = &secret
		}
	}
	after, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(after.Diplomacy.FiscalRates)
	if !bytes.Equal(before, encoded) {
		t.Fatal("foreign rates/returned own pointers changed native quote")
	}
	r.Governments[0].Fiscal = nil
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
	if legacy.Diplomacy.FiscalRates != nil {
		t.Fatal("old pin silently acquired native fiscal metadata")
	}
}
