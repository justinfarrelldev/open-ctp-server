package engine

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"strings"
)

const AIRejectionObservationVersion = "ctp2-ai-own-command-rejections-v1"

// AIRejectionObservation retains positive, ordinary failed-body authority even
// after its presentation notification is evicted. It never represents proposal
// admission, immediate command failure or a reconstructed missing result.
type AIRejectionObservation struct {
	PhysicalBodyRequest *AIPhysicalRejectedRequest `json:"physical_body_request,omitempty"`
	// Present only for actual supported failed bodies under strict verification.
	CommandPayload json.RawMessage `json:"command_payload,omitempty"`
	Ordinal        int             `json:"ordinal"`
	CommandType    string          `json:"command_type"`
	Notification   Notification    `json:"notification"`
	// PlayerID is deliberately also a top-level closed family recipient, so SQL
	// filters before numbering or reading the nested owner notification.
	PlayerID string `json:"player_id"`
}

// ValidateAIRejectionObservation checks shared fact semantics, not database
// provenance or permission to execute a body. Family readers still validate
// closed JSON shape/parent scope, and consumers bind their exact typed request.
func ValidateAIRejectionObservation(fact AIRejectionObservation, actor string, turn int) error {
	n := fact.Notification
	const prefix = "order-rejected:"
	if fact.Ordinal < 0 || int64(fact.Ordinal) > math.MaxInt32 || fact.PlayerID != actor || n.PlayerID != actor || n.Kind != "order.rejected" || n.Turn < 0 || n.Turn > turn || strings.TrimSpace(n.CommandID) == "" || !strings.HasPrefix(n.ID, prefix) || len(n.ID) != len(prefix)+64 || strings.ToLower(n.ID) != n.ID {
		return fmt.Errorf("foreign/invalid owned rejection authority")
	}
	if _, err := hex.DecodeString(n.ID[len(prefix):]); err != nil {
		return fmt.Errorf("invalid owned rejection identity")
	}
	if n.CityID != "" || n.TileID != "" || n.ContentID != "" || n.UnitID != "" || n.RewardKind != "" || n.Amount != 0 {
		return fmt.Errorf("unrelated payload in owned rejection")
	}
	// The token is descriptive, never an action registry or execution grant.
	token := fact.CommandType
	if len(token) == 0 || len(token) > 128 || token[0] == '-' || token[len(token)-1] == '-' || strings.Contains(token, "--") {
		return fmt.Errorf("invalid rejection command token")
	}
	for _, r := range token {
		if r != '-' && (r < 'a' || r > 'z') {
			return fmt.Errorf("invalid rejection command token")
		}
	}
	if fact.CommandPayload != nil {
		if _, err := NormalizeAIEvidencePayload(fact.CommandType, fact.CommandPayload); err != nil {
			return err
		}
	}
	return validateAIPhysicalRejectedRequest(fact.CommandType, fact.PhysicalBodyRequest)
}

func recordAIRejection(state *State, command Command, notice Notification) {
	if !observesAIOwner(state, command.ActorPlayerID) {
		return
	}
	if state.AIObservationTrace == nil {
		state.AIObservationTrace = &aiObservationTrace{}
	}
	trace := state.AIObservationTrace
	fact := AIRejectionObservation{Ordinal: len(trace.rejections), CommandType: command.Type, PlayerID: command.ActorPlayerID, Notification: notice}
	recordAIEvidenceRejectedPayload(state, command, &fact)
	recordAIPhysicalRejectedPayload(state, command, &fact)
	trace.rejections = append(trace.rejections, fact)
}
