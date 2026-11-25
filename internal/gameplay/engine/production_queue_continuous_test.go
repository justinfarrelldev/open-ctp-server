package engine

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestCorrectedCurrentItemContinuousSelectionReplacesHeadAndRemainsContinuous(t *testing.T) {
	for _, kind := range []string{ProductionCapitalization, ProductionInfrastructure} {
		t.Run(kind, func(t *testing.T) {
			s, r := productionQueueProgressFixture(t)
			r.Governments = []rules.RuntimeGovernmentDefinition{{ID: "G", CapitalizationCoefficient: .5, InfrastructureCoefficient: .25}}
			raw, hash, err := rules.CanonicalRuntimeDefinitions(*r)
			if err != nil {
				t.Fatal(err)
			}
			compiled, err := rules.CompileRuntime(raw, hash)
			if err != nil {
				t.Fatal(err)
			}
			r = &compiled
			s.Rules.Definitions = raw
			s.Rules.ContentHash = hash
			s.Nations[0].GovernmentID = "G"
			s.Cities[0].ProductionBaseline = &ProductionTurnBaseline{Version: rules.ProductionQueuePolicyVersion, OwnerID: "player-a", RulesHash: hash, Turn: s.Phase.Turn, Category: ProductionUnit, Stock: 75}
			item := "CAPITALIZATION"
			if kind == ProductionInfrastructure {
				item = "INFRASTRUCTURE"
			}
			if err := editProduction(&s, "player-a", EditProductionPayload{CityID: "home", Operation: "change-current", QueueVersion: rules.ProductionQueuePolicyVersion, Entries: []QueueSelection{{ItemID: item}}}, r); err != nil {
				t.Fatal(err)
			}
			if s.Cities[0].StoredProduction != 0 || len(s.Cities[0].Queue) != 1 || s.Cities[0].Queue[0].Kind != kind {
				t.Fatal("continuous selection left stale unit head or stock", s.Cities[0])
			}
			gold, pw := s.Nations[0].Gold, s.Nations[0].PublicWorks
			for begin := 1; begin <= 2; begin++ {
				units := len(s.Units)
				if err := endOwnerProduction(&s, "player-a", r); err != nil {
					t.Fatal(err)
				}
				if err := beginOwnerProduction(&s, "player-a", r); err != nil {
					t.Fatal(err)
				}
				if len(s.Units) != units || len(s.Cities[0].Queue) != 1 || s.Cities[0].Queue[0].Kind != kind || s.Cities[0].StoredProduction != 0 || s.Cities[0].ProductionBaseline.Category != kind || s.Cities[0].ProductionBaseline.Stock != 0 {
					t.Fatal("next begin reverted to old unit/build or lost continuous mode", begin, s.Cities[0])
				}
				if kind == ProductionCapitalization && (s.Nations[0].Gold != gold+13*begin || s.Nations[0].PublicWorks != pw) {
					t.Fatal("wrong repeated ceil25*.5 gold conversion", s.Nations[0])
				}
				if kind == ProductionInfrastructure && (s.Nations[0].PublicWorks != pw+7*begin || s.Nations[0].Gold != gold) {
					t.Fatal("wrong repeated ceil25*.25 materials conversion", s.Nations[0])
				}
			}
		})
	}
}
