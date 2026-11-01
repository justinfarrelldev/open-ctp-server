package rules

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNativeTradeRoutesRawCaravanSourceAndClosedProfile(t *testing.T) {
	root := os.Getenv("CTP_ORIGINAL_AI_INSTALLATION")
	if root == "" {
		t.Skip("selected source required")
	}
	p, err := ImportNativeTradeRoutes(filepath.Join(root, "ctp2_data/default/gamedata"))
	if err != nil {
		t.Fatal(err)
	}
	if p.Version != NativeTradeRoutesVersion || p.CaravanCoefficient != .04 || p.Geometry != NativeTradeRoutesGeometry {
		t.Fatal("source raw caravan .04 missing", p)
	}
	raw, _ := json.Marshal(p)
	for _, bad := range []string{"null", strings.Replace(string(raw), `"caravan_coefficient":0.04`, `"caravan_coefficient":null`, 1), strings.Replace(string(raw), `"geometry":`, `"unknown":1,"geometry":`, 1)} {
		var got RuntimeNativeTradeRoutes
		if json.Unmarshal([]byte(bad), &got) == nil {
			t.Fatal("unclosed new source route profile", bad)
		}
	}
}
