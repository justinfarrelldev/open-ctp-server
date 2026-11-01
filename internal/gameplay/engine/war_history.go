package engine

import (
	"errors"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// DiplomaticWarHistory is ordinary pair history, shared by human and AI rules.
// Nil dates are independently unknown, not inferred legacy declaration rounds.
type DiplomaticWarHistory struct {
	Version       string `json:"version"`
	StartedTurn   *int   `json:"started_turn,omitempty"`
	LastEndedTurn *int   `json:"last_ended_turn,omitempty"`
}

func cloneDiplomaticWarHistory(history *DiplomaticWarHistory) *DiplomaticWarHistory {
	if history == nil {
		return nil
	}
	copy := *history
	if history.StartedTurn != nil {
		value := *history.StartedTurn
		copy.StartedTurn = &value
	}
	if history.LastEndedTurn != nil {
		value := *history.LastEndedTurn
		copy.LastEndedTurn = &value
	}
	return &copy
}
func recordWarHistoryBoundary(state *State, relation *DiplomaticRelation, before, after bool) {
	if relation == nil || before == after {
		return
	}
	kind := "peace"
	if after {
		kind = "war"
	}
	if !detailedDiplomaticHistory(state) {
		recordAIDiplomaticObservation(state, AIDiplomaticObservation{Kind: kind, FromPlayerID: relation.PlayerAID, ToPlayerID: relation.PlayerBID})
	}
	runtime, err := runtimeRulesForState(*state)
	if err != nil || runtime == nil || runtime.WarHistoryVersion != rules.OriginalWarHistoryVersion {
		return
	}
	history := cloneDiplomaticWarHistory(relation.WarHistory)
	if history == nil {
		history = &DiplomaticWarHistory{Version: rules.OriginalWarHistoryVersion}
	}
	turn := state.Phase.Turn
	if after {
		history.StartedTurn = &turn
	} else {
		history.LastEndedTurn = &turn
	}
	relation.WarHistory = history
}
func validateDiplomaticWarHistory(state State, relation DiplomaticRelation, version string, active bool) error {
	history := relation.WarHistory
	if history == nil {
		return nil
	}
	if version != rules.OriginalWarHistoryVersion || history.Version != rules.OriginalWarHistoryVersion || history.StartedTurn == nil && history.LastEndedTurn == nil {
		return errors.New("unsupported/unpinned diplomatic war history")
	}
	for _, date := range []*int{history.StartedTurn, history.LastEndedTurn} {
		if date != nil && (*date < 0 || *date > state.Phase.Turn) {
			return errors.New("invalid/future diplomatic war date")
		}
	}
	if history.StartedTurn != nil && history.LastEndedTurn != nil {
		if active && *history.StartedTurn < *history.LastEndedTurn {
			return errors.New("active war starts before recorded prior peace")
		}
	}
	return nil
}
