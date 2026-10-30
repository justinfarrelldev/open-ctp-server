package ai

import (
	"context"
	"testing"
)

func TestProductionLedgerCannotCreditEditAsNormalAppendOrAcceptUnknownOperation(t *testing.T) {
	for _, operation := range []string{"edit", "future"} {
		t.Run(operation, func(t *testing.T) {
			ctx := context.Background()
			in, ledger := governorLedgerDraft(t)
			in.EventSequence++
			in.Projection.Revision++
			page := governorPendingPage(in, ledger)
			page.Production[0].Observation.Operation = operation
			if _, err := ReplayGovernorBuildHistory(ctx, in, *ledger, page); err == nil {
				t.Fatal("accepted operation substituted/unsupported but source desired role debited")
			}
		})
	}
}
