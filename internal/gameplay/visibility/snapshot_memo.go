package visibility

import (
	"bytes"
	"crypto/sha256"
	"strings"
	"sync"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/events"
)

// Only the deterministic canonical viewer projector uses this memo. Generic
// ProjectorFuncs callbacks may depend on outside authority and are NEVER cached.
// Keep Projector's public shape/signatures unchanged, including literal users.
var projectedSnapshots = newSnapshotMemo(4, 8<<20)

type snapshotMemoKey struct {
	viewer   events.Viewer
	override string
	digest   [sha256.Size]byte
}
type snapshotMemoEntry struct {
	key               snapshotMemoKey
	canonical, output []byte
	size              int
}
type snapshotMemo struct {
	mu                        sync.Mutex
	entries                   []snapshotMemoEntry
	capacity, maxBytes, bytes int
}

func newSnapshotMemo(capacity, maxBytes int) *snapshotMemo {
	return &snapshotMemo{capacity: max(0, capacity), maxBytes: max(0, maxBytes)}
}
func (m *snapshotMemo) eligible(raw []byte, actor string) bool {
	return m != nil && m.capacity > 0 && len(raw) > 0 && len(raw) <= m.maxBytes && len(actor) <= m.maxBytes-len(raw)
}
func (m *snapshotMemo) load(key snapshotMemoKey, raw []byte) ([]byte, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, entry := range m.entries {
		if entry.key == key && bytes.Equal(entry.canonical, raw) {
			return bytes.Clone(entry.output), true
		}
	}
	return nil, false
}
func (m *snapshotMemo) store(key snapshotMemoKey, raw, output []byte) {
	if !m.eligible(raw, key.override) || len(output) == 0 || len(output) > m.maxBytes-len(raw)-len(key.override) {
		return
	}
	size := len(raw) + len(output) + len(key.override)
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, entry := range m.entries {
		if entry.key == key && bytes.Equal(entry.canonical, raw) {
			return
		}
	}
	for len(m.entries) >= m.capacity || size > m.maxBytes-m.bytes {
		m.bytes -= m.entries[0].size
		m.entries[0] = snapshotMemoEntry{} // Release evicted byte roots, not just the slice header.
		m.entries = m.entries[1:]
	}
	// Own the string too: a small override may be a substring of an unbounded
	// caller allocation. Retained key memory must match its counted payload.
	key.override = strings.Clone(key.override)
	m.entries = append(m.entries, snapshotMemoEntry{key: key, canonical: bytes.Clone(raw), output: bytes.Clone(output), size: size})
	m.bytes += size
}

func (p Projector) ProjectSnapshot(viewer events.Viewer, canonical []byte) ([]byte, error) {
	return p.projectSnapshotWithMemo(viewer, canonical, projectedSnapshots)
}
func (p Projector) projectSnapshotWithMemo(viewer events.Viewer, canonical []byte, memo *snapshotMemo) ([]byte, error) {
	if !memo.eligible(canonical, p.PlayerID) {
		return p.projectSnapshotUncached(viewer, canonical)
	}
	key := snapshotMemoKey{viewer: viewer, override: p.PlayerID, digest: sha256.Sum256(canonical)}
	if output, found := memo.load(key, canonical); found {
		return output, nil
	}
	// FIRST admission is the unchanged strict decoder + canonical viewer producer.
	// Same revision/hash alone never authorizes a hit; raw bytes must match too.
	output, err := p.projectSnapshotUncached(viewer, canonical)
	if err == nil {
		memo.store(key, canonical, output)
	}
	return output, err
}
