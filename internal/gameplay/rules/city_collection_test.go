package rules

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestRetailCityCollectionImportsActualWorkersAndOwnsTable(t *testing.T) {
	root := localRetailGameDataRoot(t)
	db, err := LoadRetailRulesFromDirectory(root)
	if err != nil {
		t.Fatal(err)
	}
	r := ProjectRetailRuntime(db)
	p := r.CityTerritory.Collection
	if p == nil || p.Version != SourceCityCollectionVersion || !reflect.DeepEqual(p.MaxWorkers, []int{0, 6, 18, 32, 46, 60, 60}) {
		t.Fatal("fresh retail import still center/worked-tile only", p)
	}
	raw, err := os.ReadFile(filepath.Join(root, "citysize0.txt"))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	if p.CitySizeSHA256 != hex.EncodeToString(sum[:]) {
		t.Fatal("collection not pinned to actual worker/radius source")
	}
	r.CityTerritory.Collection.MaxWorkers[1] = 999
	if db.CityTerritory.Collection.MaxWorkers[1] != 6 {
		t.Fatal("projected collection table aliased source database")
	}
}
func TestCityCollectionClosedCodecAndParentCorrespondence(t *testing.T) {
	p := RuntimeCityCollection{Version: SourceCityCollectionVersion, CitySizeSHA256: strings.Repeat("a", 64), MaxWorkers: []int{0, 6}}
	raw, _ := json.Marshal(p)
	for _, bad := range []string{strings.Replace(string(raw), SourceCityCollectionVersion, "future", 1), strings.Replace(string(raw), `"max_workers":[0,6]`, `"max_workers":null`, 1), strings.Replace(string(raw), `"max_workers":[0,6]`, `"max_workers":[null,6]`, 1), strings.Replace(string(raw), `"max_workers":[0,6]`, `"max_workers":[6,0]`, 1), strings.Replace(string(raw), `"version":`, `"Version":`, 1), strings.Replace(string(raw), `"version":`, `"version":"duplicate","version":`, 1)} {
		target := p
		before := target
		if err := json.Unmarshal([]byte(bad), &target); err == nil || !reflect.DeepEqual(target, before) {
			t.Fatal("source collection accepted missing/unknown/folded/duplicate or mutated receiver", bad, err)
		}
	}
	parent := &RuntimeCityTerritory{Version: CityTerritoryVersion, BorderIntRadius: 1, BorderSquaredRadius: 2, Sizes: []RuntimeCityInfluenceSize{{ID: "zero"}}, Collection: &p}
	if err := ValidateCityTerritory(parent); err == nil {
		t.Fatal("collection detached from physical size-table order")
	}
}
