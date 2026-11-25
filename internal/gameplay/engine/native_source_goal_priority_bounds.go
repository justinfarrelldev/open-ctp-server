package engine

import "fmt"

// Bounds are decision-proof inputs, NEVER a point-valued source priority cache.
// Neither endpoint claims knowledge of an unseen foreign empire center.
type NativeSourcePriorityBounds struct {
	Min int64 `json:"min"`
	Max int64 `json:"max"`
}

func (p *NativeSourcePriorityBounds) UnmarshalJSON(raw []byte) error {
	type plain NativeSourcePriorityBounds
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	if next.Min > next.Max {
		return fmt.Errorf("reversed source priority interval")
	}
	*p = NativeSourcePriorityBounds(next)
	return nil
}

// Consumers may receive a disclosed observer planning utility, not necessarily
// an exact source priority or an interval endpoint.
func nativeSourcePriorityFloor(goal NativeSourceGoal) (int64, bool) {
	e := goal.Evaluation
	if e == nil {
		return 0, false
	}
	if e.CityDecision != nil {
		return e.CityDecision.Priority, true
	}
	if e.SettlementDecision != nil {
		return e.SettlementDecision.Priority, true
	}
	if e.Hut != nil {
		return e.Hut.Priority, true
	}
	if e.Explore != nil {
		return e.Explore.Priority, true
	}
	if e.RawPriority != nil {
		return *e.RawPriority, true
	}
	if e.PriorityBounds != nil && e.Settlement != nil && e.Unavailable != "" && e.Unavailable == nativeSourceSettlementUnavailable(*e.Settlement) {
		return e.PriorityBounds.Min, true
	}
	return 0, false
}
func nativeSourcePublicForeignSquaredBound(state State) (float64, error) {
	if state.Topology == nil {
		return 0, ErrNativeSourceFrameUnavailable
	}
	if err := state.Topology.Validate(); err != nil {
		return 0, err
	}
	// Conservative across native ScreenPoint and public geometry: no particular
	// mapping/center is invented. Squared arithmetic is checked by the kernel.
	distance := 2 * (float64(state.Topology.Width) + float64(state.Topology.Height))
	return distance * distance, nil
}
