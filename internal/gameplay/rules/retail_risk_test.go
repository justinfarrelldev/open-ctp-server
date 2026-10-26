package rules

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestRetailRiskProfilesMatchUnmodifiedOriginalData(t *testing.T) {
	profiles, err := RetailRiskProfiles()
	if err != nil {
		t.Fatal(err)
	}
	if len(profiles) != 4 {
		t.Fatal("expected four original risks")
	}
	for n, p := range profiles {
		if p.BarbarianChanceBPS != []int{0, 400, 600, 1000}[n] || p.MaxHutBarbarians != []int{0, 3, 4, 4}[n] || p.MaxSpontaneousBarbarians != []int{0, 2, 2, 2}[n] || p.FirstTurn != 20 || p.LastTurn != 350 {
			t.Fatalf("risk %d does not match base CTP2: %+v", n, p)
		}
	}
	if root := os.Getenv("CTPCLIENT"); root != "" {
		raw, err := os.ReadFile(filepath.Join(root, "ctp2", "ctp2_data", "default", "gamedata", "risks.txt"))
		if err != nil {
			t.Fatal(err)
		}
		original, err := ParseRetailRisks(raw)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(profiles, original) {
			t.Fatal("risk rules differ from original retail installation")
		}
	}
}
