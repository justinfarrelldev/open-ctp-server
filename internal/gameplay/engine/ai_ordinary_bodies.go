package engine

import (
	"encoding/json"
	"fmt"
)

// This metadata journal is not an execution policy, permission or command
// receipt. It proves only an actual successful supported ordinary scalar body.
const AIOrdinaryBodyObservationVersion = "ctp2-ai-own-ordinary-bodies-v1"

type AIOrdinaryBodyObservation struct {
	Ordinal        int             `json:"ordinal"`
	Turn           int             `json:"turn"`
	PlayerID       string          `json:"player_id"`
	CommandID      string          `json:"command_id"`
	CommandType    string          `json:"command_type"`
	EventType      string          `json:"event_type"`
	CommandPayload json.RawMessage `json:"command_payload"`
	BodyPayload    json.RawMessage `json:"body_payload"`
}

// InitializeAIOrdinaryBodyHistory is an explicit genuine new-game boundary.
// Old work/saves cannot acquire a fabricated complete history baseline.
func InitializeAIOrdinaryBodyHistory(state State) (State, error) {
	if err := ValidateState(state); err != nil {
		return State{}, err
	}
	if state.AIControl == nil || state.AIControl.OrdinaryBodyHistoryVersion != "" || state.Revision != 0 || state.EventSequence != 0 || state.Phase.Turn != 1 || len(state.Cities) != 0 || len(state.AIControl.Players) != 0 || state.AIObservationTrace != nil {
		return State{}, fmt.Errorf("ordinary body history requires an explicit fresh controller baseline")
	}
	candidate, err := canonicalClone(state)
	if err != nil {
		return State{}, err
	}
	candidate.AIControl.OrdinaryBodyHistoryVersion = AIOrdinaryBodyObservationVersion
	return candidate, nil
}

// OrdinaryBodyEventType is a closed supported family, not generic event-name
// inference. Expanding it requires source review and real body acceptance tests.
func OrdinaryBodyEventType(commandType string) string {
	switch commandType {
	case CommandSetGovernment:
		return EventGovernmentChanged
	case CommandSetPublicWorksRate:
		return EventPublicWorksRateChanged
	case CommandSetScienceRate:
		return EventScienceRateChanged
	case CommandSetResearch:
		return "research.selected"
	case CommandSetReadiness:
		return EventReadinessChanged
	default:
		return ""
	}
}

func cloneAIOrdinaryBodies(input []AIOrdinaryBodyObservation) []AIOrdinaryBodyObservation {
	if input == nil {
		return nil
	}
	output := append([]AIOrdinaryBodyObservation{}, input...)
	for n := range output {
		output[n].CommandPayload = append(json.RawMessage(nil), input[n].CommandPayload...)
		output[n].BodyPayload = append(json.RawMessage(nil), input[n].BodyPayload...)
	}
	return output
}

func recordAIOrdinaryBody(state *State, command Command, eventType string, payload json.RawMessage) {
	if !observesAIOwner(state, command.ActorPlayerID) || state.AIControl.OrdinaryBodyHistoryVersion != AIOrdinaryBodyObservationVersion || OrdinaryBodyEventType(command.Type) == "" || OrdinaryBodyEventType(command.Type) != eventType {
		return
	}
	if state.AIObservationTrace == nil {
		state.AIObservationTrace = &aiObservationTrace{}
	}
	trace := state.AIObservationTrace
	// These five shared body functions encode the actual typed request after
	// validation. Retain that bounded semantic payload, not ignored caller fields
	// or command-coupled work, which must never enter observer result history.
	normalized := canonicalPayload(payload)
	trace.ordinaryBodies = append(trace.ordinaryBodies, AIOrdinaryBodyObservation{Ordinal: len(trace.ordinaryBodies), Turn: state.Phase.Turn, PlayerID: command.ActorPlayerID, CommandID: command.ID, CommandType: command.Type, EventType: eventType, CommandPayload: append(json.RawMessage(nil), normalized...), BodyPayload: append(json.RawMessage(nil), normalized...)})
}
