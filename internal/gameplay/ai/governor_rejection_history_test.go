package ai

import (
	"context"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func governorRejectionDraft(t *testing.T) (ControllerInput, GovernorBuildLedger) {
	t.Helper()
	ctx := context.Background()
	in, old := governorLedgerDraft(t)
	// This fixture creates a fresh invocation, not a migration of its helper's saved draft.
	in.Work = nil
	born, err := BeginGovernorBuildLedger(ctx, in, old.BaseDemand)
	if err != nil {
		t.Fatal(err)
	}
	enabled, err := EnableGovernorBuildRejectionHistory(ctx, in, *born)
	if err != nil {
		t.Fatal(err)
	}
	req := old.Requests[0]
	tracked, err := TrackGovernorBuildRequest(ctx, in, enabled, req.CityID, req.CommandID, req.Decision)
	if err != nil {
		t.Fatal(err)
	}
	return in, tracked
}
func actualRejectionPage(in ControllerInput, from RejectionHistoryCursor, events []engine.Event) RejectionHistoryPage {
	page := RejectionHistoryPage{Schema: RejectionHistoryPageVersion, GameID: in.GameID, PlayerID: in.Projection.ViewerPlayerID, RulesHash: in.RulesHash, CatalogHash: in.CatalogHash, From: from, Next: RejectionHistoryCursor{Sequence: in.EventSequence, ActorOrdinal: -1}, ThroughSequence: in.EventSequence, Complete: true, Rejections: []RejectionHistoryEntry{}}
	for _, event := range events {
		if event.AIObservations == nil {
			continue
		}
		ordinal := 0
		for _, fact := range event.AIObservations.Rejections {
			if fact.PlayerID != page.PlayerID {
				continue
			}
			fact.Ordinal = ordinal
			ordinal++
			page.Rejections = append(page.Rejections, RejectionHistoryEntry{Sequence: event.Sequence, Revision: in.Projection.Revision, Observation: fact})
		}
	}
	return page
}
func governorRejectedPage(in ControllerInput, ledger GovernorBuildLedger) RejectionHistoryPage {
	request := ledger.Requests[0]
	notice := engine.Notification{ID: "order-rejected:" + strings.Repeat("1", 64), PlayerID: ledger.Identity.PlayerID, CommandID: request.CommandID, Kind: "order.rejected", Turn: in.Projection.Turn}
	return RejectionHistoryPage{Schema: RejectionHistoryPageVersion, GameID: in.GameID, PlayerID: ledger.Identity.PlayerID, RulesHash: in.RulesHash, CatalogHash: in.CatalogHash, From: ledger.RejectionHistory.Cursor, Next: RejectionHistoryCursor{Sequence: in.EventSequence, ActorOrdinal: -1}, ThroughSequence: in.EventSequence, Complete: true, Rejections: []RejectionHistoryEntry{{Sequence: in.EventSequence, Revision: in.Projection.Revision, Observation: engine.AIRejectionObservation{Ordinal: 0, PlayerID: ledger.Identity.PlayerID, CommandType: engine.CommandQueueProduction, Notification: notice}}}}
}
func TestGovernorDurableRejectionIsExplicitAndNeverAbsentInsertionInference(t *testing.T) {
	ctx := context.Background()
	in, ledger := governorRejectionDraft(t)
	if _, err := PrepareGovernorBuildLedgerCheckpoint(ctx, in, &ledger); err != nil {
		t.Fatal("explicit current birth/request rejected", err)
	}
	in.EventSequence++
	in.Projection.Revision++
	page := governorRejectedPage(in, ledger)
	if _, err := ReplayGovernorBuildRejections(ctx, in, ledger, page); err == nil {
		t.Fatal("rejection raced undrained accepted history")
	}
	production := governorPendingPage(in, &ledger)
	production.Production = nil
	drained, err := ReplayGovernorBuildHistory(ctx, in, ledger, production)
	if err != nil {
		t.Fatal(err)
	}
	// No current presentation notification: the positive historical body, not a
	// missing insertion or projection hydration, must prove the failed request.
	in.Projection.Notifications = nil
	failed, err := ReplayGovernorBuildRejections(ctx, in, drained, page)
	if err != nil || len(failed.Failures) != 1 || failed.Failures[0].HistoryEntry == nil {
		t.Fatal("evicted positive body did not resolve", err)
	}
	d, err := failed.Demand()
	if err != nil || d.Roles[retail.RoleDefense].Desired != 5 {
		t.Fatal("failed body debited source role", err)
	}
	empty := page
	empty.Rejections = nil
	missing, err := ReplayGovernorBuildRejections(ctx, in, drained, empty)
	if err != nil || len(missing.Failures) != 0 {
		t.Fatal("absent positive result became failure", err)
	}
	if _, err := EnableGovernorBuildRejectionHistory(ctx, in, drained); err == nil {
		t.Fatal("live invocation rebound outcome policy")
	}
	legacy := drained
	legacy.RejectionHistory = nil
	if _, err := ReplayGovernorBuildRejections(ctx, in, legacy, page); err == nil {
		t.Fatal("old notification-only policy silently migrated")
	}
	for _, kind := range []string{"actor", "type", "schema", "frontier", "revision", "turn", "ordinal", "notification", "gap"} {
		t.Run(kind, func(t *testing.T) {
			raw, err := cloneRejectionPage(page)
			if err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "actor":
				raw.Rejections[0].Observation.PlayerID = "foreign"
			case "type":
				raw.Rejections[0].Observation.CommandType = engine.CommandEditProduction
			case "schema":
				raw.Schema = "future"
			case "frontier":
				raw.ThroughSequence++
			case "revision":
				raw.Rejections[0].Revision = ledger.CreatedRevision
			case "turn":
				raw.Rejections[0].Observation.Notification.Turn++
			case "ordinal":
				raw.Rejections[0].Observation.Ordinal = 1
			case "notification":
				raw.Rejections[0].Observation.Notification.Amount = 1
			case "gap":
				raw.From.ActorOrdinal = 0
				raw.Rejections = nil
			}
			if _, err := ReplayGovernorBuildRejections(ctx, in, drained, raw); err == nil {
				t.Fatal("invalid actual outcome accepted")
			}
		})
	}
}
