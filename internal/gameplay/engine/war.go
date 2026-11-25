package engine

import (
	"encoding/json"
	"errors"
)

type warStatePayload struct {
	TargetPlayerID string `json:"target_player_id"`
	AtWar          bool   `json:"at_war"`
}

func applyWarStateCommand(state *State, command Command) (string, json.RawMessage, error) {
	var payload warStatePayload
	if err := json.Unmarshal(command.Payload, &payload); err != nil || payload.TargetPlayerID == "" || payload.TargetPlayerID == command.ActorPlayerID {
		return "", nil, errors.New("war state payload is invalid")
	}
	if _, exists := playerByIDValue(*state, command.ActorPlayerID); !exists {
		return "", nil, errors.New("war actor is invalid")
	}
	if _, exists := playerByIDValue(*state, payload.TargetPlayerID); !exists {
		return "", nil, errors.New("war target is invalid")
	}
	if !payload.AtWar && (isBarbarianPlayer(*state, command.ActorPlayerID) || isBarbarianPlayer(*state, payload.TargetPlayerID)) {
		return "", nil, errors.New("neutral barbarians cannot be pacified")
	}
	setWarState(state, command.ActorPlayerID, payload.TargetPlayerID, payload.AtWar)
	encoded, err := json.Marshal(warStatePayload{TargetPlayerID: payload.TargetPlayerID, AtWar: payload.AtWar})
	if err != nil {
		return "", nil, err
	}
	return EventWarStateChanged, encoded, nil
}

func setWarStateInTrial(state *State, playerAID, playerBID string, atWar bool, retainNativeRoutes bool) {
	if err := recordNativeSourceWarBoundary(state, playerAID, playerBID, playersAtWar(*state, playerAID, playerBID), atWar); err != nil {
		noteNativePhysicalMutation(state, err)
		return
	}
	if !atWar {
		cancelNativeNuclearAttempts(state, func(a NativeDiplomaticNuclearAttempt) bool {
			return a.PlayerID == playerAID && a.TargetPlayerID == playerBID || a.PlayerID == playerBID && a.TargetPlayerID == playerAID
		})
	}
	left, right := playerAID, playerBID
	if right < left {
		left, right = right, left
	}
	filtered := make([]TurnPolicyWar, 0, len(state.Policy.Wars)+1)
	wasAtWar := false
	for _, edge := range state.Policy.Wars {
		if edge.A != left || edge.B != right {
			filtered = append(filtered, edge)
		} else {
			wasAtWar = true
		}
	}
	relation := ensureRelation(state, playerAID, playerBID)
	recordWarHistoryBoundary(state, relation, wasAtWar, atWar)
	recordDiplomaticWarBoundaryV2(state, playerAID, playerBID, wasAtWar, atWar)
	recordDiplomaticWarBoundaryV3(state, playerAID, playerBID, wasAtWar, atWar)
	if atWar && !wasAtWar {
		endNativeDiplomaticPactsForWar(state, playerAID, playerBID)
	}
	relation.Contact = true
	if relation.EstablishedAt == 0 {
		relation.EstablishedAt = state.Phase.Turn
	}
	if atWar {
		filtered = append(filtered, TurnPolicyWar{A: left, B: right})
		relation.Treaty = ""
		relation.Trade = false
		if !retainNativeRoutes {
			state.TradeRoutes = removeTradeRoutesBetweenPlayers(*state, playerAID, playerBID)
		}
	} else if relation.Treaty == "" {
		relation.Treaty = "peace"
	}
	state.Policy.Wars = filtered
}

func removeTradeRoutesBetweenPlayers(state State, playerAID, playerBID string) []TradeRoute {
	cityOwners := make(map[string]string, len(state.Cities))
	for _, city := range state.Cities {
		cityOwners[city.ID] = city.OwnerID
	}
	kept := make([]TradeRoute, 0, len(state.TradeRoutes))
	for _, route := range state.TradeRoutes {
		sourceOwner, sourceOK := cityOwners[route.SourceCityID]
		destinationOwner, destinationOK := cityOwners[route.DestinationCityID]
		if sourceOK && destinationOK && ((sourceOwner == playerAID && destinationOwner == playerBID) || (sourceOwner == playerBID && destinationOwner == playerAID)) {
			continue
		}
		kept = append(kept, route)
	}
	return kept
}
