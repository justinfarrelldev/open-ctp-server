package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestGovernorRejectedBuildNeedsCurrentDrainedPositiveOwnCommandResult(t *testing.T) {
	ctx := context.Background()
	in, ledger := governorLedgerDraft(t)
	in.EventSequence++
	in.Projection.Revision++
	page := governorPendingPage(in, ledger)
	page.Production = nil
	drained, err := ReplayGovernorBuildHistory(ctx, in, *ledger, page)
	if err != nil {
		t.Fatal(err)
	}
	unchanged, known, err := RejectGovernorBuildRequest(ctx, in, drained)
	if err != nil || known || !sameGovernorLedger(&unchanged, &drained) {
		t.Fatal("missing accepted insertion fabricated rejection", err)
	}
	notice := engine.Notification{ID: "order-rejected:" + strings.Repeat("0", 64), PlayerID: in.Projection.ViewerPlayerID, CommandID: ledger.Requests[0].CommandID, Kind: "order.rejected", Turn: in.Projection.Turn}
	in.Projection.Notifications = []engine.Notification{notice}
	if _, known, err := RejectGovernorBuildRequest(ctx, in, *ledger); err != nil || known {
		t.Fatal("undrained accepted history let a rejection race success", err)
	}
	failed, known, err := RejectGovernorBuildRequest(ctx, in, drained)
	if err != nil || !known || len(failed.Failures) != 1 {
		t.Fatal("actual positive owner command result did not finish failed body", err)
	}
	demand, err := failed.Demand()
	if err != nil || demand.Roles[retail.RoleDefense].Desired != 5 {
		t.Fatal("failed insertion consumed desired count", err)
	}
	if ledger.OutcomeVersion != GovernorBuildOutcomeVersion {
		t.Fatal("new source invocation did not explicitly bind outcome support")
	}
	for _, kind := range []string{"foreign", "other-command", "wrong-kind", "stale-turn", "future-turn", "malformed-id", "extra-private-fields"} {
		t.Run(kind, func(t *testing.T) {
			bad := notice
			switch kind {
			case "foreign":
				bad.PlayerID = "foreign"
			case "other-command":
				bad.CommandID = "unrelated"
			case "wrong-kind":
				bad.Kind = "production.completed"
			case "stale-turn":
				bad.Turn = ledger.CreatedTurn - 1
			case "future-turn":
				bad.Turn = in.Projection.Turn + 1
			case "malformed-id":
				bad.ID = "fake"
			case "extra-private-fields":
				bad.CityID = "invented-target"
			}
			view := in
			view.Projection.Notifications = []engine.Notification{bad}
			next, known, err := RejectGovernorBuildRequest(ctx, view, drained)
			if known || err == nil && len(next.Failures) != 0 {
				t.Fatal("nonmatching/stale/foreign notification resolved native request")
			}
		})
	}
}

// FillEmptyBuildQueues decrements only insert_ok. The shared simultaneous
// authority accepts257 plans into an empty queue but actually inserts256; the
// failed last command gets an immutable own order.rejected result, not credit.
func TestGovernorActualQueuedRejectionRestartNextCityAndAcceptedRoleDemand(t *testing.T) {
	testGovernorQueuedRejection(t, false)
}
func TestGovernorActualEvictedRejectionHistoryRestartNextCityAndAcceptedRoleDemand(t *testing.T) {
	testGovernorQueuedRejection(t, true)
}
func testGovernorQueuedRejection(t *testing.T, durable bool) {
	ctx := context.Background()
	state, policy := ownedGovernorBuildFixture(t)
	state.Phase.Mode = "simultaneous"
	state.Tiles = append(state.Tiles, engine.Tile{ID: "second-home", X: 3, Terrain: engine.TerrainPlains, Open: true})
	state.Cities = append(state.Cities, engine.City{ID: "second", OwnerID: "own", TileID: "second-home", Population: 1, Happiness: 100})
	sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("failed-build"), RNG: noSettlementCheckpointRNG{}}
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
		return events
	}
	in := ownedRallyPassInput(t, state)
	ledger, err := BeginGovernorBuildLedger(ctx, in, governorLedgerDemand())
	if err != nil {
		t.Fatal(err)
	}
	if durable {
		enabled, err := EnableGovernorBuildRejectionHistory(ctx, in, *ledger)
		if err != nil {
			t.Fatal(err)
		}
		ledger = &enabled
	}
	facts := governorLedgerFacts()
	facts.Demand, _ = ledger.Demand()
	choice, err := policy.ChooseCityBuild(facts, retail.CityRanks{Production: .5})
	if err != nil {
		t.Fatal(err)
	}
	tracked, err := TrackGovernorBuildRequest(ctx, in, *ledger, "city", "tracked-rejected-build", choice)
	if err != nil {
		t.Fatal(err)
	}
	work, err := PrepareGovernorBuildLedgerCheckpoint(ctx, in, &tracked)
	if err != nil {
		t.Fatal(err)
	}
	step, err := PlanOwnedGovernorProduction(ctx, in, "city", choice)
	if err != nil {
		t.Fatal(err)
	}
	// Freeze a genuinely eligible proposal first. Competing ordinary planning
	// receipts arrive before its submission; no private work changes, so its work
	// CAS is still current. Ordinary mechanics revalidates the delayed request.
	// This tests actual deferred rejection, not fresh queued-view eligibility.
	for i := 0; i < engine.MaxProductionQueueEntries; i++ {
		apply(engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: fmt.Sprintf("other-build-%d", i), ActorPlayerID: "own", Type: engine.CommandQueueProduction, Payload: json.RawMessage(`{"city_id":"city","item":{"id":"U0","kind":"unit","cost":5}}`)})
	}
	events := apply(engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "tracked-rejected-build", ActorPlayerID: "own", Type: step.Command.Type, Payload: step.Command.Payload, AI: work})
	if events[0].AIObservations != nil {
		t.Fatal("planned source request got fake accepted insertion")
	}
	if durable {
		for n := 0; n < engine.NotificationWindow+1; n++ {
			apply(engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: fmt.Sprintf("evict-after-tracked-%d", n), ActorPlayerID: "own", Type: engine.CommandQueueProduction, Payload: json.RawMessage(`{"city_id":"city","item":{"id":"U0","kind":"unit","cost":5}}`)})
		}
	}
	apply(engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "close-own", ActorPlayerID: "own", Type: engine.CommandRoundComplete})
	events = apply(engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "close-enemy", ActorPlayerID: "enemy", Type: engine.CommandRoundComplete})
	in = ownedRallyPassInput(t, state)
	ledger, err = GovernorBuildLedgerFromWork(ctx, in)
	if err != nil || ledger == nil {
		t.Fatal("queued restart lost pending native request", err)
	}
	if !durable {
		if len(in.Projection.Notifications) != 1 || in.Projection.Notifications[0].Kind != "order.rejected" || in.Projection.Notifications[0].CommandID != "tracked-rejected-build" {
			t.Fatal("fixture did not produce actual ordinary failed-body authority")
		}
	} else {
		if len(in.Projection.Notifications) != engine.NotificationWindow {
			t.Fatal("fixture did not fill notification window")
		}
		for _, notice := range in.Projection.Notifications {
			if notice.CommandID == "tracked-rejected-build" {
				t.Fatal("fixture retained supposedly evicted failed-body result")
			}
		}
	}
	batch, err := NewControllerWorkBatch(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	pageActual := actualProductionPage(in, ledger.Cursor, events)
	consumed := *ledger
	for offset := 0; offset < len(pageActual.Production); offset += MaxCityHistoryPageEntries {
		end := min(offset+MaxCityHistoryPageEntries, len(pageActual.Production))
		page := pageActual
		page.From = consumed.Cursor
		page.Production = pageActual.Production[offset:end]
		if end < len(pageActual.Production) {
			last := page.Production[len(page.Production)-1]
			page.Next = ProductionHistoryCursor{Sequence: last.Sequence, ActorOrdinal: last.Observation.Ordinal}
			page.Complete = false
		}
		consumed, err = ReplayGovernorBuildHistory(ctx, batch.Input(), consumed, page)
		if err != nil {
			t.Fatal(err)
		}
		work, err := PrepareGovernorBuildLedgerCheckpoint(ctx, batch.Input(), &consumed)
		if err != nil {
			t.Fatal(err)
		}
		if err := batch.Append(ctx, work); err != nil {
			t.Fatal(err)
		}
	}
	failed := consumed
	if durable {
		page := actualRejectionPage(batch.Input(), consumed.RejectionHistory.Cursor, events)
		for offset := 0; offset < len(page.Rejections); offset += MaxCityHistoryPageEntries {
			end := min(offset+MaxCityHistoryPageEntries, len(page.Rejections))
			part := page
			part.From = failed.RejectionHistory.Cursor
			part.Rejections = page.Rejections[offset:end]
			if end < len(page.Rejections) {
				last := part.Rejections[len(part.Rejections)-1]
				part.Next = RejectionHistoryCursor{Sequence: last.Sequence, ActorOrdinal: last.Observation.Ordinal}
				part.Complete = false
			}
			failed, err = ReplayGovernorBuildRejections(ctx, batch.Input(), failed, part)
			if err != nil {
				t.Fatal(err)
			}
			work, err = PrepareGovernorBuildLedgerCheckpoint(ctx, batch.Input(), &failed)
			if err != nil {
				t.Fatal(err)
			}
			if err = batch.Append(ctx, work); err != nil {
				t.Fatal(err)
			}
		}
		if len(failed.Failures) != 1 || failed.Failures[0].HistoryEntry == nil {
			t.Fatal("evicted actual journal proof did not finish failed request")
		}
	} else {
		var known bool
		failed, known, err = RejectGovernorBuildRequest(ctx, batch.Input(), consumed)
		if err != nil || !known || len(failed.Failures) != 1 || len(failed.Receipts) != 0 {
			t.Fatal("accepted planning falsely treated as successful BuildUnit", err)
		}
		work, err = PrepareGovernorBuildLedgerCheckpoint(ctx, batch.Input(), &failed)
		if err != nil {
			t.Fatal(err)
		}
		if err = batch.Append(ctx, work); err != nil {
			t.Fatal(err)
		}
	}
	facts.Demand, err = failed.Demand()
	if err != nil {
		t.Fatal(err)
	}
	choice, err = policy.ChooseCityBuild(facts, retail.CityRanks{Production: .5})
	if err != nil || choice.Choice.Role != retail.RoleDefense {
		t.Fatal("failed native body spent Defense desired and changed next-city choice", err)
	}
	tracked, err = TrackGovernorBuildRequest(ctx, batch.Input(), failed, "second", "tracked-good-build", choice)
	if err != nil {
		t.Fatal(err)
	}
	work, err = PrepareGovernorBuildLedgerCheckpoint(ctx, batch.Input(), &tracked)
	if err != nil {
		t.Fatal(err)
	}
	if err := batch.Append(ctx, work); err != nil {
		t.Fatal(err)
	}
	work, err = batch.Checkpoint(ctx)
	if err != nil || work.ExpectedSequence != in.Work.Sequence || work.Next.Sequence != in.Work.Sequence+1 {
		t.Fatal("outcome replay/request checkpoint did not collapse into single actual CAS", err)
	}
	step, err = PlanOwnedGovernorProduction(ctx, in, "second", choice)
	if err != nil || step.Command == nil {
		t.Fatal(err)
	}
	command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "tracked-good-build", ActorPlayerID: "own", Type: step.Command.Type, Payload: step.Command.Payload, AI: work}
	prior := state
	apply(command)
	if _, _, _, err := engine.Apply(state, command, state.Rules, sources); err == nil {
		t.Fatal("stale command/work CAS reused outcome")
	}
	if len(prior.Cities[0].Queue) == 0 {
		t.Fatal("fixture lost actual first-city queue")
	}
	apply(engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "close-own-2", ActorPlayerID: "own", Type: engine.CommandRoundComplete})
	events = apply(engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "close-enemy-2", ActorPlayerID: "enemy", Type: engine.CommandRoundComplete})
	in = ownedRallyPassInput(t, state)
	ledger, err = GovernorBuildLedgerFromWork(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	consumed, err = ReplayGovernorBuildHistory(ctx, in, *ledger, actualProductionPage(in, ledger.Cursor, events))
	if err != nil || len(consumed.Failures) != 1 || len(consumed.Receipts) != 1 || consumed.Receipts[0].RequestIndex != 1 {
		t.Fatal("accepted receipt skipped failed source request incorrectly", err)
	}
	demand, err := consumed.Demand()
	if err != nil || demand.Roles[retail.RoleDefense].Desired != 4 || demand.Roles[retail.RoleAir].Desired != 2 {
		t.Fatal("failed request debited or subsequent actual insertion lost exact native role", err)
	}
	work, err = PrepareGovernorBuildLedgerCheckpoint(ctx, in, &consumed)
	if err != nil {
		t.Fatal(err)
	}
	apply(engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "persist-real-results", ActorPlayerID: "own", Type: engine.CommandRoundComplete, AI: work})
	restored, err := GovernorBuildLedgerFromWork(ctx, ownedRallyPassInput(t, state))
	if err != nil || len(restored.Failures) != 1 || len(restored.Receipts) != 1 {
		t.Fatal("ordinary checkpoint/restart lost immutable failed/accepted outcomes", err)
	}
	evicted := ownedRallyPassInput(t, state)
	evicted.Projection.Notifications = nil
	retained, err := GovernorBuildLedgerFromWork(ctx, evicted)
	if err != nil || !reflect.DeepEqual(retained.Failures[0], restored.Failures[0]) {
		t.Fatal("later owner notification eviction erased already observed immutable failure", err)
	}
}
