package engine

import (
	"encoding/json"
	"fmt"
)

// Separate fresh-profile nested evidence: the older scalar rejected-payload
// version/table is not silently broadened to accept physical request families.
type AIPhysicalRejectedRequest struct {
	Version string          `json:"version"`
	Payload json.RawMessage `json:"payload"`
}

func validateAIPhysicalRejectedRequest(kind string, proof *AIPhysicalRejectedRequest) error {
	if proof == nil {
		return nil
	}
	if proof.Version != AIPhysicalBodyObservationVersion {
		return fmt.Errorf("unsupported physical rejected request version")
	}
	normalized, _, err := NormalizePhysicalCommandRequest(kind, proof.Payload)
	if err != nil || !physicalJSONEqual(normalized, proof.Payload) {
		return fmt.Errorf("invalid/noncanonical physical rejected request")
	}
	return nil
}
func recordAIPhysicalRejectedPayload(state *State, command Command, fact *AIRejectionObservation) {
	if !observesAIOwner(state, command.ActorPlayerID) || state.AIControl.PhysicalBodyHistoryVersion != AIPhysicalBodyObservationVersion {
		return
	}
	normalized, _, err := NormalizePhysicalCommandRequest(command.Type, command.Payload)
	if err != nil {
		return
	}
	fact.PhysicalBodyRequest = &AIPhysicalRejectedRequest{Version: AIPhysicalBodyObservationVersion, Payload: normalized}
}
