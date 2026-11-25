package visibility

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestSourceProductionQueueVersionIsExplicitAndBaselineRemainsOwnerPrivate(t *testing.T) {
	for _, selected := range []bool{false, true} {
		t.Run(map[bool]string{false: "unselected", true: "selected"}[selected], func(t *testing.T) {
			s := productionOptionsState(t)
			s.Nations = []engine.Nation{{ID: "a"}, {ID: "b"}}
			r, err := rules.CompileRuntime(s.Rules.Definitions, s.Rules.ContentHash)
			if err != nil {
				t.Fatal(err)
			}
			if selected {
				r.ProductionQueuePolicy = &rules.RuntimeProductionQueuePolicy{Version: rules.ProductionQueuePolicyVersion, SourceSHA256: strings.Repeat("a", 64), ChangePenaltyPercent: 25}
				r.ManagementTimingVersion = rules.OriginalManagementTimingVersion
				r.ProductionTimingVersion = rules.OwnerProductionCadenceVersion
			}
			raw, hash, err := rules.CanonicalRuntimeDefinitions(r)
			if err != nil {
				t.Fatal(err)
			}
			s.Rules.Definitions = raw
			s.Rules.ContentHash = hash
			if selected {
				s.Cities[0].ProductionBaseline = &engine.ProductionTurnBaseline{Version: rules.ProductionQueuePolicyVersion, OwnerID: "a", RulesHash: hash, Turn: s.Phase.Turn, Category: engine.ProductionUnit, Stock: 271828}
			}
			before := mustStateJSON(t, s)
			for _, viewer := range []string{"a", "b"} {
				p, err := Project(s, viewer)
				if err != nil {
					t.Fatal(err)
				}
				if p.Contract.Features["source_production_queue_progress"] != selected {
					t.Fatal("selected source queue contract not explicit", viewer, p.Contract.Features)
				}
				wire := metadataWire(t, p.Rules)
				version, _ := wire["production_queue_version"].(string)
				if selected && version != rules.ProductionQueuePolicyVersion || !selected && version != "" {
					t.Fatal("wrong public queue version", wire)
				}
				encoded, err := json.Marshal(p)
				if err != nil {
					t.Fatal(err)
				}
				if bytes.Contains(encoded, []byte("production_baseline")) || bytes.Contains(encoded, []byte("271828")) {
					t.Fatal("private beginning history leaked into projection", viewer)
				}
			}
			if !bytes.Equal(before, mustStateJSON(t, s)) {
				t.Fatal("query changed baseline/state")
			}
		})
	}
}
