package engine

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Controlled actual engine economy experiment, NOT a reconstructed239save:
// fixed45shields/44grossgold, no support/crime/modifiers. Initialized ordinary
// wage0 costs4 per citizen, leaving40taxable gold; only initialization differs.
func TestInitialFiscalDefaultsCauseActualGoldAndPublicWorksAccrual(t *testing.T) {
	state, r := initialFiscalFixture(t)
	for n := range r.Governments {
		g := &r.Governments[n]
		g.Fiscal.MaxScienceRate = .6
		g.MaxSciencePercent = newNativeConstructorInt(60)
		g.PublicWorksBonus = 0
		g.GoldPercent = 0
		g.WorkdayExpectation = 0
		g.WagesExpectation = 0
		g.RationsExpectation = 0
	}
	if len(r.Units) == 0 {
		t.Fatal("controlled fixture needs a declared production target")
	}
	target := r.Units[0].ID
	r.Units[0].ProductionCost = 10000
	r.PlayerFiscalInitialization.PublicWorksPercent = 20
	r.Movement = rules.RuntimeMovement{Configured: true, PolicyConfigured: true, CityCenterYieldVersion: rules.AdditiveCityCenterYieldVersion, Terrains: []rules.RuntimeTerrain{{ID: TerrainPlains, Domains: []string{DomainLand}, Cost: 1, Food: 2, Production: 45, Gold: 44}}}
	for n := range state.Nations {
		state.Nations[n].Gold = 100
		state.Nations[n].PublicWorks = 0
		state.Nations[n].Effects = nil
	}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	initialized, err := InitializePlayerFiscalState(state)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name        string
		state       State
		gold, works int
	}{{"missing-defaults", state, 100, 0}, {"initialized", initialized, 116, 9}} {
		t.Run(test.name, func(t *testing.T) {
			s := test.state
			s.Units = nil
			s.Cities = []City{{ID: "home", OwnerID: "player-a", TileID: "a", Population: 1, Queue: []ProductionItem{{ID: target, Kind: ProductionUnit, Cost: 10000}}}}
			result, err := RecalculateRound(s)
			if err != nil {
				t.Fatal(err)
			}
			if err := advanceTreasury(&result, &r); err != nil {
				t.Fatal(err)
			}
			nation := nationForID(&result, "nation-a")
			if nation == nil || nation.Gold != test.gold || nation.PublicWorks != test.works {
				t.Fatal("controlled actual fiscal accrual differs", nation, result.Cities, test.gold, test.works)
			}
			raw, err := CanonicalStateJSON(result)
			if err != nil {
				t.Fatal(err)
			}
			restored, err := DecodeCanonicalStateJSON(raw)
			if err != nil {
				t.Fatal(err)
			}
			again, err := RecalculateRound(restored)
			if err != nil {
				t.Fatal(err)
			}
			n := nationForID(&again, "nation-a")
			if n.Gold != test.gold || n.PublicWorks != test.works {
				t.Fatal("restarted same round accrued twice", n)
			}
		})
	}
}
