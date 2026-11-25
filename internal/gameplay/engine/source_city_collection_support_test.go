package engine

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestSourceCollectionDeductsReadinessBeforePublicWorksInSharedRateAndAccrual(t *testing.T) {
	s, r := sourceCollectionFixture(t)
	r.ProductionTimingVersion = rules.OwnerProductionCadenceVersion
	r.ManagementTimingVersion = rules.OriginalManagementTimingVersion
	raw, hash, err := rules.CanonicalRuntimeDefinitions(*r)
	if err != nil {
		t.Fatal(err)
	}
	s.Rules.Definitions, s.Rules.ContentHash = raw, hash
	publicWorks := 20
	s.Nations[0].PublicWorksPercent = &publicWorks
	s.Units = append(s.Units, Unit{ID: "garrison", OwnerID: "player-a", TileID: "site", Domain: DomainLand, Health: 10, MaxHealth: 10, ShieldHunger: 11})

	i, err := NewInspector(s)
	if err != nil {
		t.Fatal(err)
	}
	// 75 collected - 11 readiness = 64. Materials truncate to 12, leaving 52 for the queue.
	p := i.Production("home", "player-a")
	if p.Rate == nil || *p.Rate != 52 || p.Turns == nil || *p.Turns != 9 {
		t.Fatalf("queue estimate = %+v; want rate 52 and 9 turns", p)
	}
	next, err := RecalculateRound(s)
	if err != nil {
		t.Fatal(err)
	}
	if next.Cities[0].StoredProduction != 0 {
		t.Fatal("annual collection built outside the owner-begin boundary")
	}
	if err := beginOwnerProduction(&next, "player-a", r); err != nil {
		t.Fatal(err)
	}
	if next.Cities[0].StoredProduction != 52 || next.Nations[0].PublicWorks-s.Nations[0].PublicWorks != 12 || next.Cities[0].Yields.Production != 64 {
		t.Fatalf("actual stock/PW/production = %d/%d/%d; want 52/12/64", next.Cities[0].StoredProduction, next.Nations[0].PublicWorks-s.Nations[0].PublicWorks, next.Cities[0].Yields.Production)
	}
}
