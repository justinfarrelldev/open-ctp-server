package ai

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

type governorRejectionReader struct {
	page         RejectionHistoryPage
	through      int64
	after        RejectionHistoryCursor
	limit, calls int
}

func (s *governorRejectionReader) RejectionObservationHistory(_ context.Context, _ int64, _ string, through int64, after RejectionHistoryCursor, limit int) (RejectionHistoryPage, error) {
	s.through = through
	s.after = after
	s.limit = limit
	s.calls++
	return s.page, nil
}
func TestGovernorRejectionReaderKeepsOneBoundedRequestedFrontier(t *testing.T) {
	ctx := context.Background()
	in, ledger := governorRejectionDraft(t)
	in.EventSequence++
	in.Projection.Revision++
	p := governorPendingPage(in, &ledger)
	p.Production = nil
	drained, err := ReplayGovernorBuildHistory(ctx, in, ledger, p)
	if err != nil {
		t.Fatal(err)
	}
	source := &governorRejectionReader{page: governorRejectedPage(in, drained)}
	next, err := ReadGovernorBuildRejections(ctx, in, drained, source, 1)
	if err != nil || source.calls != 1 || source.through != in.EventSequence || source.after != drained.RejectionHistory.Cursor || source.limit != 1 || len(next.Failures) != 1 {
		t.Fatal("bounded source handoff changed scope or consumed no positive authority", err)
	}
	source.page.ThroughSequence++
	if _, err := ReadGovernorBuildRejections(ctx, in, drained, source, 1); err == nil {
		t.Fatal("source widened requested frontier")
	}
	if _, err := ReadGovernorBuildRejections(ctx, in, drained, nil, 1); err == nil {
		t.Fatal("nil source permitted")
	}
	if _, err := ReadGovernorBuildRejections(ctx, in, drained, source, MaxCityHistoryPageEntries+1); err == nil {
		t.Fatal("unbounded rejection source permitted")
	}
}

func TestGovernorRejectionExplicitPolicyComposesWithNativeCityBirthAndRequest(t *testing.T) {
	ctx := context.Background()
	_, batch, ledger := normalCityPassBirthPolicy(t, true)
	step, err := NextNormalGovernorBuild(ctx, batch.Input(), *ledger, normalCityPassFacts(batch.Input(), "Z"), "history-bound-first-Z")
	if err != nil || step.Command == nil || step.Ledger.RejectionHistory == nil {
		t.Fatal("explicit rejection policy broke native city coordinator birth", err)
	}
	work, err := PrepareGovernorBuildLedgerCheckpoint(ctx, batch.Input(), &step.Ledger)
	if err != nil {
		t.Fatal(err)
	}
	if err = batch.Append(ctx, work); err != nil {
		t.Fatal("source visit replay dropped explicit outcome policy", err)
	}
}

func TestGovernorRejectionAlreadyDrainedEmptyPageIsNotBookkeepingProgress(t *testing.T) {
	in, ledger := governorRejectionDraft(t)
	page := actualRejectionPage(in, ledger.RejectionHistory.Cursor, nil)
	next, err := ReplayGovernorBuildRejections(context.Background(), in, ledger, page)
	if err != nil || !sameGovernorLedger(&next, &ledger) {
		t.Fatal("already-drained empty family page manufactured proof mutation", err)
	}
}

func TestGovernorRejectionPartialParentPinnedFrontierAndMissingRemainder(t *testing.T) {
	ctx := context.Background()
	in, ledger := governorRejectionDraft(t)
	in.EventSequence++
	in.Projection.Revision++
	production := governorPendingPage(in, &ledger)
	production.Production = nil
	drained, err := ReplayGovernorBuildHistory(ctx, in, ledger, production)
	if err != nil {
		t.Fatal(err)
	}
	page := governorRejectedPage(in, drained)
	page.Next = RejectionHistoryCursor{Sequence: in.EventSequence, ActorOrdinal: 0}
	page.Complete = false
	partial, err := ReplayGovernorBuildRejections(ctx, in, drained, page)
	if err != nil {
		t.Fatal(err)
	}
	missing := page
	missing.From = partial.RejectionHistory.Cursor
	missing.Rejections = nil
	missing.Next.ActorOrdinal = -1
	missing.Complete = true
	if _, err := ReplayGovernorBuildRejections(ctx, in, partial, missing); !errors.Is(err, ErrRejectionHistoryGap) {
		t.Fatal("known failed-body remainder silently drained", err)
	}
	// A newer snapshot cannot widen an old third-family drain; the ordinary
	// production family is independently advanced first, never cursor-cast.
	in.EventSequence++
	in.Projection.Revision++
	production = governorPendingPage(in, &partial)
	production.Production = nil
	current, err := ReplayGovernorBuildHistory(ctx, in, partial, production)
	if err != nil {
		t.Fatal(err)
	}
	tail := page
	tail.From = partial.RejectionHistory.Cursor
	tail.Rejections = append([]RejectionHistoryEntry(nil), page.Rejections...)
	tail.Rejections[0].Observation.Ordinal = 1
	tail.Rejections[0].Observation.Notification.CommandID = "untracked-rejection"
	tail.Next = RejectionHistoryCursor{Sequence: page.ThroughSequence, ActorOrdinal: -1}
	tail.Complete = true
	widened := tail
	widened.ThroughSequence = in.EventSequence
	widened.Next.Sequence = in.EventSequence
	if _, err := ReplayGovernorBuildRejections(ctx, in, current, widened); err == nil {
		t.Fatal("new snapshot widened pinned rejected-body drain")
	}
	complete, err := ReplayGovernorBuildRejections(ctx, in, current, tail)
	if err != nil || complete.RejectionHistory.Draining {
		t.Fatal("exact old frontier could not finish", err)
	}
	if governorRejectionsCurrent(in, complete) {
		t.Fatal("old drain became current without new actual family page")
	}
	duplicate := tail
	duplicate.Rejections = append([]RejectionHistoryEntry(nil), tail.Rejections...)
	duplicate.Rejections[0].Observation.Notification = page.Rejections[0].Observation.Notification
	if _, err := ReplayGovernorBuildRejections(ctx, in, current, duplicate); err == nil {
		t.Fatal("later duplicate rejection reused request identity")
	}
}

func TestGovernorRejectionPolicyOmissionAndRawProofCannotRebind(t *testing.T) {
	ctx := context.Background()
	in, ledger := governorRejectionDraft(t)
	birth, err := PrepareGovernorBuildLedgerCheckpoint(ctx, in, &ledger)
	if err != nil {
		t.Fatal(err)
	}
	in.Work = &birth.Next
	in.EventSequence++
	in.Projection.Revision++
	production := governorPendingPage(in, &ledger)
	production.Production = nil
	drained, err := ReplayGovernorBuildHistory(ctx, in, ledger, production)
	if err != nil {
		t.Fatal(err)
	}
	work, err := PrepareGovernorBuildLedgerCheckpoint(ctx, in, &drained)
	if err != nil {
		t.Fatal(err)
	}
	in.Work = &work.Next
	failed, err := ReplayGovernorBuildRejections(ctx, in, drained, governorRejectedPage(in, drained))
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"missing-page", "baseline", "source-entry", "demand", "policy"} {
		t.Run(kind, func(t *testing.T) {
			bad, err := cloneGovernorBuildLedger(failed)
			if err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "missing-page":
				bad.RejectionHistory = drained.RejectionHistory
			case "baseline":
				bad.RejectionHistory.Baseline.Sequence--
			case "source-entry":
				bad.Failures[0].HistoryEntry.Revision++
			case "demand":
				bad.BaseDemand.Roles[0].Desired++
			case "policy":
				bad.RejectionHistory = nil
				bad.Failures[0].HistoryEntry = nil
			}
			root, err := controllerWorkRoot(ctx, in)
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := json.Marshal(governorBuildWork{Schema: governorBuildWorkVersion, Identity: in.Identity(), Generation: bad.Generation, Ledger: &bad})
			sum := sha256.Sum256(raw)
			forged, err := prepareControllerComponentWork(in, root, governorBuildWorkKey, raw, hex.EncodeToString(sum[:]))
			if err != nil {
				return
			}
			batch, err := NewControllerWorkBatch(ctx, in)
			if err != nil {
				t.Fatal(err)
			}
			if err = batch.Append(ctx, forged); err == nil {
				t.Fatal("fresh raw checksum laundered rejected-body progress/proof/policy")
			}
		})
	}
	if _, err := PrepareGovernorBuildLedgerCheckpoint(ctx, in, nil); err == nil {
		t.Fatal("pending history request cleared without positive result")
	}
	legacyIn, old := governorLedgerDraft(t)
	raw, _ := json.Marshal(old)
	if strings.Contains(string(raw), "rejection_history") || strings.Contains(string(raw), "history_entry") {
		t.Fatal("old notification-only work acquired optional durable proof policy")
	}
	if _, err := EnableGovernorBuildRejectionHistory(ctx, legacyIn, *old); err == nil {
		t.Fatal("saved invocation migrated outcome policy")
	}
}
