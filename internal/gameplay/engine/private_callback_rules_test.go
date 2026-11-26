package engine

import (
	"errors"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestReadOnlyTrialAvoidsPrivateRuleCopy(t *testing.T) {
	s := phaseTailSession(t)
	cost := func(load func(State) (*rules.RuntimeRules, error)) float64 {
		return testing.AllocsPerRun(5, func() {
			_, check, err := s.callbackTrialWithRules(load)
			if err != nil {
				t.Fatal(err)
			}
			if err = check(); err != nil {
				t.Fatal(err)
			}
		})
	}
	owned, sealed := cost(runtimeRulesForState), cost(readOnlyRuntimeForState)
	t.Logf("guarded trial %.0f -> %.0f allocations", owned, sealed)
	if sealed >= owned {
		t.Fatal("copied private runtime")
	}
}

func TestConsecutiveCallbackRunSharesOnlyVerifiedRules(t *testing.T) {
	s := phaseTailSession(t)
	graph, err := readOnlyRuntimeForState(*s.state)
	if err != nil {
		t.Fatal(err)
	}
	err = s.runOwnedCallbacks(readOnlyRuntimeForState, func(trial *nativeSourceResolutionSession) error {
		if trial.runtime != graph {
			t.Fatal("internal callbacks copied sealed runtime")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	s.runtime.OrderSchemaVersion += "rebound"
	if err = s.runOwnedCallbacks(readOnlyRuntimeForState, func(*nativeSourceResolutionSession) error { t.Fatal("ran with rebound effective rules"); return nil }); !errors.Is(err, ErrNativeSourceFrameUnavailable) {
		t.Fatal(err)
	}
}

func (s *nativeSourceResolutionSession) runOwnedCallbacks(load func(State) (*rules.RuntimeRules, error), run func(*nativeSourceResolutionSession) error) error {
	trial, unchanged, err := s.callbackTrialWithRules(load)
	if err != nil {
		return err
	}
	if err := run(trial); err != nil {
		return err
	}
	if err := unchanged(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}
