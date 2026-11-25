package engine

import "math"

// Retained observer center, not a reconstruction from the current city roster.
// Old zero-distance receipts omit this field.
type nativeSourceCityCenter struct {
	X int `json:"x"`
	Y int `json:"y"`
}

func (c *nativeSourceCityCenter) UnmarshalJSON(raw []byte) error {
	var next nativeSourceCityCenter
	if err := decodePhysicalOrderObject(raw, map[string]any{"x": &next.X, "y": &next.Y}); err != nil {
		return err
	}
	*c = next
	return nil
}

// Server geometry is rectangular, not CTP2's skew ScreenPoint projection.
// Nonzero distances enter the observer estimate, never an exact map claim.
func nativeSourceCityCenterDistance(s State, goal NativeSourceGoal, center nativeSourceCityCenter) (float64, error) {
	g := s.Topology
	if g == nil || g.Validate() != nil || center.X < 0 || center.Y < 0 || goal.X < 0 || goal.Y < 0 || center.X >= g.Width || center.Y >= g.Height || goal.X >= g.Width || goal.Y >= g.Height {
		return 0, ErrNativeSourceFrameUnavailable
	}
	dx, dy := g.Delta(goal.X, goal.Y, center.X, center.Y)
	d := float64(dx)*float64(dx) + float64(dy)*float64(dy)
	if d > math.MaxInt32 {
		return 0, ErrNativeSourceFrameUnavailable
	}
	return d, nil
}
