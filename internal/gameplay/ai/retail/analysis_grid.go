package retail

import (
	"context"
	"fmt"
	"math"
)

const MaxAnalysisGridCells = 1 << 20

// Work counts the eight neighbor visits per cell per cycle, not map revisions.
const MaxAnalysisGridWork = 1 << 25

type AnalysisGridConfig struct {
	Width, Height, Resolution int
	WrapX, WrapY              bool
}
type AnalysisGridSeed struct {
	X, Y  int
	Value int64
}
type AnalysisGridStats struct {
	Total, SeedCount, SeedMinimum, SeedMaximum, Maximum int64
	HasSeeds                                            bool
}

// AnalysisGrid is immutable spatial influence over public rectangular geometry,
// not a terrain/visibility oracle. The API has no canonical-world access. Current
// server coordinates remain pinned; native rc2xy conversion is not implied.
type AnalysisGrid struct {
	config        AnalysisGridConfig
	width, height int
	values        []int64
	stats         AnalysisGridStats
}

func analysisGridDimensions(config AnalysisGridConfig) (int, int, error) {
	if config.Width <= 0 || config.Height <= 0 || config.Resolution <= 0 {
		return 0, 0, fmt.Errorf("invalid analysis grid dimensions/resolution")
	}
	ceil := func(size int) int {
		quotient := size / config.Resolution
		if size%config.Resolution != 0 {
			quotient++
		}
		return quotient
	}
	width, height := ceil(config.Width), ceil(config.Height)
	if width > MaxAnalysisGridCells || height > MaxAnalysisGridCells/width {
		return 0, 0, fmt.Errorf("analysis grid exceeds cell bound")
	}
	return width, height, nil
}

// ValidateAnalysisGridConfig checks the identical cell bound without allocating
// dense fields for sparse DTO producers that only need public geometry admission.
func ValidateAnalysisGridConfig(config AnalysisGridConfig) error {
	_, _, err := analysisGridDimensions(config)
	return err
}
func NewAnalysisGrid(config AnalysisGridConfig, seeds []AnalysisGridSeed) (*AnalysisGrid, error) {
	if len(seeds) > MaxAnalysisGridCells {
		return nil, fmt.Errorf("analysis grid exceeds seed bound")
	}
	width, height, err := analysisGridDimensions(config)
	if err != nil {
		return nil, err
	}
	grid := &AnalysisGrid{config: config, width: width, height: height, values: make([]int64, width*height)}
	for _, seed := range seeds {
		if seed.X < 0 || seed.Y < 0 || seed.X >= config.Width || seed.Y >= config.Height || seed.Value < 0 || seed.Value > math.MaxInt32 {
			return nil, fmt.Errorf("invalid analysis grid seed")
		}
		index := (seed.Y/config.Resolution)*width + seed.X/config.Resolution
		if grid.values[index] > math.MaxInt32-seed.Value {
			return nil, fmt.Errorf("analysis grid cell exceeds source integer range")
		}
		grid.values[index] += seed.Value
		grid.stats.Total += seed.Value // bounded seeds/cells and sint32 values fit int64
		grid.stats.SeedCount++
		if !grid.stats.HasSeeds || seed.Value < grid.stats.SeedMinimum {
			grid.stats.SeedMinimum = seed.Value
		}
		if seed.Value > grid.stats.SeedMaximum {
			grid.stats.SeedMaximum = seed.Value
		}
		grid.stats.HasSeeds = true
		grid.stats.Maximum = max(grid.stats.Maximum, grid.values[index])
	}
	return grid, nil
}
func (g *AnalysisGrid) Config() AnalysisGridConfig {
	if g == nil {
		return AnalysisGridConfig{}
	}
	return g.config
}
func (g *AnalysisGrid) Stats() AnalysisGridStats {
	if g == nil {
		return AnalysisGridStats{}
	}
	return g.stats
}
func (g *AnalysisGrid) Values() []int64 {
	if g == nil {
		return nil
	}
	return append([]int64(nil), g.values...)
}
func (g *AnalysisGrid) At(x, y int) (int64, bool) {
	if g == nil || x < 0 || y < 0 || x >= g.config.Width || y >= g.config.Height {
		return 0, false
	}
	return g.values[(y/g.config.Resolution)*g.width+x/g.config.Resolution], true
}
func gridCoordinate(value, size int, wrap bool) (int, bool) {
	if value < 0 {
		if !wrap {
			return 0, false
		}
		return size - 1, true
	}
	if value >= size {
		if !wrap {
			return 0, false
		}
		return 0, true
	}
	return value, true
}

// Relax preserves active MapGrid<sint32>::Relax's maximum-over-eight stencil
// and separate double then float32 truncations. AI-016 corrects phantom cells,
// unsupported wrap axes, zero dimensions and shared global scratch lifetime.
func (g *AnalysisGrid) Relax(ctx context.Context, cycles int, coefficient float32) (*AnalysisGrid, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if g == nil || len(g.values) == 0 || g.width <= 0 || g.height <= 0 || cycles < 0 || math.IsNaN(float64(coefficient)) || math.IsInf(float64(coefficient), 0) || coefficient < 0 || coefficient > 1 {
		return nil, fmt.Errorf("invalid analysis relaxation")
	}
	if cycles > MaxAnalysisGridWork/(len(g.values)*8) {
		return nil, fmt.Errorf("analysis relaxation exceeds work bound")
	}
	next := *g
	next.values = append([]int64(nil), g.values...)
	if cycles == 0 {
		return &next, nil
	}
	scratch := make([]int64, len(next.values))
	from, to := next.values, scratch
	for cycle := 0; cycle < cycles; cycle++ {
		for y := 0; y < g.height; y++ {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			for x := 0; x < g.width; x++ {
				if x&1023 == 0 {
					if err := ctx.Err(); err != nil {
						return nil, err
					}
				}
				adjacent := int64(0)
				for dy := -1; dy <= 1; dy++ {
					ny, yok := gridCoordinate(y+dy, g.height, g.config.WrapY)
					if !yok {
						continue
					}
					for dx := -1; dx <= 1; dx++ {
						if dx == 0 && dy == 0 {
							continue
						}
						nx, xok := gridCoordinate(x+dx, g.width, g.config.WrapX)
						if !xok {
							continue
						}
						adjacent = max(adjacent, from[ny*g.width+nx])
					}
				}
				diagonal := int64(float64(adjacent) * .41)
				attenuated := int64(float32(float32(diagonal) * coefficient))
				index := y*g.width + x
				to[index] = max(from[index], attenuated)
			}
		}
		from, to = to, from
	}
	next.values = from
	// The maximum is unchanged: nonnegative attenuation <=1 never exceeds the
	// existing maximum, and every cell retains its own old value.
	return &next, nil
}
