package engine

import (
	"encoding/binary"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Store exact Go ints (including malformed coordinates) and arbitrary ID bytes.
// Strings, unlike unexported slices and maps, cannot be cleared by reflect.Value.Clear
// through a factory's borrowed world. None of these tables are wire fields.
type sortGeometryPoints struct {
	ids         string
	rows        string // triples: ID end offset, X, Y in archive order
	byID        string // point ordinals in ID order, only for intrinsically valid geometry
	validPrefix int
	maxX, maxY  int // upper bounds for coordinates in the valid prefix
}

const sortGeometryWordBytes = strconv.IntSize / 8

func appendSortGeometryWord(b *strings.Builder, n int) {
	var buf [sortGeometryWordBytes]byte
	if sortGeometryWordBytes == 4 {
		binary.LittleEndian.PutUint32(buf[:], uint32(n))
	} else {
		binary.LittleEndian.PutUint64(buf[:], uint64(n))
	}
	b.Write(buf[:])
}

func sortGeometryWord(table string, i int) int {
	word := []byte(table[i*sortGeometryWordBytes : (i+1)*sortGeometryWordBytes])
	if sortGeometryWordBytes == 4 {
		return int(binary.LittleEndian.Uint32(word))
	}
	return int(binary.LittleEndian.Uint64(word))
}

// A well-formed JSON array can still be invalid route geometry. Record the
// first bad ordinal instead of rejecting it before grid/area admission.
func packSortGeometryPoints(points []nativeHumanSortPoint) sortGeometryPoints {
	// The combined ID length fits: the complete JSON encoding already exists.
	// Each input point occupies four machine words; three words per row plus
	// one sorted ordinal cannot overflow or outgrow that original array.
	var ids, rows, byID strings.Builder
	idBytes := 0
	for _, p := range points {
		idBytes += len(p.ID)
	}
	ids.Grow(idBytes)
	rows.Grow(len(points) * 3 * sortGeometryWordBytes)
	g := sortGeometryPoints{validPrefix: len(points)}
	coordinates := make(map[[2]int]bool, len(points))
	ordinals := make([]int, len(points))
	for i, p := range points {
		ids.WriteString(p.ID)
		appendSortGeometryWord(&rows, ids.Len())
		appendSortGeometryWord(&rows, p.X)
		appendSortGeometryWord(&rows, p.Y)
		ordinals[i] = i
		if i >= g.validPrefix {
			continue
		}
		xy := [2]int{p.X, p.Y}
		if !physicalBodyToken(p.ID) || p.X < 0 || p.Y < 0 || coordinates[xy] {
			g.validPrefix = i
			continue
		}
		coordinates[xy] = true
		g.maxX = max(g.maxX, p.X)
		g.maxY = max(g.maxY, p.Y)
	}
	// A stable ordering puts the second occurrence of each duplicate ID at its
	// actual failure position. Don't index points past an already-known failure.
	ordinals = ordinals[:g.validPrefix]
	slices.SortStableFunc(ordinals, func(i, j int) int { return strings.Compare(points[i].ID, points[j].ID) })
	for i := 1; i < len(ordinals); i++ {
		if points[ordinals[i-1]].ID == points[ordinals[i]].ID {
			g.validPrefix = min(g.validPrefix, ordinals[i])
		}
	}
	if g.validPrefix == len(points) {
		byID.Grow(len(points) * sortGeometryWordBytes)
		for _, i := range ordinals {
			appendSortGeometryWord(&byID, i)
		}
	}
	g.ids, g.rows, g.byID = ids.String(), rows.String(), byID.String()
	return g
}

func (g *sortGeometryPoints) len() int { return len(g.rows) / (3 * sortGeometryWordBytes) }

func (g *sortGeometryPoints) id(i int) string {
	start := 0
	if i > 0 {
		start = sortGeometryWord(g.rows, (i-1)*3)
	}
	return g.ids[start:sortGeometryWord(g.rows, i*3)]
}

func (g *sortGeometryPoints) point(i int) nativeHumanSortPoint {
	return nativeHumanSortPoint{g.id(i), sortGeometryWord(g.rows, i*3+1), sortGeometryWord(g.rows, i*3+2)}
}

func (g *sortGeometryPoints) index(id string) (int, bool) {
	pos, ok := sort.Find(len(g.byID)/sortGeometryWordBytes, func(i int) int {
		ordinal := sortGeometryWord(g.byID, i)
		return strings.Compare(id, g.id(ordinal))
	})
	if !ok {
		return 0, false
	}
	return sortGeometryWord(g.byID, pos), true
}

func (g *sortGeometryPoints) contains(id string) bool {
	_, ok := g.index(id)
	return ok
}

// On a rebound grid the first out-of-bounds point may precede a duplicate.
// Locate that point only on failure; the common read needs just the extents.
func (g *sortGeometryPoints) prefixInBounds(width, height int) int {
	if g.maxX >= width || g.maxY >= height {
		for i := 0; i < g.validPrefix; i++ {
			p := g.point(i)
			if p.X >= width || p.Y >= height {
				return i
			}
		}
	}
	return g.validPrefix
}
