package retail

import (
	"context"
	"fmt"
	"math"
)

const EmpireBoundsVersion = "ctp2-observed-empire-bounds-v1"

type empireAxis struct{ start, length int }

// EmpireBounds stores only an actor's observed/historical public-coordinate
// extent. It has no foreign centers or canonical map handle. Intervals are
// half-open as in source GetMaxRows/GetMaxCols, with explicit zero-size anchors.
type EmpireBounds struct {
	config      AnalysisGridConfig
	x, y        empireAxis
	initialized bool
}
type EmpireBoundsCheckpoint struct {
	Version     string             `json:"version"`
	Grid        AnalysisGridConfig `json:"grid"`
	Initialized bool               `json:"initialized"`
	XStart      int                `json:"x_start"`
	XLength     int                `json:"x_length"`
	YStart      int                `json:"y_start"`
	YLength     int                `json:"y_length"`
}

func NewEmpireBounds(config AnalysisGridConfig, x, y int, radius int64) (*EmpireBounds, error) {
	if _, _, err := analysisGridDimensions(config); err != nil {
		return nil, err
	}
	if radius < 0 || radius > math.MaxInt32 || x < 0 || y < 0 || x >= config.Width || y >= config.Height {
		return nil, fmt.Errorf("invalid empire bound center/radius")
	}
	return &EmpireBounds{config: config, x: newEmpireAxis(x, config.Width, radius, config.WrapX), y: newEmpireAxis(y, config.Height, radius, config.WrapY), initialized: true}, nil
}
func newEmpireAxis(center, size int, radius int64, wrap bool) empireAxis {
	if wrap {
		if radius*2 >= int64(size) {
			return empireAxis{length: size}
		}
		start := int64(center) - radius
		if start < 0 {
			start += int64(size)
		}
		return empireAxis{int(start), int(radius * 2)}
	}
	start := max(int64(0), int64(center)-radius)
	end := int64(center) + min(radius, int64(size-center))
	return empireAxis{int(start), int(end - start)}
}
func (a empireAxis) expand(size int, distance int64, wrap bool) empireAxis {
	if a.length == size {
		return a
	}
	if wrap {
		gap := int64(size - a.length)
		if distance >= gap/2+gap%2 {
			return empireAxis{length: size}
		}
		start := int64(a.start) - distance
		if start < 0 {
			start += int64(size)
		}
		return empireAxis{int(start), a.length + int(distance*2)}
	}
	start := max(int64(0), int64(a.start)-distance)
	end := a.start + a.length
	high := int64(end) + min(distance, int64(size-end))
	return empireAxis{int(start), int(high - start)}
}
func (b *EmpireBounds) Expand(distance int64) (*EmpireBounds, error) {
	if b == nil || !b.initialized || distance < 0 || distance > math.MaxInt32 {
		return nil, fmt.Errorf("invalid/uninitialized empire expansion")
	}
	next := *b
	next.x = b.x.expand(b.config.Width, distance, b.config.WrapX)
	next.y = b.y.expand(b.config.Height, distance, b.config.WrapY)
	return &next, nil
}
func empireForward(start, end, size int) int {
	if end >= start {
		return end - start
	}
	return size - start + end
}
func (a empireAxis) union(other empireAxis, size int, wrap bool) empireAxis {
	if !wrap {
		start := min(a.start, other.start)
		end := max(a.start+a.length, other.start+other.length)
		return empireAxis{start, end - start}
	}
	if a.length == size || other.length == size {
		return empireAxis{length: size}
	}
	cover := func(first, second empireAxis) empireAxis {
		offset := empireForward(first.start, second.start, size)
		if second.length >= size-offset {
			return empireAxis{length: size}
		}
		length := max(first.length, offset+second.length)
		if length == size {
			return empireAxis{length: size}
		}
		return empireAxis{first.start, length}
	}
	anchored, alternative := cover(a, other), cover(other, a)
	// Equal expansions retain the existing/history anchor, giving an explicit
	// portable tie instead of depending on malformed source wrap flags.
	if alternative.length < anchored.length {
		return alternative
	}
	return anchored
}
func (b *EmpireBounds) Union(other *EmpireBounds) (*EmpireBounds, error) {
	if b == nil || other == nil || !b.initialized || !other.initialized || b.config.Width != other.config.Width || b.config.Height != other.config.Height || b.config.WrapX != other.config.WrapX || b.config.WrapY != other.config.WrapY {
		return nil, fmt.Errorf("incompatible/uninitialized empire bounds")
	}
	next := *b
	next.x = b.x.union(other.x, b.config.Width, b.config.WrapX)
	next.y = b.y.union(other.y, b.config.Height, b.config.WrapY)
	return &next, nil
}
func (a empireAxis) contains(value, size int, wrap bool) bool {
	if value < 0 || value >= size || a.length == 0 {
		return false
	}
	if !wrap {
		return value >= a.start && value-a.start < a.length
	}
	return empireForward(a.start, value, size) < a.length
}
func (b *EmpireBounds) Contains(x, y int) bool {
	return b != nil && b.initialized && b.x.contains(x, b.config.Width, b.config.WrapX) && b.y.contains(y, b.config.Height, b.config.WrapY)
}
func empireAxisOffset(a empireAxis, offset, size int) int {
	gap := size - a.start
	if offset >= gap {
		return offset - gap
	}
	return a.start + offset
}
func (b *EmpireBounds) Center() (int, int, bool) {
	if b == nil || !b.initialized {
		return 0, 0, false
	}
	return empireAxisOffset(b.x, b.x.length/2, b.config.Width), empireAxisOffset(b.y, b.y.length/2, b.config.Height), true
}
func (b *EmpireBounds) Cells(ctx context.Context) ([][2]int, error) {
	if ctx == nil {
		return nil, fmt.Errorf("empire enumeration requires context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if b == nil || !b.initialized || b.x.length == 0 || b.y.length == 0 {
		return nil, nil
	}
	if b.x.length > MaxAnalysisGridCells/b.y.length {
		return nil, fmt.Errorf("empire rectangle exceeds enumeration bound")
	}
	result := make([][2]int, 0, b.x.length*b.y.length)
	for row := 0; row < b.y.length; row++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		y := empireAxisOffset(b.y, row, b.config.Height)
		for column := 0; column < b.x.length; column++ {
			if column&1023 == 0 {
				if err := ctx.Err(); err != nil {
					return nil, err
				}
			}
			result = append(result, [2]int{empireAxisOffset(b.x, column, b.config.Width), y})
		}
	}
	return result, nil
}
func (b *EmpireBounds) Checkpoint() EmpireBoundsCheckpoint {
	checkpoint := EmpireBoundsCheckpoint{Version: EmpireBoundsVersion}
	if b == nil || !b.initialized {
		return checkpoint
	}
	checkpoint.Grid = b.config
	checkpoint.Initialized = true
	checkpoint.XStart = b.x.start
	checkpoint.XLength = b.x.length
	checkpoint.YStart = b.y.start
	checkpoint.YLength = b.y.length
	return checkpoint
}
func RestoreEmpireBounds(checkpoint EmpireBoundsCheckpoint) (*EmpireBounds, error) {
	if checkpoint.Version != EmpireBoundsVersion {
		return nil, fmt.Errorf("unsupported empire bounds checkpoint")
	}
	if !checkpoint.Initialized {
		if checkpoint.Grid != (AnalysisGridConfig{}) || checkpoint.XStart != 0 || checkpoint.XLength != 0 || checkpoint.YStart != 0 || checkpoint.YLength != 0 {
			return nil, fmt.Errorf("uninitialized empire checkpoint contains bounds")
		}
		return nil, nil
	}
	if _, _, err := analysisGridDimensions(checkpoint.Grid); err != nil {
		return nil, err
	}
	axisValid := func(start, length, size int, wrap bool) bool {
		if start < 0 || start >= size || length < 0 || length > size {
			return false
		}
		if wrap {
			return length != size || start == 0
		}
		return length <= size-start
	}
	config := checkpoint.Grid
	if !axisValid(checkpoint.XStart, checkpoint.XLength, config.Width, config.WrapX) || !axisValid(checkpoint.YStart, checkpoint.YLength, config.Height, config.WrapY) {
		return nil, fmt.Errorf("malformed empire axis interval")
	}
	return &EmpireBounds{config: config, x: empireAxis{checkpoint.XStart, checkpoint.XLength}, y: empireAxis{checkpoint.YStart, checkpoint.YLength}, initialized: true}, nil
}
