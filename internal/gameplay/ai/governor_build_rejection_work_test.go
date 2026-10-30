package ai

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func governorOutcomeInput(t *testing.T) (ControllerInput, GovernorBuildLedger) {
	t.Helper()
	in, ledger := governorLedgerDraft(t)
	in.EventSequence++
	in.Projection.Revision++
	page := governorPendingPage(in, ledger)
	page.Production = nil
	drained, err := ReplayGovernorBuildHistory(context.Background(), in, *ledger, page)
	if err != nil {
		t.Fatal(err)
	}
	in.Projection.Notifications = []engine.Notification{{ID: "order-rejected:" + strings.Repeat("0", 64), PlayerID: in.Projection.ViewerPlayerID, Kind: "order.rejected", Turn: in.Projection.Turn, CommandID: ledger.Requests[0].CommandID}}
	return in, drained
}
func TestGovernorOutcomeLegacyOmissionCannotMigrateWithinInvocation(t *testing.T) {
	ctx := context.Background()
	in, drained := governorOutcomeInput(t)
	drained.OutcomeVersion = ""
	root, err := controllerWorkRoot(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(governorBuildWork{Schema: governorBuildWorkVersion, Identity: in.Identity(), Generation: drained.Generation, Ledger: &drained})
	if strings.Contains(string(raw), "outcome_version") || strings.Contains(string(raw), "failures") {
		t.Fatal("legacy accepted-only work acquired optional outcome metadata")
	}
	hash := sha256.Sum256(raw)
	work, err := prepareControllerComponentWork(in, root, governorBuildWorkKey, raw, hex.EncodeToString(hash[:]))
	if err != nil {
		t.Fatal(err)
	}
	in.Work = &work.Next
	legacy, err := GovernorBuildLedgerFromWork(ctx, in)
	if err != nil || legacy.OutcomeVersion != "" {
		t.Fatal("old accepted-only component could not load unchanged", err)
	}
	if _, known, err := RejectGovernorBuildRequest(ctx, in, *legacy); err == nil || known {
		t.Fatal("missing legacy rejection policy treated as opted in")
	}
	changed := *legacy
	changed.OutcomeVersion = GovernorBuildOutcomeVersion
	if _, err := PrepareGovernorBuildLedgerCheckpoint(ctx, in, &changed); err == nil {
		t.Fatal("saved invocation rebound outcome semantics")
	}
	page := governorPendingPage(in, legacy)
	page.From = legacy.Cursor
	in.EventSequence++
	in.Projection.Revision++
	page.Next.Sequence = in.EventSequence
	page.ThroughSequence = in.EventSequence
	page.Production[0].Sequence = in.EventSequence
	page.Production[0].Revision = in.Projection.Revision
	accepted, err := ReplayGovernorBuildHistory(ctx, in, *legacy, page)
	if err != nil {
		t.Fatal("legacy accepted-only source replay regressed", err)
	}
	if _, err := PrepareGovernorBuildLedgerCheckpoint(ctx, in, &accepted); err != nil {
		t.Fatal("legacy accepted-only work checkpoint regressed", err)
	}
	if accepted.OutcomeVersion != "" || len(accepted.Failures) != 0 {
		t.Fatal("ordinary accepted replay migrated omitted metadata")
	}
}
func TestGovernorOutcomeRawForgedNotificationCannotAdvanceOrClearPendingSource(t *testing.T) {
	ctx := context.Background()
	in, drained := governorOutcomeInput(t)
	replayed, err := PrepareGovernorBuildLedgerCheckpoint(ctx, in, &drained)
	if err != nil {
		t.Fatal(err)
	}
	in.Work = &replayed.Next
	failed, known, err := RejectGovernorBuildRequest(ctx, in, drained)
	if err != nil || !known {
		t.Fatal(err)
	}
	in.Projection.Notifications = nil
	batch, err := NewControllerWorkBatch(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	root, err := controllerWorkRoot(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(governorBuildWork{Schema: governorBuildWorkVersion, Identity: in.Identity(), Generation: failed.Generation, Ledger: &failed})
	hash := sha256.Sum256(raw)
	work, err := prepareControllerComponentWork(in, root, governorBuildWorkKey, raw, hex.EncodeToString(hash[:]))
	if err != nil {
		t.Fatal(err)
	}
	if err := batch.Append(ctx, work); err == nil {
		t.Fatal("raw checksum laundered unobserved failed-body proof")
	}
	if _, err := PrepareGovernorBuildLedgerCheckpoint(ctx, in, nil); err == nil {
		t.Fatal("no accepted/rejected outcome silently cleared source request")
	}
}
func TestGovernorOutcomeLateInsertionCannotResurrectRejectedRequest(t *testing.T) {
	ctx := context.Background()
	in, drained := governorOutcomeInput(t)
	failed, known, err := RejectGovernorBuildRequest(ctx, in, drained)
	if err != nil || !known {
		t.Fatal(err)
	}
	in.EventSequence++
	in.Projection.Revision++
	page := governorPendingPage(in, &failed)
	if _, err := ReplayGovernorBuildHistory(ctx, in, failed, page); err == nil {
		t.Fatal("later insertion reused rejected command identity and debited desired role")
	}
	duplicate := failed
	duplicate.Failures = append(append([]GovernorBuildFailure(nil), failed.Failures...), failed.Failures[0])
	if _, err := duplicate.Demand(); err == nil {
		t.Fatal("derived source count accepted duplicate failed request")
	}
}
func TestGovernorOutcomeAcceptedReceiptCannotAlsoBeRejection(t *testing.T) {
	ctx := context.Background()
	in, ledger := governorLedgerDraft(t)
	in.EventSequence++
	in.Projection.Revision++
	page := governorPendingPage(in, ledger)
	accepted, err := ReplayGovernorBuildHistory(ctx, in, *ledger, page)
	if err != nil {
		t.Fatal(err)
	}
	in.Projection.Notifications = []engine.Notification{{ID: "order-rejected:" + strings.Repeat("0", 64), PlayerID: in.Projection.ViewerPlayerID, Kind: "order.rejected", Turn: in.Projection.Turn, CommandID: ledger.Requests[0].CommandID}}
	if _, _, err := RejectGovernorBuildRequest(ctx, in, accepted); err == nil {
		t.Fatal("native request had actual insertion and contradictory rejected result")
	}
}
