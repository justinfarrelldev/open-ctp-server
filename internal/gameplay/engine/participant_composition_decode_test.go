package engine

import (
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"reflect"
	"strings"
	"testing"
)

func TestParticipantGenesisCompositionRead(t *testing.T) {
	type plain NativeParticipantGenesis
	ref := func(raw []byte) (plain, error) {
		var p plain
		if e := decodeNativeGenesisObject(raw, &p); e != nil {
			return p, e
		}
		return p, validateNativeParticipantCompositionJSON(raw, "initial_strategy")
	}
	strategy := rules.OriginalAIRetainedStrategy{Version: rules.OriginalAIRetainedStrategyVersion, CatalogHash: strings.Repeat("a", 64), Base: `quoted,}[]`, Overlays: []string{}}
	raw, e := json.Marshal(NativeParticipantGenesis{InitialStrategy: strategy})
	if e != nil {
		t.Fatal(e)
	}
	baseline := testing.AllocsPerRun(20, func() {
		if _, e := ref(raw); e != nil {
			t.Fatal(e)
		}
	})
	cost := testing.AllocsPerRun(20, func() {
		var p NativeParticipantGenesis
		if e := p.UnmarshalJSON(raw); e != nil {
			t.Fatal(e)
		}
	})
	if cost >= baseline {
		t.Fatalf("actual %.0f allocations, legacy %.0f", cost, baseline)
	}
	for _, pair := range [][2]string{{"none", "none"}, {`"base":`, `"ba\u0073e":`}, {`"initial_strategy":`, `"initial_strateg\u0079":`}, {`"overlays":[]`, `"overlays":null`}, {`"base":`, `"extra":0,"base":`}, {`"base":`, `"base":"earlier","base":`}, {`"overlays":[]`, `"overlays":["dup","Dup"]`}} {
		b := []byte(strings.Replace(string(raw), pair[0], pair[1], 1))
		var p NativeParticipantGenesis
		err := p.UnmarshalJSON(b)
		want, old := ref(b)
		if (err == nil) != (old == nil) || err != nil && err.Error() != old.Error() || err == nil && !reflect.DeepEqual(plain(p), want) {
			t.Fatalf("%s: %v vs %v", b, err, old)
		}
	}
}
