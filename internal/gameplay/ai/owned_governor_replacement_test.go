package ai

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestOwnedGovernorReplacementActualAtomicEditNoPreservedShieldsAndExactAcceptedOperation(t *testing.T) {
	ctx := context.Background()
	state, policy := ownedGovernorBuildFixture(t)
	var runtime rules.RuntimeRules
	if err := json.Unmarshal(state.Rules.Definitions, &runtime); err != nil {
		t.Fatal(err)
	}
	runtime.Production = append(runtime.Production, rules.RuntimeProduction{ID: "B0", Kind: engine.ProductionBuilding, Cost: 9})
	definitions, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = definitions
	state.Rules.ContentHash = hash
	state.AIControl.RulesHash = hash
	state.Cities[0].Queue = []engine.ProductionItem{{ID: "B0", Kind: engine.ProductionBuilding, Cost: 9}}
	state.Cities[0].StoredProduction = 9
	in := ownedRallyPassInput(t, state)
	options, err := engine.InspectProductionReplacement(state, "city", "own", true)
	if err != nil {
		t.Fatal(err)
	}
	quote := GovernorReplacementQuote{Identity: in.Identity(), Revision: in.Projection.Revision, Turn: in.Projection.Turn, CityID: "city", Options: options}
	facts := governorLedgerFacts()
	facts.Demand = governorLedgerDemand()
	decision, err := policy.ChooseCityBuild(facts, retail.CityRanks{Production: .5})
	if err != nil {
		t.Fatal(err)
	}
	normal, err := PlanOwnedGovernorProduction(ctx, in, "city", decision)
	if err != nil || normal.Command != nil {
		t.Fatal("normal build silently replaced an existing queue")
	}
	for _, change := range []func(*GovernorReplacementQuote){func(q *GovernorReplacementQuote) { q.Identity.PlayerID = "foreign" }, func(q *GovernorReplacementQuote) { q.Revision++ }, func(q *GovernorReplacementQuote) { q.Turn++ }, func(q *GovernorReplacementQuote) { q.CityID = "foreign" }, func(q *GovernorReplacementQuote) { o := *q.Options; o.Operation = "append"; q.Options = &o }, func(q *GovernorReplacementQuote) { o := *q.Options; o.ContentHash = "foreign"; q.Options = &o }} {
		bad := quote
		change(&bad)
		if _, err := PlanOwnedGovernorReplacement(ctx, in, "city", decision, bad); err == nil {
			t.Fatal("unbound replacement quote granted an ordinary edit")
		}
	}
	unknown := quote
	unknown.Options = nil
	if step, err := PlanOwnedGovernorReplacement(ctx, in, "city", decision, unknown); err != nil || step.Known || step.Command != nil {
		t.Fatal("missing replacement query became permission", err)
	}
	step, err := PlanOwnedGovernorReplacement(ctx, in, "city", decision, quote)
	if err != nil || !step.Known || step.Command == nil || step.Command.Type != engine.CommandEditProduction {
		t.Fatal("bound replacement did not use actual shared edit authority", err)
	}
	var payload engine.EditProductionPayload
	if err := json.Unmarshal(step.Command.Payload, &payload); err != nil || len(payload.Entries) != 1 || payload.Entries[0].ItemID != "U0" || payload.Entries[0].EntryID != "" {
		t.Fatal("replacement payload invented costs/resources/retained an old queue")
	}
	ledger, err := BeginGovernorBuildLedger(ctx, in, governorLedgerDemand())
	if err != nil {
		t.Fatal(err)
	}
	tracked, err := TrackGovernorReplacementRequest(ctx, in, *ledger, "city", "native-replace", decision, quote)
	if err != nil {
		t.Fatal(err)
	}
	work, err := PrepareGovernorBuildLedgerCheckpoint(ctx, in, &tracked)
	if err != nil {
		t.Fatal(err)
	}
	sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("replacement"), RNG: noSettlementCheckpointRNG{}}
	command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "native-replace", ActorPlayerID: "own", Type: step.Command.Type, Payload: step.Command.Payload, AI: work}
	bad := command
	bad.Payload = []byte(`{"city_id":"city","entries":[{"item_id":"unknown"}]}`)
	if _, _, _, err := engine.Apply(state, bad, state.Rules, sources); err == nil {
		t.Fatal("failed atomic replacement committed native work or lost old production")
	}
	next, events, _, err := engine.Apply(state, command, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	if len(next.Cities[0].Queue) != 1 || next.Cities[0].Queue[0].ID != "U0" || next.Cities[0].StoredProduction != 0 || state.Cities[0].StoredProduction != 9 {
		t.Fatal("AI bypassed shared head-change loss/preserved source clear-path shields")
	}
	if _, _, _, err := engine.Apply(next, command, next.Rules, sources); err == nil {
		t.Fatal("stale replacement work repeated")
	}
	raw, err := engine.CanonicalStateJSON(next)
	if err != nil {
		t.Fatal(err)
	}
	state, err = engine.DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	in = ownedRallyPassInput(t, state)
	ledger, err = GovernorBuildLedgerFromWork(ctx, in)
	if err != nil || ledger == nil || ledger.Requests[0].Operation != "edit" {
		t.Fatal("canonical restart lost exact replacement operation", err)
	}
	page := actualProductionPage(in, ledger.Cursor, events)
	consumed, err := ReplayGovernorBuildHistory(ctx, in, *ledger, page)
	if err != nil {
		t.Fatal(err)
	}
	demand, err := consumed.Demand()
	if err != nil || demand.Roles[retail.RoleDefense].Desired != 4 || demand.Roles[retail.RoleAir].Desired != 2 {
		t.Fatal("actual replacement did not debit its source role exactly once", err)
	}
	page.Production[0].Observation.Operation = ""
	if _, err := ReplayGovernorBuildHistory(ctx, in, *ledger, page); err == nil {
		t.Fatal("append fact substituted for actual replacement operation")
	}
}
