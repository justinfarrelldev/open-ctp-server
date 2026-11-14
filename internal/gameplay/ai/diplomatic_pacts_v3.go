package ai

import (
	"fmt"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

// Present ONLY under the native V3 constructor. Facts are derived from actual
// accepted pair slots/war cancellation, never a legacy treaty-label inference.
type NativeDiplomaticPactFacts struct {
	Alliance  bool `json:"alliance"`
	Military  bool `json:"military"`
	Research  bool `json:"research"`
	Pollution bool `json:"pollution"`
	Ceasefire bool `json:"ceasefire"`
}

func (f *NativeDiplomaticPactFacts) grantsPactTrust() bool {
	return f != nil && (f.Alliance || f.Military || f.Research || f.Pollution)
}
func (f *NativeDiplomaticPactFacts) excludesIncursion() bool {
	return f != nil && (f.Alliance || f.Military)
}
func nativePactFacts(rows []engine.DiplomaticPact, own, peer string) NativeDiplomaticPactFacts {
	var f NativeDiplomaticPactFacts
	a, b := own, peer
	if b < a {
		a, b = b, a
	}
	for _, p := range rows {
		if p.A != a || p.B != b || p.EndedTurn != nil {
			continue
		}
		switch p.Kind {
		case "alliance":
			f.Alliance = true
		case "military-pact":
			f.Military = true
		case "research-pact":
			f.Research = true
		case "pollution-pact":
			f.Pollution = true
		case "ceasefire":
			f.Ceasefire = true
		}
	}
	return f
}
func validateNativePactFacts(s NativeDiplomaticState) error {
	for _, peer := range s.Core.Peers {
		want := nativePactFacts(s.Pacts, s.Core.Identity.PlayerID, peer.PlayerID)
		if peer.NativePacts == nil || !reflect.DeepEqual(*peer.NativePacts, want) {
			return fmt.Errorf("native peer pacts disagree with actual accepted slots")
		}
	}
	return nil
}
func endNativeMemoryPactsForWar(s *NativeDiplomaticState, from, to string, turn int) {
	a, b := from, to
	if b < a {
		a, b = b, a
	}
	for n := range s.Pacts {
		p := &s.Pacts[n]
		if p.A == a && p.B == b && p.EndedTurn == nil {
			// The validated target exists only under the selected source-term
			// profile. Match ordinary BreakAgreements: pollution survives war.
			if p.Kind == "pollution-pact" && p.PollutionTarget != nil {
				continue
			}
			v := turn
			p.EndedTurn = &v
		}
	}
}
