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

// Source GetAgreementDuration = current round - agreement.start. This produces
// the real first-war boundary (duration1) from ordinary set-war/pass state, not
// supplied clocks, contact age, fake native slots or a global foreign census.
func TestObservedOwnWarTimingDrivesActualFirstWarReplacementAfterNextRound(t *testing.T) {
	ctx := context.Background()
	state, history := nativeOrderedCitiesFixture(t, func(r *rules.RuntimeRules) { r.WarHistoryVersion = rules.OriginalWarHistoryVersion })
	sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("observed-first-war"), RNG: noSettlementCheckpointRNG{}}
	allEvents := []engine.Event{}
	apply := func(command engine.Command) []engine.Event {
		t.Helper()
		next, events, _, err := engine.Apply(state, command, state.Rules, sources)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := engine.CanonicalStateJSON(next)
		if err != nil {
			t.Fatal(err)
		}
		state, err = engine.DecodeCanonicalStateJSON(raw)
		if err != nil {
			t.Fatal(err)
		}
		allEvents = append(allEvents, events...)
		return events
	}
	in := ownedRallyPassInput(t, state)
	work, err := PrepareSettlementHistoryCheckpoint(ctx, in, history)
	if err != nil {
		t.Fatal(err)
	}
	apply(engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "queue-before-war", ActorPlayerID: "own", Type: engine.CommandQueueProduction, Payload: json.RawMessage(`{"city_id":"Z","item":{"id":"U1","kind":"unit","cost":10}}`), AI: work})
	apply(engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "actual-declare-war", ActorPlayerID: "own", Type: engine.CommandSetWar, Payload: json.RawMessage(`{"target_player_id":"enemy","at_war":true}`)})
	in = ownedRallyPassInput(t, state)
	now, err := ObserveGovernorFirstWarFromProjection(ctx, in)
	if err != nil || !now.FirstTurn.Known || now.FirstTurn.Value {
		t.Fatal("same-round duration0 incorrectly became native first-war1", err)
	}
	apply(engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "close-war-own", ActorPlayerID: "own", Type: engine.CommandPass})
	apply(engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "close-war-enemy", ActorPlayerID: "enemy", Type: engine.CommandPass})
	in = ownedRallyPassInput(t, state)
	boundary, err := ObserveGovernorFirstWarFromProjection(ctx, in)
	if err != nil || !boundary.FirstTurn.Known || !boundary.FirstTurn.Value || boundary.Projected == nil {
		t.Fatal("actual ordinary next round failed to produce native own first-war timing", err)
	}
	saved, err := SettlementHistoryFromWork(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	history, err = ReplaySettlementCityHistory(ctx, in, *saved, actualNativeCityPage(in, saved.Cursor, allEvents))
	if err != nil {
		t.Fatal(err)
	}
	batch, err := NewControllerWorkBatch(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	work, err = PrepareSettlementHistoryCheckpoint(ctx, in, history)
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
	facts := normalCityPassFacts(in, "Z")
	options, err := engine.InspectProductionReplacement(state, "Z", "own", true)
	if err != nil {
		t.Fatal(err)
	}
	facts.Replacement = &GovernorReplacementQuote{Identity: in.Identity(), Revision: in.Projection.Revision, Turn: in.Projection.Turn, CityID: "Z", Options: options}
	step, err := NextFirstWarGovernorBuild(ctx, batch.Input(), *ledger, facts, "real-first-war-replace")
	if err != nil || step.Command == nil || step.Command.Type != engine.CommandEditProduction {
		t.Fatal("actual own timing did not drive busy first-war replacement", err)
	}
	work, err = PrepareGovernorBuildLedgerCheckpoint(ctx, batch.Input(), &step.Ledger)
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
	events := apply(engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "real-first-war-replace", ActorPlayerID: "own", Type: step.Command.Type, Payload: step.Command.Payload, AI: work})
	in = ownedRallyPassInput(t, state)
	ledger, err = GovernorBuildLedgerFromWork(ctx, in)
	if err != nil || ledger.CityPass.WarBoundary.Projected == nil {
		t.Fatal("canonical restart lost actual owner timing evidence", err)
	}
	consumed, err := ReplayGovernorBuildHistory(ctx, in, *ledger, actualProductionPage(in, ledger.Cursor, events))
	if err != nil || len(consumed.Receipts) != 1 || consumed.Receipts[0].Entry.Observation.Operation != "edit" {
		t.Fatal("actual timed first-war replacement lost exact body receipt", err)
	}
}
