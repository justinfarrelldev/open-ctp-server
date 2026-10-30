package ai

import (
	"context"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func normalCityPassFacts(in ControllerInput, city string) *GovernorBuildCityFacts {
	return &GovernorBuildCityFacts{Identity: in.Identity(), Revision: in.Projection.Revision, Turn: in.Projection.Turn, CityID: city, Known: true, Build: governorLedgerFacts(), Ranks: retail.CityRanks{Production: .5}}
}
func normalCityPassBirth(t *testing.T) (engine.State, *ControllerWorkBatch, *GovernorBuildLedger) {
	return normalCityPassBirthPolicy(t, false)
}
func normalCityPassBirthPolicy(t *testing.T, durableRejections bool) (engine.State, *ControllerWorkBatch, *GovernorBuildLedger) {
	t.Helper()
	ctx := context.Background()
	state, history := nativeOrderedCitiesFixture(t)
	in := ownedRallyPassInput(t, state)
	batch, err := NewControllerWorkBatch(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	work, err := PrepareSettlementHistoryCheckpoint(ctx, batch.Input(), history)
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
	ledger, err := BeginNormalGovernorBuildPass(ctx, batch.Input(), policy, governorLedgerDemand())
	if err != nil {
		t.Fatal(err)
	}
	if durableRejections {
		enabled, enableErr := EnableGovernorBuildRejectionHistory(ctx, batch.Input(), *ledger)
		if enableErr != nil {
			t.Fatal(enableErr)
		}
		ledger = &enabled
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

// Native FillEmptyBuildQueues visits source Z before A, NOT the sorted current
// A/Z snapshot, and waits for accepted bodies before choosing the next role.
func TestNormalGovernorBuildPassActualSourceOrderOutcomeDemandRestartAndPass(t *testing.T) {
	ctx := context.Background()
	state, batch, ledger := normalCityPassBirth(t)
	in := batch.Input()
	step, err := NextNormalGovernorBuild(ctx, in, *ledger, normalCityPassFacts(in, "Z"), "native-city-build-Z")
	if err != nil || !step.Known || step.Command == nil || step.Command.EntityID != "Z" || step.Ledger.Requests[0].Decision.Choice.Role != retail.RoleDefense {
		t.Fatal("normal governor did not select first native city/Defense deficit", err)
	}
	work, err := PrepareGovernorBuildLedgerCheckpoint(ctx, in, &step.Ledger)
	if err != nil {
		t.Fatal(err)
	}
	if err := batch.Append(ctx, work); err != nil {
		t.Fatal(err)
	}
	waiting, err := NextNormalGovernorBuild(ctx, batch.Input(), step.Ledger, normalCityPassFacts(in, "A"), "too-early")
	if err != nil || !waiting.Waiting || waiting.Command != nil || waiting.Complete {
		t.Fatal("normal source pass advanced before actual insertion result", err)
	}
	work, err = batch.Checkpoint(ctx)
	if err != nil {
		t.Fatal(err)
	}
	sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("native-normal-pass"), RNG: noSettlementCheckpointRNG{}}
	command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "native-city-build-Z", ActorPlayerID: "own", Type: step.Command.Type, Payload: step.Command.Payload, AI: work}
	bad := command
	bad.Payload = []byte(`{}`)
	if _, _, _, err := engine.Apply(state, bad, state.Rules, sources); err == nil {
		t.Fatal("failed normal source action committed visit/demand")
	}
	apply := func(command engine.Command) []engine.Event {
		t.Helper()
		next, events, _, err := engine.Apply(state, command, state.Rules, sources)
		if err != nil {
			t.Fatal(err)
		}
		if command.AI != nil {
			if _, _, _, err := engine.Apply(next, command, next.Rules, sources); err == nil {
				t.Fatal("stale native pass work CAS repeated action")
			}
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
	in = ownedRallyPassInput(t, state)
	ledger, err = GovernorBuildLedgerFromWork(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if ledger.CityPass == nil || ledger.CityPass.CityIDs[0] != "Z" || len(ledger.Receipts) != 0 {
		t.Fatal("canonical restart lost native source cohort/pending intent")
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
	step, err = NextNormalGovernorBuild(ctx, batch.Input(), consumed, normalCityPassFacts(in, "A"), "native-city-build-A")
	if err != nil || step.Command == nil || step.Command.EntityID != "A" || step.Ledger.Requests[1].Decision.Choice.Role != retail.RoleAir {
		t.Fatal("native second city did not share accepted demand/first-role tie", err)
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
		t.Fatal("normal receipt/next-city transition consumed multiple ordinary CAS", err)
	}
	events = apply(engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "native-city-build-A", ActorPlayerID: "own", Type: step.Command.Type, Payload: step.Command.Payload, AI: work})
	in = ownedRallyPassInput(t, state)
	ledger, err = GovernorBuildLedgerFromWork(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	consumed, err = ReplayGovernorBuildHistory(ctx, in, *ledger, actualProductionPage(in, ledger.Cursor, events))
	if err != nil {
		t.Fatal(err)
	}
	finished, err := NextNormalGovernorBuild(ctx, in, consumed, nil, "")
	if err != nil || !finished.Known || !finished.Complete || finished.Command != nil {
		t.Fatal("resolved final native city did not complete normal source pass", err)
	}
	work, err = PrepareGovernorBuildLedgerCheckpoint(ctx, in, &finished.Ledger)
	if err != nil {
		t.Fatal(err)
	}
	apply(engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "native-normal-pass-complete", ActorPlayerID: "own", Type: engine.CommandPass, AI: work})
	restored, err := GovernorBuildLedgerFromWork(ctx, ownedRallyPassInput(t, state))
	if err != nil || restored.CityPass == nil || len(restored.Receipts) != 2 {
		t.Fatal("ordinary terminal pass lost coordinated source outcomes", err)
	}
}
