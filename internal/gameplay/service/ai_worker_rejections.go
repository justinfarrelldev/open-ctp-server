package service

import (
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"sync"
)

const maxAIRejectionDiagnostics = 256

type aiRejectionKey struct {
	gameID, revision int64
	actor            [32]byte
	status           int
}

// Diagnostics ONLY, never retry permission or scheduling authority. Fixed-size
// digest keys avoid retaining arbitrarily large decoded actor/string backing.
// FIFO entry count is bounded; reads do not promote entries.
type aiRejectionDiagnostics struct {
	mu       sync.Mutex
	attempts map[aiRejectionKey]uint64
	order    []aiRejectionKey
}

func (d *aiRejectionDiagnostics) record(key aiRejectionKey) (uint64, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.attempts == nil {
		d.attempts = make(map[aiRejectionKey]uint64)
	}
	count, found := d.attempts[key]
	if !found {
		if len(d.order) == maxAIRejectionDiagnostics {
			delete(d.attempts, d.order[0])
			copy(d.order, d.order[1:])
			d.order[len(d.order)-1] = aiRejectionKey{}
			d.order = d.order[:len(d.order)-1]
		}
		d.order = append(d.order, key)
	}
	if count == ^uint64(0) {
		return count, false
	}
	count++
	d.attempts[key] = count
	// A single stale CAS/turn race is expected; repeated SAME revision is not.
	if key.status == 409 && count == 1 {
		return count, false
	}
	return count, count&(count-1) == 0
}
func (w *AIWorker) recordRejectedChoice(candidate dueAIPlayer, status int) {
	actor := sha256.Sum256([]byte(candidate.PlayerID))
	count, emit := w.rejections.record(aiRejectionKey{gameID: candidate.GameID, revision: candidate.Revision, actor: actor, status: status})
	if !emit {
		return
	}
	fields := []any{"game_id", candidate.GameID, "revision", candidate.Revision, "status", status, "attempts", count}
	if len(candidate.PlayerID) <= 256 {
		fields = append(fields, "player_id", candidate.PlayerID)
	} else {
		fields = append(fields, "player_sha256", hex.EncodeToString(actor[:]))
	}
	// No raw Error(), payload, rule bytes, credentials or foreign/private state.
	slog.Warn("gameplay AI choice rejected", fields...)
}
