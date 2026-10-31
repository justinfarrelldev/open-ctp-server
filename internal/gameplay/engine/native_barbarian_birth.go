package engine

import (
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Called only at the actual engine player birth, before any unit/city creation.
// The dormant template supplies starting discoveries, not live actor history.
func initializeNativeBarbarianBirth(state *State, runtime *rules.RuntimeRules) error {
	if runtime == nil {
		return nil
	}
	if runtime.NativeEconomy != nil && runtime.NativeEconomy.Version == rules.NativeEconomyVersionV2 {
		nation := nationForID(state, "nation-barbarian")
		if nation == nil {
			return fmt.Errorf("actual native neutral nation unavailable")
		}
		nation.NativeEconomy = nil
		nation.PeaceMovement = nil
		if err := InitializeNativeEconomyPlayer(state, state.Barbarians.PlayerID); err != nil {
			return err
		}
		if runtime.NativeReadiness != nil {
			nation.NativeEconomy.Readiness = nativeReadinessConstructorState(*state, state.Barbarians.PlayerID, nation.ID, runtime)
		}
	}
	if runtime.NativeController == nil {
		return nil
	}
	program, err := runtime.NativeController.Program()
	if err != nil {
		return err
	}
	if err := runtime.NativePersonalities.ValidateProgram(program); err != nil {
		return err
	}
	return initializeNativeBornIdentity(state, state.Barbarians.PlayerID, rules.NativeGenderMale, runtime)
}
