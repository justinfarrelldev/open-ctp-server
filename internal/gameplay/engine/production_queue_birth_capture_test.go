package engine

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestSourceQueueActualLegacyFoundingCreatesEmptyOwnedBaseline(t *testing.T) {
	s, r := productionQueueProgressFixture(t)
	tile := s.Cities[0].TileID
	s.Cities = nil
	s.Units = []Unit{{ID: "settler", OwnerID: "player-a", TileID: tile, Domain: DomainLand, Health: 10, MaxHealth: 10, Movement: 100, MaxMovement: 100, Effects: []Effect{{Kind: EffectSettler}}}}
	if err := foundCityContext(context.Background(), &s, "player-a", FoundCityPayload{UnitID: "settler", CityID: "born", Name: "New City"}, r); err != nil {
		t.Fatal(err)
	}
	if len(s.Units) != 0 || len(s.Cities) != 1 {
		t.Fatal("actual founding did not consume physical settler/create city")
	}
	p := s.Cities[0].ProductionBaseline
	if p == nil || p.Stock != 0 || p.Category != "" || p.OwnerID != "player-a" || p.Turn != s.Phase.Turn || p.RulesHash != s.Rules.ContentHash || p.Version != rules.ProductionQueuePolicyVersion {
		t.Fatal("birth invented prior stock/category/history", p)
	}
	raw, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	copy, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	copy.Cities[0].ProductionBaseline.Stock = 100
	if p.Stock != 0 {
		t.Fatal("restarted baseline aliased original")
	}
}
func TestSourceProductionCaptureAndRevoltCannotInheritOldOwnerBaseline(t *testing.T) {
	for _, revolt := range []bool{false, true} {
		t.Run(map[bool]string{false: "capture", true: "revolt"}[revolt], func(t *testing.T) {
			s := productionBaselineState(t)
			r, err := rules.CompileRuntime(s.Rules.Definitions, s.Rules.ContentHash)
			if err != nil {
				t.Fatal(err)
			}
			if revolt {
				transferRevoltingCity(&s, &s.Cities[0])
			} else {
				_, err = captureCityAt(&s, "player-b", s.Cities[0].TileID, &r)
			}
			if err != nil {
				t.Fatal(err)
			}
			if s.Cities[0].OwnerID == "player-a" || s.Cities[0].ProductionBaseline != nil {
				t.Fatal("ownership change inherited history", s.Cities[0])
			}
			city := s.Cities[0]
			p := EditProductionPayload{CityID: city.ID, Operation: "change-current", QueueVersion: rules.ProductionQueuePolicyVersion, Entries: []QueueSelection{{ItemID: "BUILDING"}}}
			if err := editProduction(&s, city.OwnerID, p, &r); err == nil {
				t.Fatal("new owner borrowed old baseline")
			}
		})
	}
}
