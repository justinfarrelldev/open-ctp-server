package engine

import "encoding/json"

const (
	// Presentation windows bound snapshot/persistence growth. Missing older history
	// is unavailable, not a license to reconstruct past scores or replay rewards.
	NotificationWindow = 128
	StatisticsWindow   = 256
)

// Notification is an immutable owner-authorized semantic result. It is not a
// canonical event payload or a request to reveal target terrain to other viewers.
type Notification struct {
	ID         string `json:"id"`
	PlayerID   string `json:"player_id"`
	Kind       string `json:"kind"`
	Turn       int    `json:"turn"`
	CityID     string `json:"city_id,omitempty"`
	TileID     string `json:"tile_id,omitempty"`
	ContentID  string `json:"content_id,omitempty"`
	UnitID     string `json:"unit_id,omitempty"`
	CommandID  string `json:"command_id,omitempty"`
	RewardKind string `json:"reward_kind,omitempty"`
	Amount     int    `json:"amount,omitempty"`
}

// StatisticsSample records actual completed-turn nation facts, not forecasts.
// Score uses exactly the current score-victory calculation. Foreign samples are
// private; ranking against unknown nations must remain unavailable in the client.
type StatisticsSample struct {
	Turn       int `json:"turn"`
	Score      int `json:"score"`
	CityCount  int `json:"city_count"`
	UnitCount  int `json:"unit_count"`
	Population int `json:"population"`
}

func cityScore(city City) int {
	return city.Yields.Victory + city.Yields.Food + city.Yields.Production + city.Yields.Gold
}

func recordTurnStatistics(state *State, completedTurn int) {
	for index := range state.Nations {
		nation := &state.Nations[index]
		if len(nation.Statistics) > 0 && nation.Statistics[len(nation.Statistics)-1].Turn == completedTurn {
			continue
		}
		sample := StatisticsSample{Turn: completedTurn}
		for _, city := range state.Cities {
			if nationForPlayer(*state, city.OwnerID) != nation.ID {
				continue
			}
			sample.CityCount++
			sample.Population += city.Population
			sample.Score += cityScore(city)
		}
		for _, unit := range state.Units {
			if nationForPlayer(*state, unit.OwnerID) == nation.ID {
				sample.UnitCount++
			}
		}
		nation.Statistics = append(nation.Statistics, sample)
		if len(nation.Statistics) > StatisticsWindow {
			nation.Statistics = append([]StatisticsSample(nil), nation.Statistics[len(nation.Statistics)-StatisticsWindow:]...)
		}
	}
}

func recordProductionNotification(state *State, city City, item ProductionItem, unitID string) error {
	recipe := struct {
		Revision  int64  `json:"revision"`
		PlayerID  string `json:"player_id"`
		CityID    string `json:"city_id"`
		EntryID   string `json:"entry_id"`
		Turn      int    `json:"turn"`
		ContentID string `json:"content_id"`
		UnitID    string `json:"unit_id"`
	}{state.Revision + 1, city.OwnerID, city.ID, item.EntryID, state.Phase.Turn, item.ID, unitID}
	raw, err := json.Marshal(recipe)
	if err != nil {
		return err
	}
	notification := Notification{ID: "production:" + hashBytes(raw), PlayerID: city.OwnerID, Kind: "production.completed", Turn: state.Phase.Turn, CityID: city.ID, TileID: city.TileID, ContentID: item.ID, UnitID: unitID}
	appendNotification(state, notification)
	return nil
}

func recordRejectedOrderNotification(state *State, command Command) error {
	recipe := struct {
		Revision            int64
		Turn                int
		PlayerID, CommandID string
	}{state.Revision + 1, state.Phase.Turn, command.ActorPlayerID, command.ID}
	raw, err := json.Marshal(recipe)
	if err != nil {
		return err
	}
	notice := Notification{ID: "order-rejected:" + hashBytes(raw), PlayerID: command.ActorPlayerID, Kind: "order.rejected", Turn: state.Phase.Turn, CommandID: command.ID}
	appendNotification(state, notice)
	recordAIRejection(state, command, notice)
	return nil
}

func appendNotification(state *State, notification Notification) {
	for _, existing := range state.Notifications {
		if existing.ID == notification.ID {
			return
		}
	}
	state.Notifications = append(state.Notifications, notification)
	// Retain a bounded window per recipient, not a global window that lets one
	// busy empire evict every other player's pending results.
	count, first := 0, 0
	for index := len(state.Notifications) - 1; index >= 0; index-- {
		if state.Notifications[index].PlayerID != notification.PlayerID {
			continue
		}
		count++
		if count == NotificationWindow {
			first = index
			break
		}
	}
	if count == NotificationWindow {
		retained := make([]Notification, 0, len(state.Notifications))
		for index, notice := range state.Notifications {
			if index >= first || notice.PlayerID != notification.PlayerID {
				retained = append(retained, notice)
			}
		}
		state.Notifications = retained
	}
}
