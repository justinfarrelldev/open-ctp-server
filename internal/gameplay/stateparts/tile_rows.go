package stateparts

import (
	"bytes"
	"encoding/json"
	"slices"
	"unicode/utf8"
)

// tileRows is a transient index into one immutable world, not a new database
// layout. A row's key and byte range are captured by the canonical writer.
// On reorder, insertion, deletion or ambiguous identity, normal Split decides
// both the manifest and member keys.
type tileRows struct {
	ids  []string
	ends []int
}
type encodedTiles struct {
	index *tileRows
	rows  [][]byte
	size  int
}

// EncodeTileSection writes the canonical []Tile field. id must be the string
// encoded by that row's top-level json:"id" field. Pass pointers just as the
// ordinary slice encoder addresses elements, including pointer codecs.
func EncodeTileSection[T any](tiles []T, id func(*T) string) (Section, error) {
	if len(tiles) == 0 {
		raw, err := json.Marshal(tiles)
		return Section{Name: "tiles", Field: append([]byte(`"tiles":`), raw...)}, err
	}
	idx := &tileRows{ids: make([]string, len(tiles)), ends: make([]int, len(tiles))}
	t := &encodedTiles{rows: make([][]byte, len(tiles)), index: idx, size: len(`"tiles":[]`)}
	seen := make(map[string]struct{}, len(tiles))
	pos := 1
	for i := range tiles {
		row, err := json.Marshal(&tiles[i])
		if err != nil {
			return Section{}, err
		}
		t.rows[i] = row
		key := id(&tiles[i])
		if _, dup := seen[key]; dup || key == "" || !utf8.ValidString(key) {
			t.index = nil
		}
		seen[key] = struct{}{}
		idx.ids[i] = key
		if i > 0 {
			pos++
			t.size++
		}
		pos += len(row)
		idx.ends[i] = pos
		t.size += len(row)
	}
	return Section{Name: "tiles", tiles: t}, nil
}
func (t *encodedTiles) appendField(w *World) {
	w.body = append(w.body, `"tiles":[`...)
	for i, row := range t.rows {
		if i > 0 {
			w.body = append(w.body, ',')
		}
		w.body = append(w.body, row...)
	}
	w.body = append(w.body, ']')
	w.tiles = t.index
}
func (t *tileRows) row(raw rawSection, i int) rawSection {
	start := 1
	if i > 0 {
		start = t.ends[i-1] + 1
	}
	return raw[start:t.ends[i]]
}
func indexedTileChanges(a, b Document, old, next rawSection, x, y *tileRows) bool {
	if x == nil || y == nil || !slices.Equal(x.ids, y.ids) {
		return false
	}
	for i, id := range x.ids {
		prev, row := x.row(old, i), y.row(next, i)
		if bytes.Equal(prev, row) {
			continue
		}
		k := Key{"tiles", "id:" + id}
		a[k] = Value{JSON: json.RawMessage(prev)}
		b[k] = Value{JSON: json.RawMessage(row)}
	}
	return true
}
