package world

import (
	_ "embed"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
)

// Original retail map.txt, not the modified installation's continent presets.
// Changes to this data require a new generator version.
//
//go:embed data/retail-map.txt
var retailMapTable string

type geometricSettings struct {
	Continents, MinWidth, MinHeight, MaxWidth, MaxHeight, Bump, MinSub, MaxSub int
	SubSize, SubHeight                                                         float64
	Border, Faults                                                             int
	FaultLength                                                                float64
	NSBorder                                                                   int
}
type geometricMapTable struct {
	Width, Height int
	Presets       []geometricSettings
}

var retailMapTables struct {
	sync.Once
	tables []geometricMapTable
	err    error
}

func retailGeometricSettings(width, height, slider int) (geometricSettings, error) {
	retailMapTables.Do(func() { retailMapTables.tables, retailMapTables.err = parseGeometricTables(retailMapTable) })
	if retailMapTables.err != nil {
		return geometricSettings{}, retailMapTables.err
	}
	best, distance := 0, math.MaxInt
	for i, t := range retailMapTables.tables {
		d := t.Width*t.Height - width*height
		if d < 0 {
			d = -d
		}
		if d < distance {
			best, distance = i, d
		}
	}
	table := retailMapTables.tables[best]
	if slider < 0 || slider >= len(table.Presets) {
		return geometricSettings{}, fmt.Errorf("invalid continent slider")
	}
	return table.Presets[slider], nil
}

func parseGeometricTables(text string) ([]geometricMapTable, error) {
	var tokens []string
	for _, line := range strings.Split(text, "\n") {
		line, _, _ = strings.Cut(line, "#")
		tokens = append(tokens, strings.Fields(line)...)
	}
	i := 0
	take := func(want string) error {
		if i >= len(tokens) || tokens[i] != want {
			return fmt.Errorf("map.txt: expected %s at token %d", want, i)
		}
		i++
		return nil
	}
	number := func() (float64, error) {
		if i >= len(tokens) {
			return 0, fmt.Errorf("map.txt: missing number")
		}
		n, e := strconv.ParseFloat(tokens[i], 64)
		i++
		return n, e
	}
	keys := []string{"MAP_NUM_CONTINENTS", "MAP_MIN_WIDTH", "MAP_MIN_HEIGHT", "MAP_MAX_WIDTH", "MAP_MAX_HEIGHT", "MAP_BUMP_SIZE", "MAP_MIN_SUBCONTINENTS", "MAP_MAX_SUBCONTINENTS", "MAP_SUBCONTINENT_SIZE", "MAP_SUBCONTINENT_HEIGHT", "MAP_BORDER_SIZE", "MAP_FAULT_LINES", "MAP_FAULT_LENGTH", "MAP_NS_BORDER_SIZE"}
	var tables []geometricMapTable
	for i < len(tokens) {
		if err := take("MAP_SIZE"); err != nil {
			return nil, err
		}
		w, err := number()
		if err != nil {
			return nil, err
		}
		h, err := number()
		if err != nil {
			return nil, err
		}
		if err := take("{"); err != nil {
			return nil, err
		}
		table := geometricMapTable{Width: int(w), Height: int(h)}
		for i < len(tokens) && tokens[i] == "{" {
			i++
			var v [14]float64
			for n, key := range keys {
				if err := take(key); err != nil {
					return nil, err
				}
				v[n], err = number()
				if err != nil {
					return nil, err
				}
			}
			if err := take("}"); err != nil {
				return nil, err
			}
			p := geometricSettings{int(v[0]), int(v[1]), int(v[2]), int(v[3]), int(v[4]), int(v[5]), int(v[6]), int(v[7]), v[8], v[9], int(v[10]), int(v[11]), v[12], int(v[13])}
			if p.MinWidth < 1 || p.MinHeight < 1 || p.MaxWidth <= p.MinWidth || p.MaxHeight <= p.MinHeight || p.MinSub < 0 || p.MaxSub <= p.MinSub || p.SubSize <= 0 || p.SubSize >= 1 || p.SubHeight <= 0 || p.SubHeight >= 1 || p.Faults != 0 {
				return nil, fmt.Errorf("map.txt: unsupported geometric preset")
			}
			table.Presets = append(table.Presets, p)
		}
		if err := take("}"); err != nil {
			return nil, err
		}
		if table.Width < 1 || table.Height < 1 || len(table.Presets) != 11 {
			return nil, fmt.Errorf("map.txt: expected eleven continent presets")
		}
		tables = append(tables, table)
	}
	if len(tables) != 4 {
		return nil, fmt.Errorf("map.txt: expected four map sizes")
	}
	return tables, nil
}

// Source: mapgen/PlasmaGen2.cpp. Integer averages truncate toward zero; signed
// heights are saturated, not wrapped. Output sampling matches the retail plugin.
func retailPlasma2(outWidth, outHeight int, roughness float64, next func(int) int) []int {
	width, height := 2, 2
	for width < outWidth {
		width *= 2
	}
	for height < outHeight {
		height *= 2
	}
	field := make([]int, width*height)
	bigside, h, w := max(width, height), height, width
	delta := bigside
	random := func(base int) int { return max(-128, min(127, base+next(delta)-delta/2)) }
	for bigside > 1 {
		h, w = max(2, h/2), max(2, w/2)
		bigside /= 2
		for y := 0; y < height; y += h {
			for x := 0; x < width; x += w {
				y2, y3, x2, x3 := (y+h)%height, (y+h/2)%height, (x+w)%width, (x+w/2)%width
				a, b, c, d := field[y*width+x], field[y2*width+x], field[y*width+x2], field[y2*width+x2]
				field[y3*width+x3] = random((a + b + c + d) / 4)
				if y == 0 {
					field[y3*width+x] = random((a + b) / 2)
				}
				if x == 0 {
					field[y*width+x3] = random((a + c) / 2)
				}
				field[y2*width+x3] = random((b + d) / 2)
				field[y3*width+x2] = random((c + d) / 2)
			}
		}
		delta = max(1, int(float64(delta)*roughness))
	}
	result := make([]int, outWidth*outHeight)
	for y := 0; y < outHeight; y++ {
		for x := 0; x < outWidth; x++ {
			result[y*outWidth+x] = field[(height*y/outHeight)*width+width*x/outWidth]
		}
	}
	return result
}

// Source: Geometric.cpp. Fix the original center-coordinate modulo typo (world
// dimensions, not rectangle dimensions), and use wide integers for normalization
// rather than overflowing signed bytes when an entire map starts below zero.
func retailGeometric(width, height int, p geometricSettings, next func(int) int) []int {
	field := make([]int, width*height)
	used := make([]bool, len(field))
	for i := range field {
		field[i] = -127
		y := i / width
		used[i] = y < p.NSBorder || y >= height-p.NSBorder
	}
	wrap := func(n, size int) int { return (n%size + size) % size }
	circle := func(sx, sy, w, h, amount int) {
		hw, hh := float32(w)/2, float32(h)/2
		cx, cy := sx+int(hw), sy+int(hh)
		for x := sx; x < sx+w; x++ {
			xx := float32((x-cx)*(x-cx)) / (hw * hw)
			for y := sy; y < sy+h; y++ {
				if xx+float32((y-cy)*(y-cy))/(hh*hh) > 1 {
					continue
				}
				raise := 1
				if amount/4 >= 1 {
					raise = next(amount/4) + 3*amount/4
				}
				i := wrap(y, height)*width + wrap(x, width)
				field[i] = min(127, field[i]+raise)
			}
		}
	}
	var sub func(int, int, int, int, int)
	sub = func(x, y, w, h, bump int) {
		cx, cy := x+next(w), y+next(h)
		sw, sh := int(float64(w)*p.SubSize), int(float64(h)*p.SubSize)
		if sw < 1 || sh < 1 {
			return
		}
		sx, sy := wrap(cx-sw/2, width), wrap(cy-sh/2, height)
		if sw > 1 && sh > 1 && bump > 1 {
			circle(sx, sy, sw, sh, bump)
			count := next(p.MaxSub-p.MinSub) + p.MinSub
			for i := 0; i < count; i++ {
				sub(sx, sy, sw, sh, int(float64(bump)*p.SubHeight))
			}
		}
	}
	for c := 0; c < p.Continents; c++ {
		x, y, w, h := 0, 0, 0, 0
		for tries := 0; tries < 100; tries++ {
			x, y = next(width), next(height)
			w, h = next(p.MaxWidth-p.MinWidth)+p.MinWidth, next(p.MaxHeight-p.MinHeight)+p.MinHeight
			if !used[wrap(y+h/2, height)*width+wrap(x+w/2, width)] {
				break
			}
		}
		for ux := x - p.Border; ux < x+w+p.Border; ux++ {
			for uy := y - p.Border; uy < y+h+p.Border; uy++ {
				used[wrap(uy, height)*width+wrap(ux, width)] = true
			}
		}
		circle(x, y, w, h, p.Bump)
		count := next(p.MaxSub-p.MinSub) + p.MinSub
		for i := 0; i < count; i++ {
			sub(x, y, w, h, int(float64(p.Bump)*p.SubHeight))
		}
	}
	land := append([]int(nil), field...)
	lowest, highest := 127, -127
	for _, v := range field {
		if v > -127 {
			lowest = min(lowest, v)
		}
		highest = max(highest, v)
	}
	if highest < 127 {
		delta := 127 - highest
		lowest += delta
		for i := range field {
			if land[i] != -127 {
				field[i] += delta
			}
		}
	}
	for _, reverse := range []bool{false, true} {
		for yi := 0; yi < height; yi++ {
			for xi := 0; xi < width; xi++ {
				x, y, d := xi, yi, -1
				if reverse {
					x, y, d = width-xi-1, height-yi-1, 1
				}
				i := y*width + x
				if land[i] != -127 {
					continue
				}
				h := max(field[y*width+wrap(x+d, width)], field[wrap(y+d, height)*width+x]) - 1
				if h > -126 {
					h -= next((h + 127) / 2)
				}
				if h > -127 {
					h = min(h, lowest-1)
					if !reverse || field[i] < h {
						field[i] = h
					}
				}
			}
		}
	}
	for i := range field {
		if land[i] == -127 && field[i] == -127 {
			field[i] = min(lowest-1, next(max(1, (lowest+127)/2))-127)
		}
	}
	return field
}

// Source: Crater.cpp with retail pass-one settings {100,5}. Nuclear terrain
// damage is unrelated to this map-height filter.
func retailCraters(field []int, width, height int, next func(int) int) {
	for i := 0; i < 100; i++ {
		radius, cx, cy := next(5)+1, next(width), next(height)
		for dx := -radius; dx <= radius; dx++ {
			for dy := -radius; dy <= radius; dy++ {
				if dx*dx+dy*dy > radius*radius {
					continue
				}
				x, y := (cx+dx+width)%width, (cy+dy+height)%height
				index := y*width + x
				distance := math.Sqrt(float64(dx*dx + dy*dy))
				// Preserve the source's double multiplication before truncation;
				// replacing it with dx*dx+dy*dy changes crater boundary heights.
				field[index] = max(-127, field[index]-int(distance*distance)-25)
			}
		}
	}
}
