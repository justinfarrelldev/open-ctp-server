package retail

import (
	"context"
	"math"
	"testing"
)

func TestEmpireBoundsSmallWrappedUnionsCoverBothWithMinimalSpan(t *testing.T) {
	// Review the intended circular union directly, not the source's wrong-axis
	// flag arithmetic. Nonempty input intervals must be contained, and no shorter
	// circular interval may contain their occupied coordinates.
	for size := 1; size <= 12; size++ {
		var axes []empireAxis
		for center := 0; center < size; center++ {
			for radius := int64(1); radius <= 3; radius++ {
				axes = append(axes, newEmpireAxis(center, size, radius, true))
			}
		}
		for _, left := range axes {
			for _, right := range axes {
				union := left.union(right, size, true)
				needed := make([]bool, size)
				for x := 0; x < size; x++ {
					needed[x] = left.contains(x, size, true) || right.contains(x, size, true)
					if needed[x] && !union.contains(x, size, true) {
						t.Fatalf("union lost source interval:size%d left%+v right%+v result%+v", size, left, right, union)
					}
				}
				minimum := size
				for start := 0; start < size; start++ {
					for length := 0; length <= size; length++ {
						candidate := empireAxis{start, length}
						covers := true
						for x, required := range needed {
							if required && !candidate.contains(x, size, true) {
								covers = false
								break
							}
						}
						if covers && length < minimum {
							minimum = length
						}
					}
				}
				if union.length != minimum {
					t.Fatalf("nonminimal observed union:size%d left%+v right%+v result%+v min%d", size, left, right, union, minimum)
				}
			}
		}
	}
}
func TestEmpireBoundsExpansionAndEnumerationRespectWorkAndIntegerBounds(t *testing.T) {
	config := AnalysisGridConfig{Width: math.MaxInt, Height: math.MaxInt, Resolution: math.MaxInt}
	extreme, err := NewEmpireBounds(config, math.MaxInt-1, math.MaxInt-1, 0)
	if err != nil {
		t.Fatal(err)
	}
	expanded, err := extreme.Expand(math.MaxInt32)
	if err != nil {
		t.Fatal(err)
	}
	x, y, known := expanded.Center()
	if !known || x < 0 || y < 0 || x >= config.Width || y >= config.Height {
		t.Fatal("extreme center overflowed public geometry")
	}
	if _, err := expanded.Cells(context.Background()); err == nil {
		t.Fatal("unbounded rectangle enumeration admitted")
	}
	for _, wrap := range []bool{false, true} {
		for size := 1; size <= 10; size++ {
			for center := 0; center < size; center++ {
				for radius := int64(0); radius <= 12; radius++ {
					axis := newEmpireAxis(center, size, radius, wrap)
					expanded := axis.expand(size, 15, wrap)
					if expanded.start != 0 || expanded.length != size {
						t.Fatalf("large expansion did not saturate:size%d wrap%v center%d radius%d =>%+v", size, wrap, center, radius, expanded)
					}
				}
			}
		}
	}
}
