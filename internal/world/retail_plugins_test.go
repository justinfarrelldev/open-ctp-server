package world

import (
	"hash/fnv"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestPlasma2MatchesCompiledOriginalScalarOracle(t *testing.T) {
	// Produced by compiling PlasmaGen2.cpp's scalar body with an IC3Rand shim:
	// state=1664525*state+1013904223 (uint32), Next(n)=(state>>1)%n, seed=123.
	for _, tc := range []struct {
		rough float64
		want  []int
	}{
		{0.05, []int{0, 0, 0, 0, 2, 0, 0, 0, -1, 1, -1, 1, 0, -2, 0, 0, 0, 0, -1, -1, 0, 0, 0, 0, -3, 0, 0, 0, 0, -3, 1, 1, 1, 1, -4}},
		{0.95, []int{0, -1, 0, 0, 2, 2, -2, -1, -2, -2, -1, -2, 2, -2, 0, 1, -1, -1, -3, -2, 0, -2, -1, 0, -3, -3, -1, 1, 2, -5, 1, -1, 1, 1, -4}},
	} {
		state := uint32(123)
		next := func(n int) int { state = 1664525*state + 1013904223; return int((state >> 1) % uint32(n)) }
		got := retailPlasma2(5, 7, tc.rough, next)
		if !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("roughness %v: %v", tc.rough, got)
		}
	}
}

func TestGeometricAndCraterMatchCompiledSourceOracle(t *testing.T) {
	preset, err := retailGeometricSettings(26, 52, 5)
	if err != nil {
		t.Fatal(err)
	}
	state, calls := uint32(123), 0
	next := func(n int) int { calls++; state = 1664525*state + 1013904223; return int((state >> 1) % uint32(n)) }
	field := retailGeometric(26, 52, preset, next)
	hash := func() uint64 {
		h := fnv.New64a()
		for _, v := range field {
			_, _ = h.Write([]byte{byte(v + 128)})
		}
		return h.Sum64()
	}
	if hash() != 8456414704200770682 || calls != 12325 {
		t.Fatalf("geometric source oracle mismatch: hash=%d calls=%d", hash(), calls)
	}
	state, calls = 123, 0
	retailCraters(field, 26, 52, next)
	if hash() != 8978993177718591059 || calls != 300 {
		t.Fatalf("crater source oracle mismatch: hash=%d calls=%d", hash(), calls)
	}
}

func TestRetailMapTableMatchesUnmodifiedOriginalInstallation(t *testing.T) {
	root := os.Getenv("CTPCLIENT")
	if root == "" {
		t.Skip("original installation unavailable")
	}
	data, err := os.ReadFile(filepath.Join(root, "ctp2", "ctp2_data", "default", "gamedata", "map.txt"))
	if err != nil {
		t.Fatal(err)
	}
	original, err := parseGeometricTables(string(data))
	if err != nil {
		t.Fatal(err)
	}
	pinned, err := parseGeometricTables(retailMapTable)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(original, pinned) {
		t.Fatal("map presets differ from original CTP2")
	}
}

func TestRetailContinentTableHasEveryOriginalSliderPosition(t *testing.T) {
	for _, size := range [][2]int{{26, 52}, {48, 96}, {64, 128}, {70, 140}} {
		for slider := 0; slider <= 10; slider++ {
			p, err := retailGeometricSettings(size[0], size[1], slider)
			if err != nil {
				t.Fatal(err)
			}
			if p.Continents < 1 || p.MinWidth >= p.MaxWidth || p.MinHeight >= p.MaxHeight || p.Faults != 0 {
				t.Fatalf("bad original geometry preset %+v", p)
			}
		}
	}
	a, _ := retailGeometricSettings(26, 52, 0)
	b, _ := retailGeometricSettings(26, 52, 10)
	if a.Continents != 50 || b.Continents != 10 {
		t.Fatalf("source continent endpoints=%d,%d", a.Continents, b.Continents)
	}
}
