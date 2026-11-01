package rules

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNativeGoodsRawSourceOrderDefaultsAndStrictAdmission(t *testing.T) {
	goods := []byte(`TERRAIN_Z { Gold 3 SpriteID 1 Probability 0.5 Food 2 Production -1 }
TERRAIN_A { Gold 0 SpriteID 2 Probability 0.25 }`)
	constants := []byte("MIN_GOOD_VALUE 0.01\nMAX_GOOD_VALUE 0.05\n")
	profile, err := CompileNativeGoods(goods, constants)
	if err != nil {
		t.Fatal(err)
	}
	if profile.Version != NativeGoodsVersion || len(profile.Records) != 2 || profile.Records[0].ID != "TERRAIN_Z" || profile.Records[1].SourceIndex != 1 || profile.Records[0].Food != 2 || profile.Records[0].Production != -1 || profile.Records[1].Gold != 0 || profile.Records[1].Food != 0 || profile.MinimumValue != .01 || profile.MaximumValue != .05 {
		t.Fatal("source record/default/constant lost", profile)
	}
	raw, err := json.Marshal(profile)
	if err != nil {
		t.Fatal(err)
	}
	var loaded RuntimeNativeGoods
	if err := json.Unmarshal(raw, &loaded); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		`TERRAIN_A { Gold 1 Gold 2 SpriteID 1 Probability .5 }`,
		`TERRAIN_A { Gold { 1 } SpriteID 1 Probability .5 }`,
		`TERRAIN_A { Gold 1 SpriteID 1 Probability .5 FreeResources }`,
		`TERRAIN_A { Gold 1 SpriteID 1 Probability .5 } TERRAIN_A { Gold 1 SpriteID 1 Probability .5 }`,
	} {
		if _, err := CompileNativeGoods([]byte(bad), constants); err == nil {
			t.Fatal("ambiguous source goods accepted", bad)
		}
	}
	if _, err := CompileNativeGoods(goods, []byte("MIN_GOOD_VALUE 0.01\n")); err == nil {
		t.Fatal("missing maximum became guessed value")
	}
	if _, err := CompileNativeGoods(goods, []byte("MIN_GOOD_VALUE NaN\nMAX_GOOD_VALUE 0.05\n")); err == nil {
		t.Fatal("nonfinite value bound accepted")
	}
}

func TestNativeGoodsSelectedSourceCohort(t *testing.T) {
	root := os.Getenv("CTP_ORIGINAL_AI_INSTALLATION")
	if root == "" {
		t.Skip("explicit selected source required")
	}
	directory := filepath.Join(root, "ctp2_data/default/gamedata")
	goods, err := os.ReadFile(filepath.Join(directory, "goods.txt"))
	if err != nil {
		t.Fatal(err)
	}
	constants, err := os.ReadFile(filepath.Join(directory, "Const.txt"))
	if err != nil {
		t.Fatal(err)
	}
	profile, err := CompileNativeGoods(goods, constants)
	if err != nil {
		t.Fatal(err)
	}
	if len(profile.Records) != 22 || profile.Records[0].ID != "TERRAIN_ARCTIC_MOUNTAIN_GOOD_ONE" || profile.Records[0].Gold != 1 || profile.Records[0].Food != 0 || profile.Records[0].Production != 0 || profile.MinimumValue != .01 || profile.MaximumValue != .05 {
		t.Fatal("selected original source values changed", profile)
	}
	for _, change := range [][2]string{{`"records":[`, `"records":null,"records":[`}, {`"minimum_value":0.01`, `"minimum_value":null`}, {`"source_index":0`, `"source_index":0,"source_index":1`}} {
		raw, _ := json.Marshal(profile)
		bad := strings.Replace(string(raw), change[0], change[1], 1)
		if bad == string(raw) {
			t.Fatal("bad profile fixture unchanged")
		}
		var p RuntimeNativeGoods
		if err := json.Unmarshal([]byte(bad), &p); err == nil {
			t.Fatal("malformed goods metadata admitted", change)
		}
	}
}
