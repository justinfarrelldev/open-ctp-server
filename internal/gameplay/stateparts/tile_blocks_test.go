package stateparts

import (
	"bytes"
	"encoding/json"
	"fmt"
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
