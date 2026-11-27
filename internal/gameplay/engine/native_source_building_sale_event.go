package engine

import (
	"fmt"
	"math"
)

// CityEvent::SellBuilding630 executes only the actual current typed event in
// its private processing session. Its eventual city's CURRENT owner is ordinary
// mechanical argument resolution, not relabeling a controller or AI submission.
func (s *nativeSourceResolutionSession) runBuildingSaleEvent() error {
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing || s.state.NativePhysicalOrderError != nil {
		return ErrNativeSourceFrameUnavailable
	}
	frontier := s.state.NativeSourceTurn.Events
	event := frontier.Current
	if event == nil || event.Kind != NativeSourceEventSellBuilding || event.Actor != s.actor || frontier.SelectedActor != s.actor || frontier.Pause != "" {
		return ErrNativeSourceFrameUnavailable
	}
	if _, err := CurrentNativeSourceCallbackReference(*s.state, s.actor, NativeSourceCallbackSellBuilding); err != nil {
		return err
	}
	if s.state.NativeSourceTurn.Generation == math.MaxUint64 || frontier.Consumed == math.MaxUint64 {
		return fmt.Errorf("source building sale completion exhausted")
	}
	trial, err := s.cloneTrial()
	if err != nil {
		return err
	}
	city, known := cityByID(*trial.state, event.SubjectID)
	if known {
		if city.NativeEconomy == nil {
			return ErrNativeEconomyUnavailable
		}
		if err := validateNativeCityEconomy(*trial.state, *city, s.runtime); err != nil {
			return err
		}
		id := s.runtime.NativeEconomy.Buildings[event.BuildingSourceIndex-1].ID
		actual := false
		for _, building := range city.Buildings {
			if building.ID == id {
				actual = true
				break
			}
		}
		sold := city.NativeEconomy.ManualSaleTurn != nil && *city.NativeEconomy.ManualSaleTurn == trial.state.Phase.Turn
		// Missing actual bit (including wonder-only grant), destroyed city and an
		// earlier same-turn voluntary sale are expected source no-ops, never rerolls.
		if actual && !sold {
			if err := sellNativeBuilding(trial.state, city.OwnerID, SellBuildingPayload{CityID: city.ID, BuildingID: id}); err != nil {
				return err
			}
		}
	}
	if err := s.pollContext(); err != nil {
		return err
	}
	if err := trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err := s.pollContext(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}
