package engine

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestOwnedFiscalRatesQuoteUsesActualSharedCapAndKeepsMissingVersusZero(t *testing.T) {
	state, inspector := playerBuildFixture(t, func(s *State, r *rules.RuntimeRules) {
		cap := 50
		r.Governments = []rules.RuntimeGovernmentDefinition{{ID: "g1", MaxSciencePercent: &cap, Fiscal: &rules.RuntimeGovernmentFiscal{Version: rules.OriginalGovernmentFiscalVersion, MaxScienceRate: 0.5}}}
		zero, ten := 0, 10
		s.Nations[0].SciencePercent = &zero
		s.Nations[0].PublicWorksPercent = &ten
		s.Nations[0].Effects = []Effect{{ID: "govcap", Kind: EffectMaxSciencePercent, Value: 50}}
	})
	quote := inspector.OwnFiscalRates("player-a")
	if quote == nil || quote.PlayerID != "player-a" || quote.Revision != state.Revision || quote.Turn != state.Phase.Turn || quote.SciencePercent == nil || *quote.SciencePercent != 0 || quote.PublicWorksPercent == nil || *quote.PublicWorksPercent != 10 || quote.MaxSciencePercent == nil || *quote.MaxSciencePercent != 50 {
		t.Fatal("actual shared fiscal quote missing current zero/cap/owner binding", quote)
	}
	*quote.SciencePercent = 99
	again := inspector.OwnFiscalRates("player-a")
	if *again.SciencePercent != 0 {
		t.Fatal("fiscal quote aliases canonical tax")
	}
	if unknown := inspector.OwnFiscalRates("missing"); unknown != nil {
		t.Fatal("unknown actor got native quote")
	}
	state.Nations[0].SciencePercent = nil
	state.Nations[0].PublicWorksPercent = nil
	state.Nations[0].Effects = nil
	changed, err := NewInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	q := changed.OwnFiscalRates("player-a")
	if q == nil || q.SciencePercent != nil || q.PublicWorksPercent != nil || q.MaxSciencePercent != nil {
		t.Fatal("absent current fields/effective cap mismatch became native defaults", q)
	}
}
func TestOwnedFiscalRatesFractionalNativeCapCannotBeCertifiedByRoundedOrdinaryLimit(t *testing.T) {
	_, inspector := playerBuildFixture(t, func(s *State, r *rules.RuntimeRules) {
		cap := 33
		r.Governments = []rules.RuntimeGovernmentDefinition{{ID: "g1", MaxSciencePercent: &cap, Fiscal: &rules.RuntimeGovernmentFiscal{Version: rules.OriginalGovernmentFiscalVersion, MaxScienceRate: 0.333}}}
		s.Nations[0].Effects = []Effect{{ID: "cap", Kind: EffectMaxSciencePercent, Value: 33}}
	})
	quote := inspector.OwnFiscalRates("player-a")
	if quote == nil || quote.MaxSciencePercent != nil {
		t.Fatal("rounded33 certified as source33.3 percent")
	}
}
