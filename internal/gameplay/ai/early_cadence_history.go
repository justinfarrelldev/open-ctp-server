package ai

import (
	"context"
	"fmt"
	"math"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

const MaxEarlyCadenceRecoveryPages = 32

// EarlyCadenceOutcomeFromHistory consumes an actual owner-body journal fact,
// never a current snapshot or synthesized Result. The source authorizes history;
// this adapter binds BOTH normalized payloads to the immutable pending request.
func EarlyCadenceOutcomeFromHistory(ctx context.Context, input ControllerInput, entry OrdinaryBodyHistoryEntry) (EarlyCadenceOutcome, error) {
	var zero EarlyCadenceOutcome
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return zero, err
	}
	memory, err := StrategicCheckpointFromWork(ctx, input)
	if err != nil {
		return zero, err
	}
	if memory == nil || memory.Pending == nil {
		return zero, fmt.Errorf("no saved early body request")
	}
	if err := validateEarlyCadenceHistoryEntry(input, *memory.Pending, entry); err != nil {
		return zero, err
	}
	fact := entry.Observation
	if fact.CommandID != memory.Pending.CommandID || fact.CommandType != memory.Pending.Command.Type || !sameEarlyCadencePayload(fact.CommandPayload, memory.Pending.Command.Payload) || !sameEarlyCadencePayload(fact.BodyPayload, memory.Pending.Command.Payload) {
		return zero, fmt.Errorf("historical body does not match saved early request")
	}
	payload, err := canonicalEarlyCadencePayload(fact.BodyPayload)
	if err != nil {
		return zero, err
	}
	outcome := EarlyCadenceOutcome{Schema: EarlyCadenceOutcomeVersion, Identity: input.Identity(), CommandID: fact.CommandID, CommandType: fact.CommandType, Revision: entry.Revision, Sequence: entry.Sequence, Turn: fact.Turn, Body: &EarlyCadenceBodyProof{EventType: fact.EventType, Payload: payload}}
	return outcome, validateEarlyCadenceOutcome(input, *memory.Pending, outcome)
}
func validateEarlyCadenceHistoryEntry(input ControllerInput, pending EarlyCadencePending, entry OrdinaryBodyHistoryEntry) error {
	f := entry.Observation
	if entry.Sequence <= pending.Sequence || entry.Sequence > input.EventSequence || entry.Revision <= pending.Revision || entry.Revision > input.Projection.Revision || f.PlayerID != input.Projection.ViewerPlayerID || !ownObservationID(f.CommandID) || f.Ordinal < 0 || int64(f.Ordinal) > math.MaxInt32 || f.Turn < pending.Turn || f.Turn > input.Projection.Turn || len(f.CommandPayload) > 64<<10 || len(f.BodyPayload) > 64<<10 || engine.OrdinaryBodyEventType(f.CommandType) == "" || f.EventType != engine.OrdinaryBodyEventType(f.CommandType) {
		return fmt.Errorf("foreign/future/unsupported ordinary body history fact")
	}
	request, err := canonicalEarlyCadencePayload(f.CommandPayload)
	if err != nil {
		return err
	}
	body, err := canonicalEarlyCadencePayload(f.BodyPayload)
	if err != nil {
		return err
	}
	if !sameEarlyCadencePayload(request, body) {
		return fmt.Errorf("ordinary body request/result substitution")
	}
	return nil
}

// Pure, owned planning continuation for fair bounded read quanta. It is NOT
// independently persisted authority. Restart may re-read from the saved pending
// boundary; arbitrarily long finite histories progress by retaining this value.
// Private fields prevent callers from forging a drained cursor/result directly.
type EarlyCadenceBodyRecovery struct {
	identity     ControllerIdentity
	pending      EarlyCadencePending
	revision     int64
	turn         int
	through      int64
	cursor       OrdinaryBodyHistoryCursor
	lastRevision int64
	lastTurn     int
	found        *EarlyCadenceOutcome
	complete     bool
}

func (r EarlyCadenceBodyRecovery) Complete() bool                    { return r.complete }
func (r EarlyCadenceBodyRecovery) Cursor() OrdinaryBodyHistoryCursor { return r.cursor }
func (r EarlyCadenceBodyRecovery) ThroughSequence() int64            { return r.through }

// Outcome is available ONLY after the full fixed frontier drains, so a later
// duplicate/contradictory body cannot be ignored merely because a match was early.
func (r EarlyCadenceBodyRecovery) Outcome() *EarlyCadenceOutcome {
	if !r.complete || r.found == nil {
		return nil
	}
	owned, err := cloneEarlyCadence(r.found)
	if err != nil {
		return nil
	}
	return owned
}
func BeginEarlyCadenceBodyRecovery(ctx context.Context, input ControllerInput) (*EarlyCadenceBodyRecovery, error) {
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return nil, err
	}
	memory, err := StrategicCheckpointFromWork(ctx, input)
	if err != nil || memory == nil || memory.Pending == nil {
		return nil, err
	}
	pending, err := cloneEarlyCadence(*memory.Pending)
	if err != nil {
		return nil, err
	}
	recovery := &EarlyCadenceBodyRecovery{identity: input.Identity(), pending: pending, revision: input.Projection.Revision, turn: input.Projection.Turn, through: input.EventSequence, cursor: OrdinaryBodyHistoryCursor{Sequence: pending.Sequence, ActorOrdinal: -1}, lastRevision: pending.Revision, lastTurn: pending.Turn}
	return recovery, validateEarlyCadenceBodyRecovery(ctx, input, *recovery)
}
func earlyCadenceBodyCursorCompare(a, b OrdinaryBodyHistoryCursor) int {
	return compareProductionCursor(ProductionHistoryCursor{Sequence: a.Sequence, ActorOrdinal: a.ActorOrdinal}, ProductionHistoryCursor{Sequence: b.Sequence, ActorOrdinal: b.ActorOrdinal})
}
func validEarlyCadenceBodyCursor(cursor OrdinaryBodyHistoryCursor) bool {
	return cursor.Sequence >= 0 && cursor.ActorOrdinal >= -1 && int64(cursor.ActorOrdinal) <= math.MaxInt32 && (cursor.Sequence != 0 || cursor.ActorOrdinal == -1)
}
func validateEarlyCadenceBodyRecovery(ctx context.Context, input ControllerInput, r EarlyCadenceBodyRecovery) error {
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return err
	}
	memory, err := StrategicCheckpointFromWork(ctx, input)
	if err != nil {
		return err
	}
	if memory == nil || memory.Pending == nil || !reflect.DeepEqual(*memory.Pending, r.pending) || r.identity != input.Identity() || r.revision != input.Projection.Revision || r.turn != input.Projection.Turn || r.through != input.EventSequence || !validEarlyCadenceBodyCursor(r.cursor) || earlyCadenceBodyCursorCompare(r.cursor, OrdinaryBodyHistoryCursor{Sequence: r.pending.Sequence, ActorOrdinal: -1}) < 0 || r.cursor.Sequence > r.through || r.lastRevision < r.pending.Revision || r.lastRevision > r.revision || r.lastTurn < r.pending.Turn || r.lastTurn > r.turn || r.complete != (r.cursor.Sequence == r.through && r.cursor.ActorOrdinal == -1) {
		return fmt.Errorf("stale/rebound/malformed early body recovery continuation")
	}
	if r.found != nil {
		if err := validateEarlyCadenceOutcome(input, r.pending, *r.found); err != nil {
			return err
		}
		if r.found.Body == nil || r.found.Sequence > r.cursor.Sequence || r.found.Revision > r.lastRevision || r.found.Turn > r.lastTurn {
			return fmt.Errorf("early recovery proof postdates scanned history")
		}
	}
	return nil
}

// ReadEarlyCadenceBodyRecovery performs at most pageBudget source calls, each
// bounded to limit facts. Every call uses the ORIGINAL fixed frontier. Preserve
// an incomplete returned continuation across fair quanta, never falsely mark it
// absent/failed or issue a bookkeeping pass. A completed nil Outcome is UNKNOWN.
func ReadEarlyCadenceBodyRecovery(ctx context.Context, input ControllerInput, recovery EarlyCadenceBodyRecovery, source OrdinaryBodyHistorySource, limit, pageBudget int) (EarlyCadenceBodyRecovery, error) {
	var zero EarlyCadenceBodyRecovery
	if err := validateEarlyCadenceBodyRecovery(ctx, input, recovery); err != nil {
		return zero, err
	}
	if source == nil || limit < 1 || limit > MaxEarlyCadenceOutcomes || pageBudget < 1 || pageBudget > MaxEarlyCadenceRecoveryPages {
		return zero, fmt.Errorf("invalid early body source/read bounds")
	}
	owned := recovery
	var err error
	owned.pending, err = cloneEarlyCadence(recovery.pending)
	if err != nil {
		return zero, err
	}
	owned.found, err = cloneEarlyCadence(recovery.found)
	if err != nil {
		return zero, err
	}
	for n := 0; n < pageBudget && !owned.complete; n++ {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		page, err := source.OrdinaryBodyObservationHistory(ctx, input.GameID, input.Projection.ViewerPlayerID, owned.through, owned.cursor, limit)
		if err != nil {
			return zero, err
		}
		if err := replayEarlyCadenceBodyPage(ctx, input, &owned, page, limit); err != nil {
			return zero, err
		}
	}
	if err := validateEarlyCadenceBodyRecovery(ctx, input, owned); err != nil {
		return zero, err
	}
	return owned, nil
}
func replayEarlyCadenceBodyPage(ctx context.Context, input ControllerInput, r *EarlyCadenceBodyRecovery, page OrdinaryBodyHistoryPage, limit int) error {
	complete := page.Next.Sequence == r.through && page.Next.ActorOrdinal == -1
	if page.Schema != OrdinaryBodyHistoryPageVersion || page.GameID != input.GameID || page.PlayerID != input.Projection.ViewerPlayerID || page.RulesHash != input.RulesHash || page.CatalogHash != input.CatalogHash || page.From != r.cursor || page.ThroughSequence != r.through || !validEarlyCadenceBodyCursor(page.Next) || page.Next.Sequence > r.through || len(page.Bodies) > limit || page.Complete != complete || earlyCadenceBodyCursorCompare(page.Next, page.From) <= 0 {
		return fmt.Errorf("foreign/stale/nonprogressing early body page")
	}
	if page.From.ActorOrdinal >= 0 && (len(page.Bodies) == 0 || page.Bodies[0].Sequence != page.From.Sequence || page.Bodies[0].Observation.Ordinal != page.From.ActorOrdinal+1) {
		return fmt.Errorf("%w: known body parent remainder missing", ErrOrdinaryBodyHistoryGap)
	}
	cursor := page.From
	for _, entry := range page.Bodies {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := validateEarlyCadenceHistoryEntry(input, r.pending, entry); err != nil {
			return err
		}
		next := OrdinaryBodyHistoryCursor{Sequence: entry.Sequence, ActorOrdinal: entry.Observation.Ordinal}
		if earlyCadenceBodyCursorCompare(next, cursor) <= 0 || entry.Sequence > page.Next.Sequence || entry.Revision < r.lastRevision || entry.Observation.Turn < r.lastTurn || (entry.Sequence == cursor.Sequence && (entry.Observation.Ordinal != cursor.ActorOrdinal+1 || entry.Revision != r.lastRevision)) || (entry.Sequence != cursor.Sequence && entry.Observation.Ordinal != 0) {
			return fmt.Errorf("early body page lost actor order/clock continuity")
		}
		if entry.Observation.CommandID == r.pending.CommandID {
			if r.found != nil {
				return fmt.Errorf("duplicate/contradictory actual early body")
			}
			outcome, err := EarlyCadenceOutcomeFromHistory(ctx, input, entry)
			if err != nil {
				return err
			}
			r.found = &outcome
		}
		cursor = next
		r.lastRevision = entry.Revision
		r.lastTurn = entry.Observation.Turn
	}
	if earlyCadenceBodyCursorCompare(page.Next, cursor) < 0 || (page.Next.ActorOrdinal >= 0 && (len(page.Bodies) == 0 || page.Next != cursor)) {
		return fmt.Errorf("early body page endpoint lost scanned prefix")
	}
	r.cursor = page.Next
	r.complete = page.Complete
	return nil
}
