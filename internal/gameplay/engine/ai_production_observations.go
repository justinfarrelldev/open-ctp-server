package engine

const AIProductionObservationVersion = "ctp2-ai-own-production-insertions-v1"

// AIProductionObservation is evidence of an ACTUAL accepted ordinary insertion,
// not a controller suggestion or permission to debit an independent queue/budget.
// Family ordinals are canonical-private; actor readers must filter/renumber first.
type AIProductionObservation struct {
	Ordinal   int    `json:"ordinal"`
	Turn      int    `json:"turn"`
	PlayerID  string `json:"player_id"`
	CityID    string `json:"city_id"`
	CommandID string `json:"command_id"`
	EntryID   string `json:"entry_id"`
	ItemID    string `json:"item_id"`
	ItemKind  string `json:"item_kind"`
	Cost      int    `json:"cost"`
	Position  int    `json:"position"`
}

func recordAIProductionInsertion(state *State, command Command, cityID string) {
	city, present := cityByID(*state, cityID)
	if !present || !observesAIOwner(state, city.OwnerID) || len(city.Queue) == 0 {
		return
	}
	item := city.Queue[len(city.Queue)-1]
	if state.AIObservationTrace == nil {
		state.AIObservationTrace = &aiObservationTrace{}
	}
	trace := state.AIObservationTrace
	trace.production = append(trace.production, AIProductionObservation{Ordinal: len(trace.production), Turn: state.Phase.Turn, PlayerID: city.OwnerID, CityID: city.ID, CommandID: command.ID, EntryID: item.EntryID, ItemID: item.ID, ItemKind: item.Kind, Cost: item.Cost, Position: len(city.Queue) - 1})
}
