package engine

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

const AIDiplomaticObservationVersion = "ctp2-ai-own-diplomatic-events-v1"

// AIDiplomaticObservation records only actual bilateral ordinary bodies. It is
// NOT a complete native attack/incursion feed; absent attack history is unknown.
// Each owner receives an independent fact; canonical ordinals never leave SQL.
// From/To are proposal direction; war boundaries use normalized bilateral pair
// order and do not assert who initiated an attack.
type AIDiplomaticObservation struct {
	Ordinal      int    `json:"ordinal"`
	PlayerID     string `json:"player_id"`
	Turn         int    `json:"turn"`
	Kind         string `json:"kind"`
	FromPlayerID string `json:"from_player_id"`
	ToPlayerID   string `json:"to_player_id"`
	ProposalID   string `json:"proposal_id"`
	Term         string `json:"term"`
	AdvanceID    string `json:"advance_id"`
	CreatedTurn  int    `json:"created_turn"`
	Accept       bool   `json:"accept"`
}

// InitializeDiplomaticHistory is an explicit fresh constructor boundary, not a
// migration. The canonical optional pin survives restart; old pins emit nothing.
func InitializeDiplomaticHistory(state State) (State, error) {
	if err := ValidateState(state); err != nil {
		return State{}, err
	}
	if state.AIControl == nil {
		return State{}, fmt.Errorf("diplomatic history requires controller pin")
	}
	if state.AIControl.DiplomaticHistoryVersion == AIDiplomaticObservationVersion {
		return state, nil
	}
	if state.Revision != 0 || state.EventSequence != 0 || state.Phase.Turn != 1 || len(state.Policy.Wars) != 0 || len(state.Diplomacy) != 0 || len(state.Proposals) != 0 || len(state.AIControl.Players) != 0 {
		return State{}, fmt.Errorf("diplomatic history requires fresh empty diplomatic constructor")
	}
	next, err := canonicalClone(state)
	if err != nil {
		return State{}, err
	}
	next.AIControl.DiplomaticHistoryVersion = AIDiplomaticObservationVersion
	return next, nil
}
func validateDiplomaticHistoryControl(control *AIControlState) error {
	if control.DiplomaticHistoryVersion != "" && control.DiplomaticHistoryVersion != AIDiplomaticObservationVersion {
		return fmt.Errorf("unsupported diplomatic history version")
	}
	return nil
}
func recordAIDiplomaticObservation(state *State, fact AIDiplomaticObservation) {
	if state.AIControl == nil || state.AIControl.DiplomaticHistoryVersion != AIDiplomaticObservationVersion {
		return
	}
	for _, owner := range []string{fact.FromPlayerID, fact.ToPlayerID} {
		if !observesAIOwner(state, owner) {
			continue
		}
		if state.AIObservationTrace == nil {
			state.AIObservationTrace = &aiObservationTrace{}
		}
		fact.PlayerID = owner
		fact.Turn = state.Phase.Turn
		fact.Ordinal = len(state.AIObservationTrace.diplomacy)
		state.AIObservationTrace.diplomacy = append(state.AIObservationTrace.diplomacy, fact)
	}
}

// ValidateAIDiplomaticObservation checks a projected fact, not its provenance;
// only the owner history source is authorized to supply evidence.
func ValidateAIDiplomaticObservation(f AIDiplomaticObservation, actor string, turn int) error {
	for _, id := range []string{f.PlayerID, f.FromPlayerID, f.ToPlayerID, f.ProposalID, f.Term, f.AdvanceID} {
		if len(id) > 512 || !utf8.ValidString(id) || id != "" && strings.TrimSpace(id) == "" {
			return fmt.Errorf("invalid diplomatic evidence reference")
		}
	}
	if f.PlayerID != actor || actor == "" || f.FromPlayerID == "" || f.ToPlayerID == "" || f.FromPlayerID == f.ToPlayerID || (actor != f.FromPlayerID && actor != f.ToPlayerID) || f.Turn < 1 || f.Turn > turn || f.CreatedTurn < 0 || f.CreatedTurn > f.Turn {
		return fmt.Errorf("foreign/invalid diplomatic evidence")
	}
	switch f.Kind {
	case "contact", "war", "peace":
		if f.ProposalID != "" || f.Term != "" || f.AdvanceID != "" || f.CreatedTurn != 0 || f.Accept {
			return fmt.Errorf("unexpected diplomatic boundary terms")
		}
	case "proposed", "responded":
		if f.ProposalID == "" || f.CreatedTurn < 1 || !validAgreementKind(f.Term) || f.Kind == "proposed" && f.Accept {
			return fmt.Errorf("invalid diplomatic proposal evidence")
		}
		if isResearchStopKind(f.Term) != (f.AdvanceID != "") {
			return fmt.Errorf("invalid diplomatic advance terms")
		}
	default:
		return fmt.Errorf("unsupported diplomatic evidence kind")
	}
	return nil
}
