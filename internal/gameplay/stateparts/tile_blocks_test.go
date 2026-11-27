package stateparts

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

type blockTile struct {
	ID    string `json:"id"`
	Value string `json:"value"`
}

func blockWorld(t *testing.T, tiles []blockTile) *World {
	t.Helper()
	sec, e := EncodeTileSection(tiles, func(v *blockTile) string { return v.ID })
	if e != nil {
		t.Fatal(e)
	}
	w := EncodeWorld([]Section{sec})
	raw, e := json.Marshal(struct {
		Tiles []blockTile `json:"tiles"`
	}{tiles})
	if e != nil || !bytes.Equal(w.Bytes(), raw) {
		t.Fatal("tile wire", e)
	}
	return w
}
func TestTileBlockPatch(t *testing.T) {
	for _, mode := range []string{"aligned", "reordered", "duplicate", "bad utf8", "empty id", "added", "nil", "empty"} {
		t.Run(mode, func(t *testing.T) {
			a := make([]blockTile, 257)
			for i := range a {
				a[i] = blockTile{fmt.Sprint(i), "a"}
			}
			switch mode {
			case "duplicate":
				a[256].ID = a[0].ID
			case "bad utf8":
				a[0].ID = "bad\xff"
			case "empty id":
				a[0].ID = ""
			case "nil":
				a = nil
			case "empty":
				a = a[:0]
			}
			b := append([]blockTile(nil), a...)
			for i := 0; i < len(b); i += 2 {
				b[i].Value = "<{\"id\":1}>&"
			}
			switch mode {
			case "reordered":
				b[0], b[1] = b[1], b[0]
			case "added":
				b = append(b, blockTile{"new", "n"})
			}
			x, y := blockWorld(t, a), blockWorld(t, b)
			got, e := x.PatchJSON(y)
			if e != nil {
				t.Fatal(e)
			}
			cold, e := DiffRaw(x.Bytes(), y.Bytes())
			if e != nil {
				t.Fatal(e)
			}
			want, _ := json.Marshal(cold)
			if !bytes.Equal(got, want) {
				t.Fatal("patch differs", string(got))
			}
		})
	}
}

type countingTile struct {
	blockTile
	calls *int
}

func (v *countingTile) MarshalJSON() ([]byte, error) { *v.calls++; return json.Marshal(v.blockTile) }

func TestReuseIndexedTileRows(t *testing.T) {
	a := []blockTile{{"a", "old"}, {"b", "old"}, {"c", "old"}}
	old := blockWorld(t, a)
	b := append([]blockTile(nil), a...)
	b[1].Value = "new"
	calls := 0
	tiles := make([]countingTile, len(b))
	for i := range b {
		tiles[i] = countingTile{b[i], &calls}
	}
	sec, err := EncodeTileSectionFrom(tiles, func(v *countingTile) string { return v.ID }, old, func(i int) bool { return a[i] == b[i] })
	if err != nil || calls != 1 {
		t.Fatalf("marshal calls %d: %v", calls, err)
	}
	got, want := EncodeWorld([]Section{sec}), blockWorld(t, b)
	if !bytes.Equal(got.Bytes(), want.Bytes()) {
		t.Fatal("different world")
	}
	p, e := old.PatchJSON(got)
	q, f := old.PatchJSON(want)
	if e != nil || f != nil || !bytes.Equal(p, q) {
		t.Fatal("different patch", e, f)
	}
}

type fallibleTile struct {
	ID     string `json:"id"`
	broken bool
}

func (v *fallibleTile) MarshalJSON() ([]byte, error) {
	if v.broken {
		return nil, fmt.Errorf("invalid tile %s", v.ID)
	}
	type plain fallibleTile
	return json.Marshal((*plain)(v))
}

func TestTileReusePreservesFirstChangedCodecError(t *testing.T) {
	tiles := []fallibleTile{{ID: "ok"}, {ID: "broken"}, {ID: "later"}}
	id := func(v *fallibleTile) string { return v.ID }
	sec, err := EncodeTileSection(tiles, id)
	if err != nil {
		t.Fatal(err)
	}
	base := EncodeWorld([]Section{sec})
	tiles[1].broken, tiles[2].broken = true, true
	_, want := EncodeTileSection(tiles, id)
	_, err = EncodeTileSectionFrom(tiles, id, base, func(i int) bool { return i == 0 })
	if err == nil || want == nil || err.Error() != want.Error() || !strings.Contains(err.Error(), "invalid tile broken") {
		t.Fatal(err, want)
	}
}

func TestTileReuseRequiresAlignedWriterIndex(t *testing.T) {
	tiles := []blockTile{{"a", "1"}, {"b", "2"}}
	aligned := blockWorld(t, tiles)
	sql, err := ReadWorld(aligned.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	for name, base := range map[string]*World{"missing": nil, "reader": sql, "length": blockWorld(t, tiles[:1]), "ambiguous": blockWorld(t, []blockTile{tiles[0], tiles[0]})} {
		t.Run(name, func(t *testing.T) {
			sec, err := EncodeTileSectionFrom(tiles, func(v *blockTile) string { return v.ID }, base, func(int) bool { t.Fatal("consulted unavailable predecessor"); return false })
			if err != nil || !bytes.Equal(EncodeWorld([]Section{sec}).Bytes(), aligned.Bytes()) {
				t.Fatal("wrong cold fallback", err)
			}
		})
	}
}
