package engine

import (
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

// Last inline section of CtpAi::BeginTurn1598–1618. Do NOT drain earlier
// global tails before Begin returns. Only the genuine source0 ROBOT takes the
// random loop; non0/human skips do not require irrelevant building capabilities.
func (s *nativeSourceResolutionSession) checkBeginSales() (bool, error) {
	_, cursor, err := s.targetCallback(NativeSourceCallbackBeginSales)
	if err != nil || cursor == nil {
		return false, err
	}
	player, known := playerByIDValue(*s.state, s.actor)
	if !known || player.NativeIndex == nil {
		return false, ErrNativeSourceFrameUnavailable
	}
	return s.finishBeginSales(*player.NativeIndex == 0 && player.Controller == ControllerAI)
}

// Shared actual below-selection body. Only checkBeginSales chooses the source0
// robot branch in production. Body tests may exercise the RNG/FIFO transaction
// on a genuine bound Begin without pretending neutral0 is first in a new game.
func (s *nativeSourceResolutionSession) finishBeginSales(selectSales bool) (bool, error) {
	_, cursor, err := s.targetCallback(NativeSourceCallbackBeginSales)
	if err != nil || cursor == nil {
		return false, err
	}
	if s.state.NativePhysicalOrderError != nil {
		return false, s.state.NativePhysicalOrderError
	}
	// This section changes ONLY the frontier and (for source0) global RNG.
	// Read-only mask kernels cannot mutate world roots; insertion/completion
	// own the frontier themselves. Avoid cloning an unrelated whole world.
	candidate := *s.state
	trial := *s
	trial.state, trial.processing = &candidate, true
	if selectSales {
		if candidate.RetailRNG != nil {
			rng := *candidate.RetailRNG
			candidate.RetailRNG = &rng
		}
		cities, err := SourceActorCityRoster(*trial.state, s.actor)
		if err != nil {
			return false, err
		}
		masks := make([]retail.BuildingSaleMask, 0, len(cities))
		for _, id := range cities {
			mask, err := nativeSourceEffectiveBuildingMask(s.ctx, *trial.state, s.actor, id, s.runtime)
			if err != nil {
				return false, err
			}
			masks = append(masks, retail.BuildingSaleMask{CityID: id, Effective: mask})
		}
		// Resolve EVERY required owned mask before the FIRST original global draw.
		selected, err := retail.SelectRandomBuildingSales(s.ctx, masks, func(bound int) (int, error) {
			if trial.state.RetailRNG == nil {
				return 0, fmt.Errorf("source sale global RNG unavailable")
			}
			return trial.state.RetailRNG.Next(bound), nil
		})
		if err != nil {
			return false, err
		}
		events := make([]NativeSourceEvent, 0, len(selected))
		for _, sale := range selected {
			events = append(events, NativeSourceEvent{Kind: NativeSourceEventSellBuilding, Actor: s.actor, SubjectID: sale.CityID, BuildingSourceIndex: sale.BuildingIndex + 1})
		}
		if err := trial.insertBatch(nativeSourceTail, events); err != nil {
			return false, err
		}
	}
	if err := trial.finishCurrentSourceEvent(); err != nil {
		return false, err
	}
	if err := s.ctx.Err(); err != nil {
		return false, err
	}
	*s.state = *trial.state
	return true, nil
}
