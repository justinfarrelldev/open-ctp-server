package engine

import "encoding/json"

// Process_Squad_Changes normally rewrites the class callback on each match
// cycle without changing any other compact Work bytes. Predict that one
// replacement on the independently owned remainder, not on the producer's
// mutable Work. The ordinary size reader still compares its complete graph;
// changed armies, counts or history cannot use the predicted size.
func (w *NativeSourceSchedulerWork) installProcessedSquadClasses(pass *NativeSourceSquadClassPass, closed bool) {
	w.Classes = pass
	if !closed || w.LastGoalChanges == nil {
		return
	}
	key := w.LastGoalChanges.Actor
	prior := remainderWireSizes.candidate(key)
	if prior.owned == nil || prior.owned.LastGoalChanges == nil || prior.owned.Classes == nil || prior.owned.Classes.Callback == pass.Callback {
		return
	}
	before, err := json.Marshal(&prior.owned.Classes.Callback)
	if err != nil {
		return
	}
	after, err := json.Marshal(&pass.Callback)
	if err != nil || len(after) > maxWireMemoBytes {
		return
	}
	size := prior.size - len(before) + len(after)
	// Own the decoded replacement. A repaired string can marshal to a
	// different length from the original invalid UTF-8.
	var callback NativeSourceCallbackReference
	if size > maxWireMemoBytes || json.Unmarshal(after, &callback) != nil || callback != pass.Callback {
		return
	}
	next := *prior.owned
	classes := *next.Classes
	classes.Callback = callback
	next.Classes = &classes
	// Do not overwrite an intervening measurement or retain a substring
	// of a borrowed actor ID as the replacement map key.
	key = next.LastGoalChanges.Actor
	remainderWireSizes.mu.Lock()
	defer remainderWireSizes.mu.Unlock()
	if remainderWireSizes.entries[key].owned != prior.owned || remainderWireSizes.bytes-prior.size+size > maxWireMemoBytes {
		return
	}
	remainderWireSizes.bytes += size - prior.size
	remainderWireSizes.entries[key] = measuredWire[plainSchedulerWire]{&next, size}
}
