package engine

const AIRejectionObservationVersion = "ctp2-ai-own-command-rejections-v1"

// AIRejectionObservation retains positive, ordinary failed-body authority even
// after its presentation notification is evicted. It never represents proposal
// admission, immediate command failure or a reconstructed missing result.
type AIRejectionObservation struct {
	Ordinal      int          `json:"ordinal"`
	CommandType  string       `json:"command_type"`
	Notification Notification `json:"notification"`
	// PlayerID is deliberately also a top-level closed family recipient, so SQL
	// filters before numbering or reading the nested owner notification.
	PlayerID string `json:"player_id"`
}

func recordAIRejection(state *State, command Command, notice Notification) {
	if !observesAIOwner(state, command.ActorPlayerID) {
		return
	}
	if state.AIObservationTrace == nil {
		state.AIObservationTrace = &aiObservationTrace{}
	}
	trace := state.AIObservationTrace
	trace.rejections = append(trace.rejections, AIRejectionObservation{Ordinal: len(trace.rejections), CommandType: command.Type, PlayerID: command.ActorPlayerID, Notification: notice})
}
