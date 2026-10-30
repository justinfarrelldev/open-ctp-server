package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

const GovernorRejectionHistoryVersion = "ctp2-source-build-rejection-history-v1"

type GovernorRejectionHistory struct {
	Schema          string                 `json:"schema"`
	Baseline        RejectionHistoryCursor `json:"baseline"`
	Cursor          RejectionHistoryCursor `json:"cursor"`
	ThroughSequence int64                  `json:"through_sequence"`
	Draining        bool                   `json:"draining"`
	LastRevision    int64                  `json:"last_revision"`
	LastTurn        int                    `json:"last_turn"`
	LastPage        *RejectionHistoryPage  `json:"last_page,omitempty"`
}

// Enable is an explicit NEW-invocation policy choice, before its first city
// visit/request. It cannot retrofit a saved notification-only invocation.
func EnableGovernorBuildRejectionHistory(ctx context.Context, input ControllerInput, ledger GovernorBuildLedger) (GovernorBuildLedger, error) {
	if err := validateGovernorBuildLedger(ctx, input, ledger); err != nil {
		return GovernorBuildLedger{}, err
	}
	if ledger.RejectionHistory != nil || ledger.OutcomeVersion != GovernorBuildOutcomeVersion || ledger.CreatedRevision != input.Projection.Revision || ledger.CreatedTurn != input.Projection.Turn || ledger.Baseline.Sequence != input.EventSequence || ledger.Cursor != ledger.Baseline || ledger.LastPage != nil || len(ledger.Requests) != 0 || len(ledger.Failures) != 0 || len(ledger.Receipts) != 0 || ledger.CityPass != nil && len(ledger.CityPass.Visits) != 0 {
		return GovernorBuildLedger{}, fmt.Errorf("source rejection history requires a pristine new invocation")
	}
	// A standalone draft must also not be used to rebind an existing saved phase.
	saved, err := GovernorBuildLedgerFromWork(ctx, input)
	if err != nil {
		return GovernorBuildLedger{}, err
	}
	if saved != nil {
		return GovernorBuildLedger{}, fmt.Errorf("saved source outcome policy cannot migrate")
	}
	next, err := cloneGovernorBuildLedger(ledger)
	if err != nil {
		return next, err
	}
	baseline := RejectionHistoryCursor{Sequence: input.EventSequence, ActorOrdinal: -1}
	next.RejectionHistory = &GovernorRejectionHistory{Schema: GovernorRejectionHistoryVersion, Baseline: baseline, Cursor: baseline, ThroughSequence: input.EventSequence, LastRevision: input.Projection.Revision, LastTurn: input.Projection.Turn}
	return next, validateGovernorBuildLedger(ctx, input, next)
}
func governorRejectionsCurrent(input ControllerInput, ledger GovernorBuildLedger) bool {
	h := ledger.RejectionHistory
	return h == nil || !h.Draining && h.Cursor == (RejectionHistoryCursor{Sequence: input.EventSequence, ActorOrdinal: -1})
}

func compareRejectionCursor(a, b RejectionHistoryCursor) int {
	// Only the coordinate comparison is shared; no public family cursor crosses
	// a reader or replay boundary in this conversion.
	return compareProductionCursor(ProductionHistoryCursor{Sequence: a.Sequence, ActorOrdinal: a.ActorOrdinal}, ProductionHistoryCursor{Sequence: b.Sequence, ActorOrdinal: b.ActorOrdinal})
}
func validRejectionCursor(c RejectionHistoryCursor) bool {
	return c.Sequence >= 0 && c.ActorOrdinal >= -1 && int64(c.ActorOrdinal) <= math.MaxInt32 && (c.Sequence != 0 || c.ActorOrdinal == -1)
}
func cloneRejectionPage(page RejectionHistoryPage) (RejectionHistoryPage, error) {
	raw, err := json.Marshal(page)
	if err != nil {
		return RejectionHistoryPage{}, err
	}
	var copy RejectionHistoryPage
	err = json.Unmarshal(raw, &copy)
	return copy, err
}
func validateGovernorRejectionHistory(input ControllerInput, ledger GovernorBuildLedger) error {
	h := ledger.RejectionHistory
	if h == nil {
		return nil
	}
	baseline := RejectionHistoryCursor{Sequence: ledger.Baseline.Sequence, ActorOrdinal: -1}
	if ledger.OutcomeVersion != GovernorBuildOutcomeVersion || h.Schema != GovernorRejectionHistoryVersion || h.Baseline != baseline || !validRejectionCursor(h.Cursor) || compareRejectionCursor(h.Cursor, h.Baseline) < 0 || h.ThroughSequence < h.Cursor.Sequence || h.ThroughSequence > input.EventSequence || h.Draining == (h.Cursor.Sequence == h.ThroughSequence && h.Cursor.ActorOrdinal == -1) || h.LastRevision < ledger.CreatedRevision || h.LastRevision > input.Projection.Revision || h.LastTurn < ledger.CreatedTurn || h.LastTurn > input.Projection.Turn {
		return fmt.Errorf("invalid/rebound source rejection history")
	}
	if h.LastPage == nil {
		if h.Cursor != h.Baseline || h.Draining {
			return fmt.Errorf("source rejection progress lacks page")
		}
		return nil
	}
	p := h.LastPage
	if p.Schema != RejectionHistoryPageVersion || p.GameID != ledger.Identity.GameID || p.PlayerID != ledger.Identity.PlayerID || p.RulesHash != ledger.Identity.RulesHash || p.CatalogHash != ledger.Identity.AIHash || p.Next != h.Cursor || p.ThroughSequence != h.ThroughSequence || p.Complete == h.Draining || len(p.Rejections) > MaxCityHistoryPageEntries {
		return fmt.Errorf("source rejection last page rebound")
	}
	return nil
}
func validateGovernorRejectionFact(input ControllerInput, entry RejectionHistoryEntry) error {
	if entry.Sequence < 1 || entry.Sequence > input.EventSequence || entry.Revision < 1 || entry.Revision > input.Projection.Revision || !ownObservationID(entry.Observation.Notification.CommandID) {
		return fmt.Errorf("invalid source rejection parent/reference")
	}
	return engine.ValidateAIRejectionObservation(entry.Observation, input.Projection.ViewerPlayerID, input.Projection.Turn)
}
func matchesGovernorRejection(request GovernorBuildRequest, entry RejectionHistoryEntry) bool {
	kind := engine.CommandQueueProduction
	if request.Operation == "edit" {
		kind = engine.CommandEditProduction
	}
	return entry.Observation.CommandType == kind && entry.Revision > request.Revision && validGovernorRejectionNotification(request, entry.Observation.PlayerID, entry.Observation.Notification)
}

func ReadGovernorBuildRejections(ctx context.Context, input ControllerInput, ledger GovernorBuildLedger, source RejectionHistorySource, limit int) (GovernorBuildLedger, error) {
	if err := validateGovernorBuildLedger(ctx, input, ledger); err != nil {
		return GovernorBuildLedger{}, err
	}
	if ledger.RejectionHistory == nil || source == nil || limit < 1 || limit > MaxCityHistoryPageEntries {
		return GovernorBuildLedger{}, fmt.Errorf("source rejection needs explicit policy/bounded actor reader")
	}
	h := ledger.RejectionHistory
	through := input.EventSequence
	if h.Draining {
		through = h.ThroughSequence
	}
	page, err := source.RejectionObservationHistory(ctx, input.GameID, ledger.Identity.PlayerID, through, h.Cursor, limit)
	if err != nil {
		return GovernorBuildLedger{}, err
	}
	if page.ThroughSequence != through || len(page.Rejections) > limit {
		return GovernorBuildLedger{}, fmt.Errorf("rejection source changed requested bound/frontier")
	}
	return ReplayGovernorBuildRejections(ctx, input, ledger, page)
}

func ReplayGovernorBuildRejections(ctx context.Context, input ControllerInput, ledger GovernorBuildLedger, page RejectionHistoryPage) (GovernorBuildLedger, error) {
	if err := validateGovernorBuildLedger(ctx, input, ledger); err != nil {
		return GovernorBuildLedger{}, err
	}
	h := ledger.RejectionHistory
	if h == nil || ledger.Draining || ledger.Cursor != (ProductionHistoryCursor{Sequence: input.EventSequence, ActorOrdinal: -1}) {
		return GovernorBuildLedger{}, fmt.Errorf("source rejection requires explicit history policy/current accepted drain")
	}
	if page.Schema != RejectionHistoryPageVersion || page.GameID != input.GameID || page.PlayerID != ledger.Identity.PlayerID || page.RulesHash != input.RulesHash || page.CatalogHash != input.CatalogHash || page.From != h.Cursor || !validRejectionCursor(page.Next) || page.ThroughSequence < page.From.Sequence || page.ThroughSequence > input.EventSequence || page.Next.Sequence > page.ThroughSequence || len(page.Rejections) > MaxCityHistoryPageEntries || h.Draining && page.ThroughSequence != h.ThroughSequence {
		return GovernorBuildLedger{}, fmt.Errorf("foreign/unbound/changed rejection frontier")
	}
	complete := page.Next.Sequence == page.ThroughSequence && page.Next.ActorOrdinal == -1
	progress := compareRejectionCursor(page.Next, page.From)
	if page.From.ActorOrdinal >= 0 && (len(page.Rejections) == 0 || page.Rejections[0].Sequence != page.From.Sequence) {
		return GovernorBuildLedger{}, fmt.Errorf("%w: known rejected-body parent remainder missing", ErrRejectionHistoryGap)
	}
	if page.Complete != complete || progress < 0 || !page.Complete && progress == 0 || len(page.Rejections) == 0 && page.Next.ActorOrdinal >= 0 {
		return GovernorBuildLedger{}, fmt.Errorf("inconsistent/gapped rejection continuation")
	}
	next, err := cloneGovernorBuildLedger(ledger)
	if err != nil {
		return next, err
	}
	if progress == 0 && page.Complete && len(page.Rejections) == 0 {
		return next, nil
	}
	byCommand := make(map[string]int, len(ledger.Requests))
	for n, request := range ledger.Requests {
		byCommand[request.CommandID] = n
	}
	cursor := page.From
	revision, turn := h.LastRevision, h.LastTurn
	for _, entry := range page.Rejections {
		if err := ctx.Err(); err != nil {
			return GovernorBuildLedger{}, err
		}
		if err := validateGovernorRejectionFact(input, entry); err != nil {
			return GovernorBuildLedger{}, err
		}
		f := entry.Observation
		c := RejectionHistoryCursor{Sequence: entry.Sequence, ActorOrdinal: f.Ordinal}
		if compareRejectionCursor(c, cursor) <= 0 || entry.Sequence > page.Next.Sequence || entry.Revision < revision || f.Notification.Turn < turn {
			return GovernorBuildLedger{}, fmt.Errorf("unordered/rewound source rejection")
		}
		if entry.Sequence == cursor.Sequence {
			if cursor.ActorOrdinal < 0 || f.Ordinal != cursor.ActorOrdinal+1 || entry.Revision != revision {
				return GovernorBuildLedger{}, fmt.Errorf("source rejection partial-parent discontinuity")
			}
		} else if f.Ordinal != 0 {
			return GovernorBuildLedger{}, fmt.Errorf("source rejection parent did not start at actor ordinal0")
		}
		if index, tracked := byCommand[f.Notification.CommandID]; tracked {
			if !matchesGovernorRejection(next.Requests[index], entry) {
				return GovernorBuildLedger{}, fmt.Errorf("substituted source rejected build")
			}
			resolved, err := resolvedGovernorBuildRequests(next)
			if err != nil {
				return GovernorBuildLedger{}, err
			}
			if index == resolved {
				copy := entry
				next.Failures = append(next.Failures, GovernorBuildFailure{RequestIndex: index, Notification: f.Notification, Revision: entry.Revision, ThroughSequence: page.ThroughSequence, HistoryEntry: &copy})
			} else {
				found := false
				for n := range next.Failures {
					failure := &next.Failures[n]
					if failure.RequestIndex != index {
						continue
					}
					if failure.HistoryEntry != nil || failure.Notification != f.Notification {
						return GovernorBuildLedger{}, fmt.Errorf("duplicate/conflicting source rejection proof")
					}
					copy := entry
					failure.HistoryEntry = &copy
					found = true
					break
				}
				if !found {
					return GovernorBuildLedger{}, fmt.Errorf("source request has contradictory accepted/rejected history")
				}
			}
		}
		cursor = c
		revision = entry.Revision
		turn = f.Notification.Turn
	}
	if len(page.Rejections) > 0 && (compareRejectionCursor(page.Next, cursor) < 0 || page.Next.ActorOrdinal >= 0 && page.Next != cursor) {
		return GovernorBuildLedger{}, fmt.Errorf("source rejection cursor differs from fact prefix")
	}
	owned, err := cloneRejectionPage(page)
	if err != nil {
		return GovernorBuildLedger{}, err
	}
	nh := next.RejectionHistory
	nh.Cursor = page.Next
	nh.ThroughSequence = page.ThroughSequence
	nh.Draining = !page.Complete
	nh.LastRevision = revision
	nh.LastTurn = turn
	nh.LastPage = &owned
	return next, validateGovernorBuildLedger(ctx, input, next)
}
