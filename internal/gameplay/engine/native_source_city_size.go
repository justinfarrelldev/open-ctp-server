package engine

import (
	"math"
)

func (s *nativeSourceResolutionSession) adjustOrCollectMakePopCity(cityID string, oldPopulation int) error {
	city, ok := cityByID(*s.state, cityID)
	if !ok || city.NativeEconomy == nil {
		return ErrNativeEconomyUnavailable
	}
	if city.NativeEconomy.Size != nil {
		return s.adjustMakePopCitySize(cityID, oldPopulation)
	}
	// Existing stable-positive subset needs no size/vision effect. Never promote
	// its absent history into known source flags or allow a new size branch.
	oldIndex := nativeSizeIndex(s.runtime.NativeEconomy, oldPopulation)
	nextIndex := nativeSizeIndex(s.runtime.NativeEconomy, city.Population)
	if nextIndex == 0 || oldIndex != nextIndex {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	inspector, err := newNativeEconomicInspectorContext(s.ctx, *s.state, s.runtime, nil)
	if err != nil {
		return err
	}
	city.NativeEconomy.Goods, err = inspector.collectGoodsAtRadius(s.ctx, *city, s.runtime.NativeEconomy.Sizes[nextIndex].IntRadius)
	return err
}

// One actual ChangePopulation/ChangeSpecialists AdjustSizeIndices operation in
// the already-owned MakePop trial. It emits data events, never completed tails.
func (s *nativeSourceResolutionSession) adjustMakePopCitySize(cityID string, oldPopulation int) error {
	if err := s.check(); err != nil {
		return err
	}
	city, ok := cityByID(*s.state, cityID)
	if !ok || city.NativeEconomy == nil || city.NativeEconomy.Size == nil || !s.processing {
		return ErrNativeEconomyUnavailable
	}
	p := city.NativeEconomy.Size
	if err := validateNativeCitySizeValue(p); err != nil {
		return err
	}
	if p.Index != nativeSizeIndex(s.runtime.NativeEconomy, oldPopulation) {
		return ErrNativeEconomyUnavailable
	}
	oldVision := -1.0
	if p.VisionAdded {
		if p.VisionRadius != s.runtime.NativeEconomy.Sizes[p.Index].VisionRadius {
			return ErrNativeEconomyUnavailable
		}
		oldVision = p.VisionRadius
	}
	plan, err := prepareNativeCityInfluenceTransition(s.ctx, *s.state, *city, oldPopulation, city.Population, s.runtime)
	if err != nil {
		return err
	}
	nextIndex := nativeSizeIndex(s.runtime.NativeEconomy, city.Population)
	nextRadius := s.runtime.NativeEconomy.Sizes[nextIndex].VisionRadius
	if math.IsNaN(nextRadius) || math.IsInf(nextRadius, 0) || nextRadius < 0 || nextRadius > 64 {
		return ErrNativeEconomyUnavailable
	}
	if plan.TailRequired {
		if err := s.insert(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventCityInfluenceChanged, Actor: s.actor, SubjectID: city.ID, CitySizeDelta: plan.SizeDelta}); err != nil {
			return err
		}
	}
	p.Index = nextIndex
	if plan.TailRequired && oldVision != nextRadius {
		// RemoveOldUnitVision clears the source flag; AddUnitVision then sets it
		// once. Shared counted sight replaces the old source footprint atomically.
		p.VisionAdded = true
		p.VisionRadius = nextRadius
		if err := addNativeCityVisionExploration(s.ctx, s.state, *city); err != nil {
			return err
		}
	}
	s.state.Tiles = plan.Tiles
	inspector, err := newNativeEconomicInspectorContext(s.ctx, *s.state, s.runtime, nil)
	if err != nil {
		return err
	}
	city.NativeEconomy.Goods, err = inspector.collectGoodsAtRadius(s.ctx, *city, s.runtime.NativeEconomy.Sizes[nextIndex].IntRadius)
	return err
}
