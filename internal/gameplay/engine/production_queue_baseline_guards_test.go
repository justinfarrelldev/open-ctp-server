package engine

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func productionBaselineState(t *testing.T) State {
	t.Helper()
	s, _ := productionQueueProgressFixture(t)
	s.Cities[0].ProductionBaseline = &ProductionTurnBaseline{Version: rules.ProductionQueuePolicyVersion, OwnerID: "player-a", RulesHash: s.Rules.ContentHash, Turn: s.Phase.Turn, Category: ProductionUnit, Stock: 75}
	return s
}
func TestProductionBaselineCannotDisappearThroughJSONEnvelope(t *testing.T) {
	s := productionBaselineState(t)
	raw, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []struct{ old, new string }{{`"production_baseline":`, `"production_baseline":null,"production_baseline":`}, {`"production_baseline":`, `"Production_Baseline":`}, {`"cities":`, `"cities":[],"cities":`}, {`"cities":`, `"Cities":`}} {
		changed := bytes.Replace(raw, []byte(bad.old), []byte(bad.new), 1)
		if bytes.Equal(changed, raw) {
			t.Fatal("missing fixture field", bad.old)
		}
		if _, err := DecodeCanonicalStateJSON(changed); err == nil {
			t.Fatal("baseline envelope discarded/aliased/overwritten", bad.new)
		}
	}
	var root map[string]json.RawMessage
	_ = json.Unmarshal(raw, &root)
	var cities []map[string]json.RawMessage
	_ = json.Unmarshal(root["cities"], &cities)
	baseline := cities[0]["production_baseline"]
	changed := bytes.Replace(raw, baseline, []byte("null"), 1)
	if _, err := DecodeCanonicalStateJSON(changed); err == nil {
		t.Fatal("baseline null erased metadata")
	}
}
