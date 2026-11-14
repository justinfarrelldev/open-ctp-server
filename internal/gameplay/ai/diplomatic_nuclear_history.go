package ai

import (
	"fmt"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func foldNativeNuclearJournal(s *NativeDiplomaticState, f engine.AIDiplomaticObservation) error {
	if f.PlayerID != s.Core.Identity.PlayerID || f.FromPlayerID != f.PlayerID {
		return fmt.Errorf("foreign own nuclear journal")
	}
	if f.Native.NuclearLaunch != nil {
		s.HasLaunchedNukes = true
		return nil
	}
	a := f.Native.NuclearOutcome
	if a == nil {
		return fmt.Errorf("missing actual nuclear journal variant")
	}
	for n := range s.FollowThrough {
		m := &s.FollowThrough[n]
		if m.TargetPlayerID != a.TargetPlayerID {
			continue
		}
		original := m.Evidence.Nuclear
		if original == nil || original.Status != "pending" || original.EndedTurn != nil || a.EndedTurn == nil {
			return fmt.Errorf("nuclear outcome lacks unresolved original intent")
		}
		expected := *original
		expected.Status = a.Status
		expected.EndedTurn = a.EndedTurn
		if !reflect.DeepEqual(expected, *a) || a.Status == "launched" && !s.HasLaunchedNukes {
			return fmt.Errorf("nuclear outcome changed original birth or fabricated launch")
		}
		// Take an owned copy through the already-closed event codec; the engine/SQL
		// source remains immutable and cannot alias a future controller transition.
		copy := *a
		intent := *a.Intent
		intent.Members = append([]engine.NativeDiplomaticNuclearMember{}, a.Intent.Members...)
		copy.Intent = &intent
		end := *a.EndedTurn
		copy.EndedTurn = &end
		m.Evidence.Nuclear = &copy
		return nil
	}
	return fmt.Errorf("nuclear outcome has no actual pending source receipt")
}
