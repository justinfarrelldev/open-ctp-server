package engine

import (
	"encoding/json"
	"fmt"
)

const CommandSetEmbargo = "set-embargo"
const EventEmbargoChanged = "diplomacy.embargo_changed"

func nativeDiplomaticEmbargo(s State, from, to string) bool {
	if s.DiplomaticProtocol == nil {
		return false
	}
	if playersAtWar(s, from, to) {
		return true
	}
	d := nativeDirection(s.DiplomaticProtocol, from, to, false)
	return d != nil && d.Embargo
}
func applySetEmbargoCommand(s *State, c Command) (string, json.RawMessage, error) {
	var target string
	var value bool
	if err := decodeDiplomaticRequiredObject(c.Payload, map[string]any{"target_player_id": &target, "embargo": &value}); err != nil {
		return "", nil, err
	}
	if _, err := nativeProtocolParty(*s, target); err != nil {
		return "", nil, err
	}
	if target == c.ActorPlayerID {
		return "", nil, fmt.Errorf("embargo requires other participant")
	}
	if err := setNativeDiplomaticEmbargo(s, c.ActorPlayerID, target, value); err != nil {
		return "", nil, err
	}
	body, _ := json.Marshal(struct {
		Target  string `json:"target_player_id"`
		Embargo bool   `json:"embargo"`
	}{target, value})
	return EventEmbargoChanged, body, nil
}
func setNativeDiplomaticEmbargo(s *State, from, to string, value bool) error {
	d := nativeDirection(s.DiplomaticProtocol, from, to, false)
	if d == nil && !value || d != nil && d.Embargo == value {
		return fmt.Errorf("embargo state unchanged")
	}
	if d == nil {
		d = nativeDirection(s.DiplomaticProtocol, from, to, true)
	}
	ended := []string{}
	if value {
		before := append([]TradeRoute{}, s.TradeRoutes...)
		a, b := sortedPlayers(from, to)
		// SetEmbargo->LogViolation(TRADE) recursively cancels ALLIANCE first, then
		// TRADE. This enacts actual shared pact/route effects, not a private AI flag.
		for _, kind := range []string{"alliance", "trade"} {
			for n := range s.DiplomaticProtocol.Pacts {
				pact := &s.DiplomaticProtocol.Pacts[n]
				if pact.A == a && pact.B == b && pact.Kind == kind && pact.EndedTurn == nil {
					round := s.Phase.Turn
					pact.EndedTurn = &round
				}
			}
		}
		if relation := relationForPlayers(*s, from, to); relation != nil {
			relation.Trade = false
			if relation.Treaty == "trade" {
				relation.Treaty = ""
			}
		}
		s.TradeRoutes = removeTradeRoutesBetweenPlayers(*s, from, to)
		kept := map[string]bool{}
		for _, route := range s.TradeRoutes {
			kept[route.ID] = true
		}
		for _, route := range before {
			if !kept[route.ID] {
				ended = append(ended, route.ID)
			}
		}
	}
	d.Embargo = value
	recordNativeEmbargoObservation(s, from, to, value, ended)
	return nil
}
