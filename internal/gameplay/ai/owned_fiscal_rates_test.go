package ai

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func fiscalPolicyProgram(t *testing.T) (*rules.OriginalAIProgram, *OriginalFiscalPolicy) {
	t.Helper()
	files := originalPolicyTestFiles()
	files["strategies.txt"] = []byte(`BASE { PublicWorksPercent 58 SciencePercent 100 } ZERO { PublicWorksPercent 0 SciencePercent 0 }`)
	catalog, err := rules.CompileOriginalAI(rules.OriginalAIInput{Files: files})
	if err != nil {
		t.Fatal(err)
	}
	program, err := rules.NewOriginalAIProgram(catalog)
	if err != nil {
		t.Fatal(err)
	}
	strategy, _ := program.Strategy("BASE", nil)
	policy, err := CompileOriginalFiscalPolicy(context.Background(), program, strategy)
	if err != nil {
		t.Fatal(err)
	}
	return program, policy
}
func ownedFiscalFixture(t *testing.T) (engine.State, *OriginalFiscalPolicy) {
	t.Helper()
	state, _ := ownedResearchFixture(t, "Chaotic")
	program, policy := fiscalPolicyProgram(t)
	r, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	cap := 50
	r.Governments = []rules.RuntimeGovernmentDefinition{{ID: "FISCAL_G", MaxSciencePercent: &cap, Fiscal: &rules.RuntimeGovernmentFiscal{Version: rules.OriginalGovernmentFiscalVersion, MaxScienceRate: 0.5}}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	state.AIControl.RulesHash = hash
	state.AIControl.CatalogHash = program.ContentHash()
	for i := range state.Nations {
		if state.Nations[i].ID == "own" {
			zero := 0
			state.Nations[i].SciencePercent = &zero
			state.Nations[i].PublicWorksPercent = &zero
		}
	}
	state = fiscalApply(t, state, engine.CommandSetGovernment, json.RawMessage(`{"government_id":"FISCAL_G"}`))
	return state, policy
}
func fiscalApply(t *testing.T, state engine.State, command string, payload json.RawMessage) engine.State {
	t.Helper()
	next, _, _, err := engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "actual-fiscal-" + command, ActorPlayerID: "own", Type: command, Payload: payload}, state.Rules, engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("fiscal"), RNG: noSettlementCheckpointRNG{}})
	if err != nil {
		t.Fatal(err)
	}
	return next
}
func TestOwnedFiscalRatesSourcePWThenScienceOrdinaryInteger58Cap50AndNoRepeat(t *testing.T) {
	state, policy := ownedFiscalFixture(t)
	calls := state.RetailRNG.Calls
	first, err := PlanOwnedFiscalRates(context.Background(), ownedRallyPassInput(t, state), policy)
	if err != nil || !first.Known || first.Command == nil || first.Command.Type != engine.CommandSetPublicWorksRate {
		t.Fatal("source public works callback must precede science", first, err)
	}
	state = fiscalApply(t, state, first.Command.Type, first.Command.Payload)
	second, err := PlanOwnedFiscalRates(context.Background(), ownedRallyPassInput(t, state), policy)
	if err != nil || !second.Known || second.Command == nil || second.Command.Type != engine.CommandSetScienceRate {
		t.Fatal("actual accepted PW did not advance to source science", second, err)
	}
	state = fiscalApply(t, state, second.Command.Type, second.Command.Payload)
	raw, _ := engine.CanonicalStateJSON(state)
	state, err = engine.DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	done, err := PlanOwnedFiscalRates(context.Background(), ownedRallyPassInput(t, state), policy)
	if err != nil || !done.Known || !done.Done || done.Command != nil {
		t.Fatal("capped science request looped after actual accepted50/restart", done, err)
	}
	for _, nation := range state.Nations {
		if nation.ID == "own" && (nation.PublicWorksPercent == nil || *nation.PublicWorksPercent != 58 || nation.SciencePercent == nil || *nation.SciencePercent != 50) {
			t.Fatal("source integer percentage repair/shared science clamp not actual", nation)
		}
	}
	if state.RetailRNG.Calls != calls {
		t.Fatal("fiscal proposal/body invented RNG draws")
	}
	// Explicit zero overrides are source values, not missing native policy.
	program, _ := fiscalPolicyProgram(t)
	strategy, _ := program.Strategy("BASE", []string{"ZERO"})
	zero, err := CompileOriginalFiscalPolicy(context.Background(), program, strategy)
	if err != nil {
		t.Fatal(err)
	}
	step, err := PlanOwnedFiscalRates(context.Background(), ownedRallyPassInput(t, state), zero)
	if err != nil || step.Command == nil || string(step.Command.Payload) != `{"public_works_percent":0}` {
		t.Fatal("zero source PW overlay lost/unknown", step, err)
	}
}
