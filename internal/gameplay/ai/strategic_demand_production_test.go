package ai

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestStrategicDemandActualAcceptedInsertionSavedOneEventBehindAndRestart(t *testing.T) {
	ctx := context.Background()
	state, policy := ownedGovernorBuildFixture(t)
	in := ownedRallyPassInput(t, state)
	ledger, err := BeginGovernorBuildLedger(ctx, in, governorLedgerDemand())
	if err != nil {
		t.Fatal(err)
	}
	facts := governorLedgerFacts()
	facts.Demand = ledger.BaseDemand
	choice, err := policy.ChooseCityBuild(facts, retail.CityRanks{Production: .5})
	if err != nil {
		t.Fatal(err)
	}
	tracked, err := TrackGovernorBuildRequest(ctx, in, *ledger, "city", "actual-source-build", choice)
	if err != nil {
		t.Fatal(err)
	}
	step, err := PlanOwnedGovernorProduction(ctx, in, "city", choice)
	if err != nil {
		t.Fatal(err)
	}
	work, err := PrepareGovernorBuildLedgerCheckpoint(ctx, in, &tracked)
	if err != nil {
		t.Fatal(err)
	}
	sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("strategic-demand"), RNG: noSettlementCheckpointRNG{}}
	next, events, _, err := engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "actual-source-build", ActorPlayerID: "own", Type: step.Command.Type, Payload: step.Command.Payload, AI: work}, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	restart := func(s engine.State) engine.State {
		t.Helper()
		raw, err := engine.CanonicalStateJSON(s)
		if err != nil {
			t.Fatal(err)
		}
		out, err := engine.DecodeCanonicalStateJSON(raw)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	state = restart(next)
	in = ownedRallyPassInput(t, state)
	if _, known, err := CaptureStrategicDemand(ctx, in); err != nil || known {
		t.Fatal("accepted body without replay invented consumed cache", err)
	}
	consumed, err := ReplayGovernorBuildHistory(ctx, in, tracked, actualProductionPage(in, tracked.Cursor, events))
	if err != nil {
		t.Fatal(err)
	}
	work, err = PrepareGovernorBuildLedgerCheckpoint(ctx, in, &consumed)
	if err != nil {
		t.Fatal(err)
	}
	// This ordinary pass persists the resolved source cache, necessarily making
	// history cursor one event older than the NEW canonical event frontier.
	next, _, _, err = engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "persist-source-results", ActorPlayerID: "own", Type: engine.CommandRoundComplete, Payload: json.RawMessage(`{}`), AI: work}, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	state = restart(next)
	in = ownedRallyPassInput(t, state)
	cache, known, err := CaptureStrategicDemand(ctx, in)
	if err != nil || !known || cache.Defense.Desired != 4 || cache.ThroughSequence >= in.EventSequence || cache.CapturedRevision != consumed.LastRevision || cache.CapturedTurn != consumed.LastTurn {
		t.Fatalf("saved historical source frontier %+v/%v/%v", cache, known, err)
	}
	raw, hash, err := EncodeStrategicDemand(ctx, cache)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeStrategicDemand(ctx, raw, hash, in)
	if err != nil || !reflect.DeepEqual(restored, cache) {
		t.Fatal("restart changed historical boundary", err)
	}
	// Later untracked events/current unit census do not recompute native cache.
	in.EventSequence += 3
	in.Projection.Revision += 3
	in.Projection.Turn++
	in.Projection.Units = nil
	later, known, err := CaptureStrategicDemand(ctx, in)
	if err != nil || !known || !reflect.DeepEqual(later, cache) {
		t.Fatal("unrelated later snapshot rewrote last native ComputeDesiredUnits cache", err)
	}
}
