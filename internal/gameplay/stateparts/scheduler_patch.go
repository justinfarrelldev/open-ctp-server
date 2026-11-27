package stateparts

import (
	"bytes"
	"strconv"
)

func (w *World) schedulerDocument() Document {
	if w.scheduler == nil {
		return w.schedulerRows // cold PostgreSQL row layout, if available
	}
	s := w.scheduler
	d := Document{}
	s.addHeader(d)
	keys := []string{"header"}
	for i, slot := range s.slots {
		keys = slot.addRows(i, d, keys)
	}
	d[Key{sourceTurnSection, ""}] = slotManifest(keys)
	return d
}
func (s *storedScheduler) addHeader(d Document) {
	d[Key{sourceTurnSection, "header"}] = Value{JSON: s.header}
}
func (s *storedSlot) addRows(i int, d Document, keys []string) []string {
	members := s.memberKeys(i)
	if s.envelope == nil {
		d[Key{sourceTurnSection, members[0]}] = Value{JSON: s.wire}
	} else {
		indexArchiveMembers(d, members, s.envelope, s.rows)
	}
	return append(keys, members...)
}

// Positional member names move with neither the slot nor its passes. Most
// carried slots keep their position and never rebuild this manifest group.
func (s *storedSlot) memberKeys(i int) []string {
	if s.position == i {
		return s.members
	}
	if s.envelope == nil {
		return []string{slotMember(i)}
	}
	return appendArchiveKeys(nil, i, s.rows)
}
func (s *storedScheduler) manifest() Value {
	keys := []string{"header"}
	for i, r := range s.slots {
		keys = append(keys, r.memberKeys(i)...)
	}
	return slotManifest(keys)
}

// Accept only identities carried by the actual storage writer. The patch may
// be requested against any World, not necessarily the preparation frontier.
func (s *storedScheduler) changedRows(t *storedScheduler) (Document, Document) {
	a, b := Document{}, Document{}
	s.addHeader(a)
	t.addHeader(b)
	layoutChanged := len(s.slots) != len(t.slots)
	for i := range max(len(s.slots), len(t.slots)) {
		if i >= len(s.slots) {
			t.slots[i].addRows(i, b, nil)
			continue
		}
		if i >= len(t.slots) {
			s.slots[i].addRows(i, a, nil)
			continue
		}
		x, y := s.slots[i], t.slots[i]
		if x == y {
			continue
		}
		if x.envelope == nil || y.envelope == nil {
			x.addRows(i, a, nil)
			y.addRows(i, b, nil)
			layoutChanged = layoutChanged || (x.envelope == nil) != (y.envelope == nil)
			continue
		}
		if !x.sameSortShell(y) {
			k := Key{sourceTurnSection, archiveSlotKey(i)}
			a[k] = Value{JSON: x.envelope}
			b[k] = Value{JSON: y.envelope}
		}
		for f, old := range x.rows {
			next := y.rows[f]
			layoutChanged = layoutChanged || len(old) != len(next)
			prefix := archivePassPrefix(i, f)
			for n := range max(len(old), len(next)) {
				if n < len(x.history[f]) && n < len(y.history[f]) && x.history[f][n] == y.history[f][n] {
					continue
				}
				k := Key{sourceTurnSection, prefix + strconv.Itoa(n)}
				if n < len(old) {
					a[k] = Value{JSON: old[n]}
				}
				if n < len(next) {
					b[k] = Value{JSON: next[n]}
				}
			}
		}
	}
	if layoutChanged {
		k := Key{sourceTurnSection, ""}
		a[k] = s.manifest()
		b[k] = t.manifest()
	}
	return a, b
}
func (s *storedSlot) sameSortShell(t *storedSlot) bool {
	a, b := s.sort, t.sort
	return a.id != nil && a.id == b.id && a.start == b.start && bytes.Equal(s.envelope[:a.start], t.envelope[:b.start]) && bytes.Equal(s.envelope[a.end:], t.envelope[b.end:])
}
