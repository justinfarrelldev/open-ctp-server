package ai

import (
	"context"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func firstWarCityPassBirth(t *testing.T) (engine.State, *ControllerWorkBatch, *GovernorBuildLedger) {
	t.Helper()
	ctx := context.Background()
	state, history := nativeOrderedCitiesFixture(t)
	for i := range state.Cities {
		if state.Cities[i].ID == "Z" {
			state.Cities[i].Queue = []engine.ProductionItem{{ID: "U1", Kind: engine.ProductionUnit, Cost: 10}}
			state.Cities[i].StoredProduction = 9
		}
	}
	in := ownedRallyPassInput(t, state)
	batch, err := NewControllerWorkBatch(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	work, err := PrepareSettlementHistoryCheckpoint(ctx, in, history)
	if err != nil {
		t.Fatal(err)
	}
	if err := batch.Append(ctx, work); err != nil {
		t.Fatal(err)
	}
	program := governorBuildProgram(t, false)
	active, _ := program.Strategy("BASE", nil)
	policy, err := CompileOriginalGovernorBuildPolicy(ctx, program, active)
	if err != nil {
		t.Fatal(err)
	}
	duration := int64(1)
	boundary, err := ObserveGovernorFirstWar(ctx, batch.Input(), retail.FirstWarFacts{SelfOrdinal: 1, Complete: true, Clocks: []retail.FirstWarClock{{PartnerOrdinal: 2, Exists: retail.GoalDecision{Known: true, Value: true}, Duration: &duration}}})
	if err != nil {
		t.Fatal(err)
	}
	ledger, err := BeginFirstWarGovernorBuildPass(ctx, batch.Input(), policy, governorLedgerDemand(), boundary)
	if err != nil {
		t.Fatal(err)
	}
	work, err = PrepareGovernorBuildLedgerCheckpoint(ctx, batch.Input(), ledger)
	if err != nil {
		t.Fatal(err)
	}
	if err := batch.Append(ctx, work); err != nil {
		t.Fatal(err)
	}
	return state, batch, ledger
}

// Source FirstTurnOfWar clock truth is supplied explicitly (the persistent own
// treaty-event producer remains separate); actual edit/append/work/replay bodies
// and native Z/A order are real ordinary authority, never private clear grants.
func TestFirstWarGovernorBuildPassActualBusyReplacementThenEmptyAppendAndRestart(t *testing.T) {
	ctx := context.Background()
	state, batch, ledger := firstWarCityPassBirth(t)
	sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("first-war-pass"), RNG: noSettlementCheckpointRNG{}}
	in := batch.Input()
	facts := normalCityPassFacts(in, "Z")
	options, err := engine.InspectProductionReplacement(state, "Z", "own", true)
	if err != nil {
		t.Fatal(err)
	}
	facts.Replacement = &GovernorReplacementQuote{Identity: in.Identity(), Revision: in.Projection.Revision, Turn: in.Projection.Turn, CityID: "Z", Options: options}
	step, err := NextFirstWarGovernorBuild(ctx, in, *ledger, facts, "war-build-Z")
	if err != nil || step.Command == nil || step.Command.Type != engine.CommandEditProduction || step.Command.EntityID != "Z" || step.Ledger.Requests[0].Operation != "edit" {
		t.Fatal("native first-war busy city did not use shared atomic replacement", err)
	}
	if _, err := NextNormalGovernorBuild(ctx, in, *ledger, facts, "wrong-mode"); err == nil {
		t.Fatal("normal pass entry silently executed war replacement")
	}
	work, err := PrepareGovernorBuildLedgerCheckpoint(ctx, in, &step.Ledger)
	if err != nil {
		t.Fatal(err)
	}
	if err := batch.Append(ctx, work); err != nil {
		t.Fatal(err)
	}
	work, err = batch.Checkpoint(ctx)
	if err != nil {
		t.Fatal(err)
	}
	command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "war-build-Z", ActorPlayerID: "own", Type: step.Command.Type, Payload: step.Command.Payload, AI: work}
	bad := command
	bad.Payload = []byte(`{"city_id":"Z","entries":[{"item_id":"unknown"}]}`)
	if _, _, _, err := engine.Apply(state, bad, state.Rules, sources); err == nil {
		t.Fatal("invalid first-war replacement destructively cleared old work/production")
	}
	apply := func(command engine.Command) []engine.Event {
		t.Helper()
		next, events, _, err := engine.Apply(state, command, state.Rules, sources)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, _, err := engine.Apply(next, command, next.Rules, sources); err == nil {
			t.Fatal("stale war replacement/pass CAS repeated")
		}
		raw, err := engine.CanonicalStateJSON(next)
		if err != nil {
			t.Fatal(err)
		}
		state, err = engine.DecodeCanonicalStateJSON(raw)
		if err != nil {
			t.Fatal(err)
		}
		return events
	}
	events := apply(command)
	for _, city := range state.Cities {
		if city.ID == "Z" && (len(city.Queue) != 1 || city.Queue[0].ID != "U0" || city.StoredProduction != 0) {
			t.Fatal("first-war mode retained source free shields or failed actual replacement")
		}
	}
	in = ownedRallyPassInput(t, state)
	ledger, err = GovernorBuildLedgerFromWork(ctx, in)
	if err != nil || ledger.CityPass.WarBoundary == nil {
		t.Fatal("restart lost pinned war boundary", err)
	}
	consumed, err := ReplayGovernorBuildHistory(ctx, in, *ledger, actualProductionPage(in, ledger.Cursor, events))
	if err != nil {
		t.Fatal(err)
	}
	batch, err = NewControllerWorkBatch(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	work, err = PrepareGovernorBuildLedgerCheckpoint(ctx, in, &consumed)
	if err != nil {
		t.Fatal(err)
	}
	if err := batch.Append(ctx, work); err != nil {
		t.Fatal(err)
	}
	step, err = NextFirstWarGovernorBuild(ctx, batch.Input(), consumed, normalCityPassFacts(in, "A"), "war-build-A")
	if err != nil || step.Command == nil || step.Command.Type != engine.CommandQueueProduction || step.Command.EntityID != "A" || step.Ledger.Requests[1].Decision.Choice.Role != retail.RoleAir {
		t.Fatal("war pass did not choose normal append/shared accepted tie at empty second city", err)
	}
	work, err = PrepareGovernorBuildLedgerCheckpoint(ctx, batch.Input(), &step.Ledger)
	if err != nil {
		t.Fatal(err)
	}
	if err := batch.Append(ctx, work); err != nil {
		t.Fatal(err)
	}
	work, err = batch.Checkpoint(ctx)
	if err != nil || work.ExpectedSequence != in.Work.Sequence || work.Next.Sequence != in.Work.Sequence+1 {
		t.Fatal("first-war receipt/next city consumed multiple actual CAS", err)
	}
	events = apply(engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "war-build-A", ActorPlayerID: "own", Type: step.Command.Type, Payload: step.Command.Payload, AI: work})
	in = ownedRallyPassInput(t, state)
	ledger, err = GovernorBuildLedgerFromWork(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	consumed, err = ReplayGovernorBuildHistory(ctx, in, *ledger, actualProductionPage(in, ledger.Cursor, events))
	if err != nil {
		t.Fatal(err)
	}
	complete, err := NextFirstWarGovernorBuild(ctx, in, consumed, nil, "")
	if err != nil || !complete.Complete || complete.Command != nil {
		t.Fatal("resolved native first-war city pass did not finish", err)
	}
	work, err = PrepareGovernorBuildLedgerCheckpoint(ctx, in, &complete.Ledger)
	if err != nil {
		t.Fatal(err)
	}
	apply(engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "first-war-terminal-pass", ActorPlayerID: "own", Type: engine.CommandPass, AI: work})
	saved, err := GovernorBuildLedgerFromWork(ctx, ownedRallyPassInput(t, state))
	if err != nil || len(saved.Receipts) != 2 || saved.CityPass.Version != GovernorFirstWarPassVersion {
		t.Fatal("actual pass/restart lost war-specific command outcomes", err)
	}
}
