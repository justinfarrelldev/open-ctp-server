package engine

import (
	"encoding/json"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Separate fresh-profile nested evidence: the older scalar rejected-payload
// version/table is not silently broadened to accept physical request families.
type AIPhysicalRejectedRequest struct {
	ExecutionVersion string          `json:"execution_version,omitempty"`
	Version          string          `json:"version"`
	Payload          json.RawMessage `json:"payload"`
}

func validateAIPhysicalRejectedRequest(kind string, proof *AIPhysicalRejectedRequest) error {
	if proof == nil {
		return nil
	}
	if proof.Version != AIPhysicalBodyObservationVersion {
		return fmt.Errorf("unsupported physical rejected request version")
	}
	normalized, _, err := NormalizePhysicalCommandExecution(kind, proof.Payload, proof.ExecutionVersion)
	if err != nil || !physicalJSONEqual(normalized, proof.Payload) {
		return fmt.Errorf("invalid/noncanonical physical rejected request")
	}
	return nil
}
func recordAIPhysicalRejectedPayload(state *State, command Command, fact *AIRejectionObservation) {
	if !observesAIOwner(state, command.ActorPlayerID) || state.AIControl.PhysicalBodyHistoryVersion != AIPhysicalBodyObservationVersion {
		return
	}
	version := ""
	if command.Type == CommandNuclearAttack {
		if runtime, err := runtimeRulesForState(*state); err == nil && runtime != nil && runtime.NativeNuclearAttack != nil {
			version = rules.NativeNuclearAttackVersion
		}
	}
	normalized, _, err := NormalizePhysicalCommandExecution(command.Type, command.Payload, version)
	if err != nil {
		return
	}
	fact.PhysicalBodyRequest = &AIPhysicalRejectedRequest{Version: AIPhysicalBodyObservationVersion, Payload: normalized, ExecutionVersion: version}
}
