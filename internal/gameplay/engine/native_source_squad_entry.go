package engine

// Called only after validating both actual source rosters and retained death
// history. It does not remove agents, reset classes, or infer a death from the
// live census; Process_Squad_Changes must still perform the real removal.
func nativeSourceSquadEntryRosterMatches(w *NativeSourceSchedulerWork, live []string, deaths map[string]NativeSourceAgentDeath) bool {
	if w == nil || w.Classes == nil || len(w.NewSquads) != 0 || w.TotalAgents != int32(len(w.Squads)) {
		return false
	}
	remaining := make(map[string]bool, len(live))
	for _, id := range live {
		if id == "" || remaining[id] {
			return false
		}
		remaining[id] = true
	}
	pending := map[string]bool{}
	seen := map[string]bool{}
	for _, squad := range w.Squads {
		if seen[squad.ID] || len(squad.Agents) != 1 || squad.Agents[0].ID != squad.ID {
			return false
		}
		seen[squad.ID] = true
		if squad.Agents[0].Dead {
			d, known := deaths[squad.ID]
			if !known || d.ArmyID != squad.ID || d.Removed != nil || remaining[squad.ID] {
				return false
			}
			pending[squad.ID] = true
		} else {
			if !remaining[squad.ID] {
				return false
			}
			delete(remaining, squad.ID)
		}
	}
	if len(remaining) != 0 {
		return false
	}
	for id, d := range deaths {
		if d.Removed == nil && !pending[id] {
			return false
		}
	}
	return true
}
