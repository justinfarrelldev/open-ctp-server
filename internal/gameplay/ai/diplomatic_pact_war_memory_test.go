package ai

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Bounded memory-fold regression, not ordinary factory/CAS acceptance. Source
// BreakAgreements does not end pollution commitments; the selected engine pact
// retains its source target while the legacy untargeted profile keeps its policy.
func TestNativeDiplomaticWarMemoryPreservesSelectedPollutionPact(t *testing.T) {
	for _, selected := range []bool{false, true} {
		s := NativeDiplomaticState{Pacts: []engine.DiplomaticPact{
			{A: "a", B: "b", Kind: "pollution-pact"},
			{A: "a", B: "b", Kind: "research-pact"},
			{A: "a", B: "c", Kind: "research-pact"},
		}}
		if selected {
			s.Pacts[0].PollutionTarget = &engine.NativeDiplomaticPollutionTarget{Version: rules.NativeDiplomaticTermsVersion, Level: 0}
		}
		endNativeMemoryPactsForWar(&s, "b", "a", 7)
		if (s.Pacts[0].EndedTurn == nil) != selected || s.Pacts[1].EndedTurn == nil || *s.Pacts[1].EndedTurn != 7 || s.Pacts[2].EndedTurn != nil {
			t.Fatal("war memory disagrees with actual source/legacy pact closure", selected, s.Pacts)
		}
	}
}
