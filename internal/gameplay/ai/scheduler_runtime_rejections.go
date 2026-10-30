package ai

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

const SchedulerFoundingRejectionVersion = "ctp2-land-settle-body-rejection-v1"

type SchedulerFoundingRejections struct {
	Version         string                 `json:"version"`
	Baseline        int64                  `json:"baseline"`
	Cursor          RejectionHistoryCursor `json:"cursor"`
	ThroughSequence int64                  `json:"through_sequence"`
	Draining        bool                   `json:"draining"`
	LastRevision    int64                  `json:"last_revision"`
	LastTurn        int                    `json:"last_turn"`
	LastPage        *RejectionHistoryPage  `json:"last_page,omitempty"`
	Failure         *RejectionHistoryEntry `json:"failure,omitempty"`
}

func validateSchedulerFoundingRejections(in ControllerInput, b SchedulerTaskBody) error {
	h := b.Rejections
	if h == nil || h.Version != SchedulerFoundingRejectionVersion || h.Baseline != b.IssuedSequence || !validRejectionCursor(h.Cursor) || h.Cursor.Sequence < h.Baseline || h.ThroughSequence < h.Cursor.Sequence || h.ThroughSequence > in.EventSequence || h.Draining == (h.Cursor == (RejectionHistoryCursor{Sequence: h.ThroughSequence, ActorOrdinal: -1})) || h.LastRevision < b.IssuedRevision || h.LastRevision > in.Projection.Revision || h.LastTurn < 0 || h.LastTurn > in.Projection.Turn {
		return fmt.Errorf("invalid/rebound founding rejection history")
	}
	if h.Failure != nil {
		e := *h.Failure
		f := e.Observation
		if err := engine.ValidateAIRejectionObservation(f, in.Projection.ViewerPlayerID, in.Projection.Turn); err != nil {
			return err
		}
		if f.CommandType != engine.CommandFoundCity || f.Notification.CommandID != b.CommandID || e.Sequence <= b.IssuedSequence || compareRejectionCursor(RejectionHistoryCursor{Sequence: e.Sequence, ActorOrdinal: f.Ordinal}, h.Cursor) > 0 || f.Notification.Turn > h.LastTurn || e.Revision <= b.IssuedRevision || e.Revision > h.LastRevision {
			return fmt.Errorf("substituted founding body failure")
		}
	}
	if h.LastPage != nil {
		p := h.LastPage
		if p.Schema != RejectionHistoryPageVersion || p.GameID != in.GameID || p.PlayerID != in.Projection.ViewerPlayerID || p.RulesHash != in.RulesHash || p.CatalogHash != in.CatalogHash || p.Next != h.Cursor || p.ThroughSequence != h.ThroughSequence || p.Complete == h.Draining || len(p.Rejections) > MaxCityHistoryPageEntries {
			return fmt.Errorf("invalid retained founding rejection page")
		}
	}
	return nil
}
func replaySchedulerFoundingRejections(ctx context.Context, in ControllerInput, r SchedulerRuntime, page RejectionHistoryPage) (SchedulerRuntime, error) {
	if err := validateSchedulerRuntime(ctx, in, nil, r); err != nil {
		return SchedulerRuntime{}, err
	}
	if r.Body == nil || r.Body.SettlerID == "" {
		return SchedulerRuntime{}, fmt.Errorf("rejection replay lacks immutable founding body")
	}
	b := r.Body
	h := b.Rejections
	if page.Schema != RejectionHistoryPageVersion || page.GameID != in.GameID || page.PlayerID != in.Projection.ViewerPlayerID || page.RulesHash != in.RulesHash || page.CatalogHash != in.CatalogHash || page.From != h.Cursor || !validRejectionCursor(page.Next) || page.ThroughSequence < page.From.Sequence || page.ThroughSequence > in.EventSequence || page.Next.Sequence > page.ThroughSequence || len(page.Rejections) > MaxCityHistoryPageEntries || h.Draining && page.ThroughSequence != h.ThroughSequence {
		return SchedulerRuntime{}, fmt.Errorf("unbound founding rejection history page")
	}
	complete := page.Next == (RejectionHistoryCursor{Sequence: page.ThroughSequence, ActorOrdinal: -1})
	progress := compareRejectionCursor(page.Next, page.From)
	if page.From.ActorOrdinal >= 0 && (len(page.Rejections) == 0 || page.Rejections[0].Sequence != page.From.Sequence) {
		return SchedulerRuntime{}, ErrRejectionHistoryGap
	}
	if page.Complete != complete || progress < 0 || !page.Complete && progress == 0 || len(page.Rejections) == 0 && page.Next.ActorOrdinal >= 0 {
		return SchedulerRuntime{}, fmt.Errorf("inconsistent founding rejection continuation")
	}
	next, err := cloneSchedulerRuntime(r)
	if err != nil {
		return SchedulerRuntime{}, err
	}
	if progress == 0 && page.Complete && len(page.Rejections) == 0 {
		return next, nil
	}
	nh := next.Body.Rejections
	cursor := page.From
	revision, turn := h.LastRevision, h.LastTurn
	for _, entry := range page.Rejections {
		if err := ctx.Err(); err != nil {
			return SchedulerRuntime{}, err
		}
		f := entry.Observation
		c := RejectionHistoryCursor{Sequence: entry.Sequence, ActorOrdinal: f.Ordinal}
		if err := engine.ValidateAIRejectionObservation(f, in.Projection.ViewerPlayerID, in.Projection.Turn); err != nil {
			return SchedulerRuntime{}, err
		}
		if !validRejectionCursor(c) || entry.Sequence < 1 || compareRejectionCursor(c, cursor) <= 0 || entry.Sequence > page.Next.Sequence || entry.Revision < 1 || entry.Revision < revision || entry.Revision > in.Projection.Revision || f.Notification.Turn < turn {
			return SchedulerRuntime{}, fmt.Errorf("unordered founding body rejections")
		}
		if entry.Sequence == cursor.Sequence {
			if cursor.ActorOrdinal < 0 || f.Ordinal != cursor.ActorOrdinal+1 || entry.Revision != revision {
				return SchedulerRuntime{}, fmt.Errorf("founding rejection partial-parent gap")
			}
		} else if f.Ordinal != 0 {
			return SchedulerRuntime{}, fmt.Errorf("founding rejection parent ordinal gap")
		}
		if f.Notification.CommandID == b.CommandID {
			if f.CommandType != engine.CommandFoundCity || nh.Failure != nil || entry.Sequence <= b.IssuedSequence || entry.Revision <= b.IssuedRevision {
				return SchedulerRuntime{}, fmt.Errorf("duplicate/substituted founding body rejection")
			}
			copy := entry
			nh.Failure = &copy
		}
		cursor, revision, turn = c, entry.Revision, f.Notification.Turn
	}
	if len(page.Rejections) > 0 && (compareRejectionCursor(page.Next, cursor) < 0 || page.Next.ActorOrdinal >= 0 && page.Next != cursor) {
		return SchedulerRuntime{}, fmt.Errorf("founding rejection cursor skips fact prefix")
	}
	owned, err := cloneRejectionPage(page)
	if err != nil {
		return SchedulerRuntime{}, err
	}
	nh.Cursor, nh.ThroughSequence, nh.Draining, nh.LastRevision, nh.LastTurn, nh.LastPage = page.Next, page.ThroughSequence, !page.Complete, revision, turn, &owned
	return next, validateSchedulerRuntime(ctx, in, nil, next)
}

// This separate source-page preparer admits NO execution outcome. Native Step
// consumes the exact rejected body only after current histories are drained.
func PrepareSettlementSchedulerRejectionCheckpoint(ctx context.Context, in ControllerInput, p *SettlementRuntimePolicy, page RejectionHistoryPage) (*engine.AIWorkTransition, error) {
	if p == nil {
		return nil, fmt.Errorf("founding rejection requires compiled pinned retained policy")
	}
	previous, err := SettlementSchedulerFromWork(ctx, in, p)
	if err != nil || previous == nil {
		return nil, fmt.Errorf("founding rejection lacks bound runtime: %v", err)
	}
	next, err := replaySchedulerFoundingRejections(ctx, in, *previous, page)
	if err != nil {
		return nil, err
	}
	if reflect.DeepEqual(*previous, next) {
		return nil, nil
	}
	if err := validateSchedulerRuntime(ctx, in, p, next); err != nil {
		return nil, err
	}
	if err := validateSettlementSchedulerExternalResources(ctx, in, next); err != nil {
		return nil, err
	}
	root, err := controllerWorkRoot(ctx, in)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(next)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	return prepareControllerComponentWork(in, root, schedulerRuntimeWorkKey, raw, hex.EncodeToString(sum[:]))
}
func drainSchedulerFoundingRejections(ctx context.Context, batch *ControllerWorkBatch, p *SettlementRuntimePolicy, source CityHistorySource) error {
	for n := 0; n < 4096; n++ {
		in := batch.Input()
		r, err := SettlementSchedulerFromWork(ctx, in, p)
		if err != nil || r == nil || r.Body == nil || r.Body.SettlerID == "" {
			return err
		}
		proved, err := provedSchedulerFounding(ctx, in, *r)
		if err != nil {
			return err
		}
		if proved {
			return nil
		}
		reader, ok := source.(RejectionHistorySource)
		if !ok {
			return nil
		}
		h := r.Body.Rejections
		if !h.Draining && h.Cursor == (RejectionHistoryCursor{Sequence: in.EventSequence, ActorOrdinal: -1}) {
			return nil
		}
		page, err := reader.RejectionObservationHistory(ctx, in.GameID, in.Projection.ViewerPlayerID, in.EventSequence, h.Cursor, MaxCityHistoryPageEntries)
		if err != nil {
			return err
		}
		transition, err := PrepareSettlementSchedulerRejectionCheckpoint(ctx, in, p, page)
		if err != nil {
			return err
		}
		if err := batch.Append(ctx, transition); err != nil {
			return err
		}
	}
	return fmt.Errorf("founding rejection drain exceeds work bound")
}
