package ai

import (
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func validateOwnedObservedHealthProfile(profile string, unit visibility.UnitProjection) error {
	if profile == "" {
		if unit.NativeHealth != nil {
			return fmt.Errorf("unselected observed native HP")
		}
		_, err := ownedObservedUnitHealth(unit)
		return err
	}
	if profile != rules.NativeUnitHealthVersion || unit.NativeHealth == nil || unit.ExactHealth != nil {
		return engine.ErrNativeUnitHealthUnavailable
	}
	_, err := ownedObservedUnitHealth(unit)
	return err
}
func ownedObservedUnitHealth(unit visibility.UnitProjection) (float64, error) {
	if unit.ExactHealth != nil {
		return engine.CurrentLegacyCellHealth(engine.Unit{ExactHealth: unit.ExactHealth, NativeHealth: unit.NativeHealth, Health: unit.Health, MaxHealth: unit.MaxHealth})
	}
	if unit.NativeHealth == nil {
		return float64(unit.Health), nil
	}
	current, err := engine.CurrentUnitHealth(engine.Unit{NativeHealth: unit.NativeHealth})
	if err != nil {
		return 0, err
	}
	if unit.Health != int(math.Ceil(current)) {
		return 0, fmt.Errorf("owned HP compatibility mirror diverged")
	}
	return current, nil
}
