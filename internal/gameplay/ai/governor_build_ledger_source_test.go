package ai

import (
	"context"
	"errors"
	"testing"
)

type governorBuildHistoryFunc func(context.Context, int64, string, int64, ProductionHistoryCursor, int) (ProductionHistoryPage, error)

func (f governorBuildHistoryFunc) ProductionObservationHistory(ctx context.Context, game int64, player string, through int64, from ProductionHistoryCursor, limit int) (ProductionHistoryPage, error) {
	return f(ctx, game, player, through, from, limit)
}
func TestGovernorLedgerReadsOneBoundedAuthorizedPageAndPreservesDrainFrontier(t *testing.T) {
	ctx := context.Background()
	in, ledger := governorLedgerDraft(t)
	in.EventSequence++
	in.Projection.Revision++
	page := governorPendingPage(in, ledger)
	page.Complete = false
	page.Next.ActorOrdinal = 0
	calls := 0
	source := governorBuildHistoryFunc(func(_ context.Context, game int64, player string, through int64, from ProductionHistoryCursor, limit int) (ProductionHistoryPage, error) {
		calls++
		if game != in.GameID || player != in.Projection.ViewerPlayerID || through != page.ThroughSequence || from != ledger.Cursor || limit != 7 {
			t.Fatal("consumer fetched foreign/unbounded/unfixed source history")
		}
		return page, nil
	})
	partial, err := ReadGovernorBuildHistory(ctx, in, *ledger, source, 7)
	if err != nil || calls != 1 || !partial.Draining || len(partial.Receipts) != 1 {
		t.Fatal("did not consume exactly one real history page", err)
	}
	in.EventSequence++
	ledger = &partial
	page.From = partial.Cursor
	page.Next.ActorOrdinal = -1
	page.Complete = true
	page.Production = append([]ProductionHistoryEntry(nil), page.Production...)
	page.Production[0].Observation.Ordinal = 1
	page.Production[0].Observation.CommandID = "untracked-second"
	page.Production[0].Observation.EntryID = "untracked-entry"
	done, err := ReadGovernorBuildHistory(ctx, in, partial, source, 7)
	if err != nil || calls != 2 || done.Draining || done.Cursor.Sequence != page.ThroughSequence {
		t.Fatal("new snapshot widened already-draining frontier", err)
	}
	gap := governorBuildHistoryFunc(func(context.Context, int64, string, int64, ProductionHistoryCursor, int) (ProductionHistoryPage, error) {
		return ProductionHistoryPage{}, ErrProductionHistoryGap
	})
	if _, err := ReadGovernorBuildHistory(ctx, in, done, gap, 7); !errors.Is(err, ErrProductionHistoryGap) {
		t.Fatal("missing source history treated as empty or retry credit", err)
	}
	if _, err := ReadGovernorBuildHistory(ctx, in, done, nil, 7); err == nil {
		t.Fatal("missing authorized history invented completion")
	}
}
