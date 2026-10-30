package ai

import (
	"context"
	"math"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

func TestGovernorLedgerDemandGetterRejectsRepeatedReceiptAndUnderflow(t *testing.T) {
	in, ledger := governorLedgerDraft(t)
	in.EventSequence++
	in.Projection.Revision++
	next, err := ReplayGovernorBuildHistory(context.Background(), in, *ledger, governorPendingPage(in, ledger))
	if err != nil {
		t.Fatal(err)
	}
	duplicate := next
	duplicate.Receipts = append(append([]GovernorBuildReceipt(nil), next.Receipts...), next.Receipts[0])
	if _, err := duplicate.Demand(); err == nil {
		t.Fatal("direct derived-demand getter debited duplicate receipt twice")
	}
	next.BaseDemand.Roles[retail.RoleDefense].Desired = math.MinInt64
	if _, err := next.Demand(); err == nil {
		t.Fatal("accepted native desired count subtraction wrapped")
	}
}
