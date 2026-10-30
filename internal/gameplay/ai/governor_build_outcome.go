package ai

import (
	"context"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

const GovernorBuildOutcomeVersion = "ctp2-observed-build-rejection-v1"

// A rejection is positive ordinary authority, not inferred absence of an
// insertion. The observation frame is retained after notification eviction.
type GovernorBuildFailure struct {
	RequestIndex    int                    `json:"request_index"`
	HistoryEntry    *RejectionHistoryEntry `json:"history_entry,omitempty"`
	Notification    engine.Notification    `json:"notification"`
	Revision        int64                  `json:"revision"`
	ThroughSequence int64                  `json:"through_sequence"`
}

// Resolutions cover an exact source prefix, with one pending body at most.
// Separate ordered receipt/failure lists preserve old accepted-only bytes.
func resolvedGovernorBuildRequests(ledger GovernorBuildLedger) (int, error) {
	if len(ledger.Requests) > MaxGovernorBuildRequests || len(ledger.Receipts) > len(ledger.Requests) || len(ledger.Failures) > len(ledger.Requests)-len(ledger.Receipts) {
		return 0, fmt.Errorf("invalid source build outcome counts")
	}
	if ledger.OutcomeVersion != "" && ledger.OutcomeVersion != GovernorBuildOutcomeVersion || len(ledger.Failures) > 0 && ledger.OutcomeVersion != GovernorBuildOutcomeVersion {
		return 0, fmt.Errorf("unsupported/unbound source build outcome policy")
	}
	total := len(ledger.Receipts) + len(ledger.Failures)
	seen := make([]bool, total)
	mark := func(index int, previous *int) error {
		if index < 0 || index >= total || index <= *previous || seen[index] {
			return fmt.Errorf("duplicate/gapped/out-of-order source build resolution")
		}
		seen[index] = true
		*previous = index
		return nil
	}
	previous := -1
	for _, receipt := range ledger.Receipts {
		if err := mark(receipt.RequestIndex, &previous); err != nil {
			return 0, err
		}
	}
	previous = -1
	for _, failure := range ledger.Failures {
		if err := mark(failure.RequestIndex, &previous); err != nil {
			return 0, err
		}
	}
	for _, present := range seen {
		if !present {
			return 0, fmt.Errorf("unresolved source build prefix hole")
		}
	}
	return total, nil
}
func validGovernorRejectionNotification(request GovernorBuildRequest, player string, notice engine.Notification) bool {
	const prefix = "order-rejected:"
	if !strings.HasPrefix(notice.ID, prefix) || len(notice.ID) != len(prefix)+64 || strings.ToLower(notice.ID) != notice.ID {
		return false
	}
	if _, err := hex.DecodeString(notice.ID[len(prefix):]); err != nil {
		return false
	}
	return notice.PlayerID == player && notice.Kind == "order.rejected" && notice.CommandID == request.CommandID && notice.Turn >= request.Turn && notice.CityID == "" && notice.TileID == "" && notice.ContentID == "" && notice.UnitID == "" && notice.RewardKind == "" && notice.Amount == 0
}
func validateGovernorBuildFailures(ctx context.Context, input ControllerInput, ledger GovernorBuildLedger) error {
	for _, failure := range ledger.Failures {
		if err := ctx.Err(); err != nil {
			return err
		}
		if failure.RequestIndex < 0 || failure.RequestIndex >= len(ledger.Requests) {
			return fmt.Errorf("source failure references no request")
		}
		request := ledger.Requests[failure.RequestIndex]
		if !validGovernorRejectionNotification(request, ledger.Identity.PlayerID, failure.Notification) || failure.Notification.Turn > input.Projection.Turn || failure.Revision <= request.Revision || failure.Revision > input.Projection.Revision || failure.ThroughSequence <= ledger.Baseline.Sequence || failure.ThroughSequence > ledger.Cursor.Sequence {
			return fmt.Errorf("foreign/rewound/unconsumed source build failure")
		}
		if failure.HistoryEntry != nil {
			if ledger.RejectionHistory == nil || !matchesGovernorRejection(request, *failure.HistoryEntry) || failure.HistoryEntry.Observation.Notification != failure.Notification || failure.HistoryEntry.Sequence <= ledger.Baseline.Sequence || failure.HistoryEntry.Sequence > failure.ThroughSequence || failure.HistoryEntry.Revision > failure.Revision || compareRejectionCursor(RejectionHistoryCursor{Sequence: failure.HistoryEntry.Sequence, ActorOrdinal: failure.HistoryEntry.Observation.Ordinal}, ledger.RejectionHistory.Cursor) > 0 {
				return fmt.Errorf("unbound/rebound durable source rejection proof")
			}
			if err := validateGovernorRejectionFact(input, *failure.HistoryEntry); err != nil {
				return err
			}
		}
		if failure.RequestIndex+1 < len(ledger.Requests) && ledger.Requests[failure.RequestIndex+1].Revision < failure.Revision {
			return fmt.Errorf("next source request predates actual rejected body")
		}
	}
	return nil
}

// RejectGovernorBuildRequest recognizes only an actual matching owner result
// after production history is drained THROUGH this same observation snapshot.
// Missing/evicted results stay unknown; they are never treated as failure.
func RejectGovernorBuildRequest(ctx context.Context, input ControllerInput, ledger GovernorBuildLedger) (GovernorBuildLedger, bool, error) {
	if err := validateGovernorBuildLedger(ctx, input, ledger); err != nil {
		return GovernorBuildLedger{}, false, err
	}
	if ledger.OutcomeVersion != GovernorBuildOutcomeVersion {
		return GovernorBuildLedger{}, false, fmt.Errorf("legacy build invocation has no rejection outcome policy")
	}
	next, err := cloneGovernorBuildLedger(ledger)
	if err != nil {
		return GovernorBuildLedger{}, false, err
	}
	resolved, err := resolvedGovernorBuildRequests(ledger)
	if err != nil {
		return GovernorBuildLedger{}, false, err
	}
	if len(input.Projection.Notifications) > engine.NotificationWindow {
		return GovernorBuildLedger{}, false, fmt.Errorf("owner build result window exceeds bound")
	}
	accepted := make(map[string]bool, len(ledger.Receipts))
	for _, receipt := range ledger.Receipts {
		accepted[ledger.Requests[receipt.RequestIndex].CommandID] = true
	}
	for _, notice := range input.Projection.Notifications {
		if err := ctx.Err(); err != nil {
			return GovernorBuildLedger{}, false, err
		}
		if notice.Kind == "order.rejected" && accepted[notice.CommandID] {
			return GovernorBuildLedger{}, false, fmt.Errorf("source request has contradictory accepted/rejected authority")
		}
	}
	if resolved == len(ledger.Requests) {
		return next, true, nil
	}
	if ledger.Draining || ledger.Cursor != (ProductionHistoryCursor{Sequence: input.EventSequence, ActorOrdinal: -1}) {
		return next, false, nil
	}
	request := ledger.Requests[resolved]
	var observed *engine.Notification
	for _, notice := range input.Projection.Notifications {
		if err := ctx.Err(); err != nil {
			return GovernorBuildLedger{}, false, err
		}
		if notice.CommandID != request.CommandID {
			continue
		}
		if !validGovernorRejectionNotification(request, ledger.Identity.PlayerID, notice) || notice.Turn > input.Projection.Turn || input.Projection.Revision <= request.Revision {
			return GovernorBuildLedger{}, false, fmt.Errorf("invalid/foreign source request rejection observation")
		}
		if observed != nil && *observed != notice {
			return GovernorBuildLedger{}, false, fmt.Errorf("conflicting native build rejection observations")
		}
		copy := notice
		observed = &copy
	}
	if observed == nil {
		return next, false, nil
	}
	next.Failures = append(next.Failures, GovernorBuildFailure{RequestIndex: resolved, Notification: *observed, Revision: input.Projection.Revision, ThroughSequence: input.EventSequence})
	if err := validateGovernorBuildLedger(ctx, input, next); err != nil {
		return GovernorBuildLedger{}, false, err
	}
	return next, true, nil
}
