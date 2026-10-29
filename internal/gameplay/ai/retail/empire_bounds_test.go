package retail

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

func TestEmpireBoundsSafeSourceRectanglesAndEnumeration(t *testing.T) {
	// Source BoundingRect::Initialize/Add/Expand/Get/GetCenter. AI-021 fixes
	// mixed axes, column-versus-row stop conditions and zero-width division.
	config := AnalysisGridConfig{Width: 20, Height: 10, Resolution: 1}
	first, err := NewEmpireBounds(config, 2, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	other, err := NewEmpireBounds(config, 8, 4, 1)
	if err != nil {
		t.Fatal(err)
	}
	union, err := first.Union(other)
	if err != nil {
		t.Fatal(err)
	}
	cells, err := union.Cells(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(cells) != 40 || cells[0] != [2]int{1, 0} || cells[len(cells)-1] != [2]int{8, 4} {
		t.Fatalf("non-square row-major rectangle=%v", cells)
	}
	x, y, known := union.Center()
	if !known || x != 5 || y != 2 {
		t.Fatalf("center=%d,%d %v", x, y, known)
	}
	if !union.Contains(8, 4) || union.Contains(9, 4) || union.Contains(8, 5) {
		t.Fatal("half-open bounds changed")
	}
	original, _ := first.Cells(context.Background())
	if len(original) != 4 {
		t.Fatal("union mutated input")
	}
	empty, err := NewEmpireBounds(config, 3, 2, 0)
	if err != nil {
		t.Fatal(err)
	}
	cells, err = empty.Cells(context.Background())
	if err != nil || len(cells) != 0 {
		t.Fatal("zero-width source rectangle divided/indexed")
	}
	expanded, err := empty.Expand(2)
	if err != nil {
		t.Fatal(err)
	}
	cells, err = expanded.Cells(context.Background())
	if err != nil || len(cells) != 16 || cells[0] != [2]int{1, 0} {
		t.Fatalf("expanded empty anchor=%v %v", cells, err)
	}
}
func TestEmpireBoundsWrappedAxesAndLargeExpansion(t *testing.T) {
	config := AnalysisGridConfig{Width: 10, Height: 8, Resolution: 1, WrapX: true, WrapY: true}
	bounds, err := NewEmpireBounds(config, 0, 0, 2)
	if err != nil {
		t.Fatal(err)
	}
	x, y, known := bounds.Center()
	if !known || x != 0 || y != 0 {
		t.Fatalf("wrapped center=%d,%d", x, y)
	}
	cells, err := bounds.Cells(context.Background())
	if err != nil || len(cells) != 16 || !reflect.DeepEqual(cells[:4], [][2]int{{8, 6}, {9, 6}, {0, 6}, {1, 6}}) {
		t.Fatalf("wrapped enumeration=%v %v", cells, err)
	}
	full, err := bounds.Expand(100)
	if err != nil {
		t.Fatal(err)
	}
	cells, err = full.Cells(context.Background())
	if err != nil || len(cells) != 80 {
		t.Fatalf("multiwrap expansion=%d %v", len(cells), err)
	}
	for x := 0; x < 10; x++ {
		for y := 0; y < 8; y++ {
			if !full.Contains(x, y) {
				t.Fatal("full-axis saturation omitted a cell")
			}
		}
	}
	left, err := NewEmpireBounds(config, 0, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	right, err := NewEmpireBounds(config, 3, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	combined, err := left.Union(right)
	if err != nil {
		t.Fatal(err)
	}
	if !combined.Contains(9, 7) || !combined.Contains(3, 0) || combined.Contains(4, 0) {
		t.Fatal("wrapped source union extent wrong")
	}
}
func TestEmpireBoundsCheckpointOwnershipAndAdmission(t *testing.T) {
	bounds, err := NewEmpireBounds(AnalysisGridConfig{Width: 20, Height: 10, Resolution: 1}, 5, 5, 2)
	if err != nil {
		t.Fatal(err)
	}
	checkpoint := bounds.Checkpoint()
	encoded, err := json.Marshal(checkpoint)
	if err != nil {
		t.Fatal(err)
	}
	var decoded EmpireBoundsCheckpoint
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	restored, err := RestoreEmpireBounds(decoded)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := bounds.Cells(context.Background())
	b, _ := restored.Cells(context.Background())
	if !reflect.DeepEqual(a, b) {
		t.Fatal("empire-bound restart differs")
	}
	for _, mutate := range []func(*EmpireBoundsCheckpoint){func(c *EmpireBoundsCheckpoint) { c.Version = "future" }, func(c *EmpireBoundsCheckpoint) { c.XStart = -1 }, func(c *EmpireBoundsCheckpoint) { c.XLength = 100 }, func(c *EmpireBoundsCheckpoint) { c.Grid.Width = 0 }} {
		bad := checkpoint
		mutate(&bad)
		if _, err := RestoreEmpireBounds(bad); err == nil {
			t.Fatal("invalid bounds checkpoint admitted")
		}
	}
	if _, err := bounds.Expand(-1); err == nil {
		t.Fatal("negative expansion accepted")
	}
	mismatch, err := NewEmpireBounds(AnalysisGridConfig{Width: 2, Height: 2, Resolution: 1}, 0, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bounds.Union(mismatch); err == nil {
		t.Fatal("foreign geometry union accepted")
	}
	var absent *EmpireBounds
	empty, err := RestoreEmpireBounds(absent.Checkpoint())
	if err != nil || empty != nil {
		t.Fatal("absent empire silently initialized")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := bounds.Cells(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation=%v", err)
	}
}
