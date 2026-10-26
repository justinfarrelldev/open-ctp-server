// Package topology defines wrapping on the server's rectangular coordinate grid.
// CTP2's Earth shape wraps east/west, donut wraps both axes, flat wraps neither.
// Source: ctp2/ctp2_source_code/ctp2_code/ui/interface/
// spnewgamemapshapescreen.cpp::spnewgamemapshapescreen_setMapShapeIndex and
// gs/world/MapPoint.cpp::GetNeighborPosition/NormalizedDistance. Released
// userprofile.txt defaults XWrap=Yes/YWrap=No. The shape screen disables flat;
// we support neither-axis wrapping rather than reproducing that UI omission.
// This does not change storage to native CTP2's skew MapPoint coordinates.
package topology

import "fmt"

const (
	Earth = "earth"
	Donut = "donut"
	Flat  = "flat"
)

// Grid is immutable public map geometry. Coordinates remain canonical in storage
// and commands; Normalize is used only when traversing the graph.
type Grid struct {
	Shape  string `json:"shape"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

func ValidShape(shape string) bool { return shape == Earth || shape == Donut || shape == Flat }
func New(shape string, width, height int) (Grid, error) {
	g := Grid{Shape: shape, Width: width, Height: height}
	return g, g.Validate()
}
func (g Grid) Validate() error {
	if !ValidShape(g.Shape) || g.Width <= 0 || g.Height <= 0 {
		return fmt.Errorf("invalid map topology: shape=%q dimensions=%dx%d", g.Shape, g.Width, g.Height)
	}
	return nil
}
func (g Grid) WrapX() bool { return g.Shape == Earth || g.Shape == Donut }
func (g Grid) WrapY() bool { return g.Shape == Donut }

func normalize(value, size int, wrap bool) (int, bool) {
	if size <= 0 {
		return 0, false
	}
	if wrap {
		value %= size
		if value < 0 {
			value += size
		}
		return value, true
	}
	return value, value >= 0 && value < size
}
func (g Grid) Normalize(x, y int) (int, int, bool) {
	x, xok := normalize(x, g.Width, g.WrapX())
	y, yok := normalize(y, g.Height, g.WrapY())
	return x, y, xok && yok
}
func shortest(delta, size int, wrap bool) int {
	if !wrap || size <= 0 {
		return delta
	}
	delta %= size
	if delta > size/2 {
		delta -= size
	} else if delta < -size/2 {
		delta += size
	}
	return delta
}

// Delta returns the signed shortest displacement from a to b. Half-axis ties
// retain their sign, making reverse displacements consistent and deterministic.
func (g Grid) Delta(ax, ay, bx, by int) (int, int) {
	return shortest(bx-ax, g.Width, g.WrapX()), shortest(by-ay, g.Height, g.WrapY())
}

// Neighbors returns stable, unique canonical neighbors, excluding the origin.
func (g Grid) Neighbors(x, y int, cardinal bool) [][2]int {
	result := make([][2]int, 0, 8)
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 1; dy++ {
			if dx == 0 && dy == 0 || cardinal && dx != 0 && dy != 0 {
				continue
			}
			nx, ny, ok := g.Normalize(x+dx, y+dy)
			if !ok || nx == x && ny == y {
				continue
			}
			point := [2]int{nx, ny}
			duplicate := false
			for _, old := range result {
				if old == point {
					duplicate = true
					break
				}
			}
			if !duplicate {
				result = append(result, point)
			}
		}
	}
	return result
}
