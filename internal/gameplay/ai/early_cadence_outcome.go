package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

const MaxEarlyCadenceOutcomes = 32
const EarlyCadenceOutcomeVersion = "ctp2-source-early-body-outcome-v1"

// Body proof is actor-filtered. It carries no canonical state, foreign event
// observations, audit clock or global event ordinal. A queued receipt is NOT a
// body result. Producers must retrieve actual authoritative own body results.
type EarlyCadenceBodyProof struct {
	EventType string          `json:"event_type"`
	Payload   json.RawMessage `json:"payload"`
}
type EarlyCadenceOutcome struct {
	Schema      string                 `json:"schema"`
	Identity    ControllerIdentity     `json:"identity"`
	CommandID   string                 `json:"command_id"`
	CommandType string                 `json:"command_type"`
	Revision    int64                  `json:"revision"`
	Sequence    int64                  `json:"sequence"`
	Turn        int                    `json:"turn"`
	Body        *EarlyCadenceBodyProof `json:"body,omitempty"`
	Rejection   *RejectionHistoryEntry `json:"rejection,omitempty"`
}

func earlyCadenceEventType(command string) string {
	switch command {
	case engine.CommandSetGovernment:
		return engine.EventGovernmentChanged
	case engine.CommandSetPublicWorksRate:
		return engine.EventPublicWorksRateChanged
	case engine.CommandSetScienceRate:
		return engine.EventScienceRateChanged
	case engine.CommandSetResearch:
		return "research.selected"
	case engine.CommandSetReadiness:
		return engine.EventReadinessChanged
	}
	return ""
}
func sameEarlyCadencePayload(a, b json.RawMessage) bool {
	var left, right any
	return json.Unmarshal(a, &left) == nil && json.Unmarshal(b, &right) == nil && reflect.DeepEqual(left, right)
}

// Immediate actual Event+Result adapter. For historical recovery, the shared
// owner-body producer supplies the same closed outcome with its actual body turn
// and bounds; this function intentionally requires the immediate result snapshot.
func EarlyCadenceOutcomeFromBody(ctx context.Context, input ControllerInput, command engine.Command, event engine.Event, result engine.Result) (EarlyCadenceOutcome, error) {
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
	pending := memory.Pending
	if command.SchemaVersion != engine.CommandSchemaV1 || command.ID != pending.CommandID || command.ActorPlayerID != input.Projection.ViewerPlayerID || command.Type != pending.Command.Type || !sameEarlyCadencePayload(command.Payload, pending.Command.Payload) || event.SchemaVersion != engine.EventSchemaV1 || event.ActorPlayerID != command.ActorPlayerID || event.CommandID != command.ID || result.CommandID != command.ID || event.Sequence != result.EventSequence || result.Revision != input.Projection.Revision || result.EventSequence != input.EventSequence || event.Type != earlyCadenceEventType(command.Type) || !sameEarlyCadencePayload(event.Payload, pending.Command.Payload) {
		return zero, fmt.Errorf("not the exact actual ordinary early body Event+Result")
	}
	payload, err := canonicalEarlyCadencePayload(event.Payload)
	if err != nil {
		return zero, err
	}
	outcome := EarlyCadenceOutcome{Schema: EarlyCadenceOutcomeVersion, Identity: input.Identity(), CommandID: command.ID, CommandType: command.Type, Revision: result.Revision, Sequence: result.EventSequence, Turn: input.Projection.Turn, Body: &EarlyCadenceBodyProof{EventType: event.Type, Payload: payload}}
	return outcome, validateEarlyCadenceOutcome(input, *pending, outcome)
}
func EarlyCadenceOutcomeFromRejection(ctx context.Context, input ControllerInput, entry RejectionHistoryEntry) (EarlyCadenceOutcome, error) {
	var zero EarlyCadenceOutcome
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return zero, err
	}
	memory, err := StrategicCheckpointFromWork(ctx, input)
	if err != nil {
		return zero, err
	}
	pending := savedEarlyCadencePending(memory, entry.Observation.Notification.CommandID)
	if pending == nil {
		return zero, fmt.Errorf("no saved early rejected body request")
	}
	owned, err := cloneEarlyCadence(entry)
	if err != nil {
		return zero, err
	}
	out := EarlyCadenceOutcome{Schema: EarlyCadenceOutcomeVersion, Identity: input.Identity(), CommandID: entry.Observation.Notification.CommandID, CommandType: entry.Observation.CommandType, Revision: entry.Revision, Sequence: entry.Sequence, Turn: entry.Observation.Notification.Turn, Rejection: &owned}
	return out, validateEarlyCadenceOutcome(input, *pending, out)
}
func canonicalEarlyCadencePayload(raw json.RawMessage) (json.RawMessage, error) {
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil || value == nil || len(value) != 1 {
		return nil, fmt.Errorf("early scalar body must have exactly one named value")
	}
	return json.Marshal(value)
}
func validateEarlyCadenceOutcome(input ControllerInput, pending EarlyCadencePending, outcome EarlyCadenceOutcome) error {
	if outcome.Schema != EarlyCadenceOutcomeVersion || outcome.Identity != input.Identity() || outcome.CommandID != pending.CommandID || outcome.CommandType != pending.Command.Type || outcome.Revision <= pending.Revision || outcome.Revision > input.Projection.Revision || outcome.Sequence <= pending.Sequence || outcome.Sequence > input.EventSequence || outcome.Turn < pending.Turn || outcome.Turn > input.Projection.Turn || (outcome.Body == nil) == (outcome.Rejection == nil) {
		return fmt.Errorf("foreign/stale/substituted early body outcome")
	}
	if body := outcome.Body; body != nil {
		payload, err := canonicalEarlyCadencePayload(body.Payload)
		if err != nil || !bytes.Equal(payload, body.Payload) || earlyCadenceEventType(pending.Command.Type) == "" || body.EventType != earlyCadenceEventType(pending.Command.Type) || !sameEarlyCadencePayload(body.Payload, pending.Command.Payload) {
			return fmt.Errorf("queued/mismatched early body success proof")
		}
	} else {
		entry := outcome.Rejection
		if entry.Revision != outcome.Revision || entry.Sequence != outcome.Sequence || entry.Observation.CommandType != outcome.CommandType || entry.Observation.Notification.CommandID != outcome.CommandID || entry.Observation.Notification.Turn != outcome.Turn {
			return fmt.Errorf("early rejected body proof substitution")
		}
		if err := engine.ValidateAIRejectionObservation(entry.Observation, input.Projection.ViewerPlayerID, input.Projection.Turn); err != nil {
			return err
		}
	}
	return nil
}

// Bounded exact-token replay. No match means UNKNOWN, never inferred failure or
// success. Duplicate/conflicting proofs reject rather than choosing one by order.
func matchEarlyCadenceOutcome(input ControllerInput, pending EarlyCadencePending, outcomes []EarlyCadenceOutcome) (*EarlyCadenceOutcome, error) {
	if len(outcomes) > MaxEarlyCadenceOutcomes {
		return nil, fmt.Errorf("early outcome page exceeds bound")
	}
	var found *EarlyCadenceOutcome
	for _, out := range outcomes {
		if out.Identity != input.Identity() {
			return nil, fmt.Errorf("foreign early outcome page")
		}
		if out.CommandID != pending.CommandID {
			continue
		}
		if found != nil {
			return nil, fmt.Errorf("duplicate/conflicting early outcome")
		}
		if err := validateEarlyCadenceOutcome(input, pending, out); err != nil {
			return nil, err
		}
		owned, err := cloneEarlyCadence(out)
		if err != nil {
			return nil, err
		}
		found = &owned
	}
	return found, nil
}
