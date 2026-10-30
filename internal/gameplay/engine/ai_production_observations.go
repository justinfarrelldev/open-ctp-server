package engine

const AIProductionObservationVersion = "ctp2-ai-own-production-insertions-v1"

// AIProductionObservation is evidence of an ACTUAL accepted ordinary insertion,
// not a controller suggestion or permission to debit an independent queue/budget.
// Family ordinals are canonical-private; actor readers must filter/renumber first.
type AIProductionObservation struct {
	Ordinal   int    `json:"ordinal"`
	Operation string `json:"operation,omitempty"`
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
	recordAIProductionRow(state, command, *city, len(city.Queue)-1, "")
}

func aiProductionEditEntries(state *State, actor, cityID string) map[string]bool {
	city, ok := cityByID(*state, cityID)
	if !ok || city.OwnerID != actor || !observesAIOwner(state, actor) {
		return nil
	}
	entries := make(map[string]bool, len(city.Queue))
	for _, item := range city.Queue {
		entries[item.EntryID] = true
	}
	return entries
}
func recordAIProductionEdit(state *State, command Command, cityID string, before map[string]bool) {
	if before == nil {
		return
	}
	city, ok := cityByID(*state, cityID)
	if !ok || city.OwnerID != command.ActorPlayerID {
		return
	}
	for index, item := range city.Queue {
		if !before[item.EntryID] {
			recordAIProductionRow(state, command, *city, index, "edit")
		}
	}
}
func recordAIProductionRow(state *State, command Command, city City, index int, operation string) {
	item := city.Queue[index]
	if state.AIObservationTrace == nil {
		state.AIObservationTrace = &aiObservationTrace{}
	}
	trace := state.AIObservationTrace
	trace.production = append(trace.production, AIProductionObservation{Ordinal: len(trace.production), Operation: operation, Turn: state.Phase.Turn, PlayerID: city.OwnerID, CityID: city.ID, CommandID: command.ID, EntryID: item.EntryID, ItemID: item.ID, ItemKind: item.Kind, Cost: item.Cost, Position: index})
}
