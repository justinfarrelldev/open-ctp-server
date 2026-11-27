package engine

import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"
	"testing"
)

func sealSortGeometry(points []nativeHumanSortPoint) frozenSortGeometry {
	g, err := ownSortGeometry(slices.Clone(points))
	if err != nil {
		panic(err)
	}
	return g
}
func (g frozenSortGeometry) copyPoints() []nativeHumanSortPoint {
	if g.data == nil {
		return nil
	}
	points := make([]nativeHumanSortPoint, g.len())
	for i := range points {
		points[i] = g.data.points.point(i)
	}
	return points
}

// encoding/json defers a scalar type mismatch on a plain slice, but a later
// custom closed-object decoder can fail immediately. Preserve the first
// reported diagnostic when both fields are bad, not just isolated errors.
func TestBadGeometryPreservesLaterClosedObjectError(t *testing.T) {
	k := bidInputsFixture(nil, nil)
	raw, err := json.Marshal(k.provenance)
	if err != nil {
		t.Fatal(err)
	}
	old := []byte(`"geometry":[],"cells":[]`)
	if !bytes.Contains(raw, old) {
		t.Fatal("missing geometry/cell boundary")
	}
	raw = bytes.Replace(raw, old, []byte(`"geometry":1,"cells":[{"unknown":1}]`), 1)
	var out NativeSourceHumanSortProvenance
	if e := json.Unmarshal(raw, &out); e == nil || e.Error() != "unknown/duplicate native genesis field" {
		t.Fatalf("closed-object error order: %v", e)
	}
}

func TestSortWriterSharesImmutableObservation(t *testing.T) {
	k := bidInputsFixture(nil, nil)
	k.provenance.Geometry = sealSortGeometry([]nativeHumanSortPoint{{"a", 1, 2}})
	p := cloneNativeSourceHumanSortProvenance(k.provenance)
	if p.Geometry.data != k.provenance.Geometry.data {
		t.Fatal("rewrote immutable Sort geometry")
	}
	if err := json.Unmarshal([]byte(`[]`), &p.Geometry); err != nil || k.provenance.Geometry.len() != 1 {
		t.Fatal("replacement mutated writer input", err)
	}
}

func TestSealedSortGeometryOwnsExactHistoricalInput(t *testing.T) {
	for _, points := range [][]nativeHumanSortPoint{nil, {}, {{"<\u2028", -1, 3}}, {{"a\xffb", 1, -2}}} {
		raw, e := json.Marshal(points)
		if e != nil {
			t.Fatal(e)
		}
		g := sealSortGeometry(points)
		wire, e := json.Marshal(g)
		if e != nil || !bytes.Equal(raw, wire) {
			t.Fatal("changed wire", string(wire), e)
		}
		var reread frozenSortGeometry
		if e = json.Unmarshal(raw, &reread); e != nil {
			t.Fatal(e)
		}
		var decoded []nativeHumanSortPoint
		if e = json.Unmarshal(raw, &decoded); e != nil {
			t.Fatal(e)
		}
		if !reflect.DeepEqual(decoded, reread.copyPoints()) {
			t.Fatal("different JSON normalization")
		}
		if len(points) > 0 {
			save := points[0]
			points[0].ID = "edited"
			if g.copyPoints()[0] != save {
				t.Fatal("borrowed input")
			}
			w, _ := g.MarshalJSON()
			w[1] = '!'
			if got, _ := json.Marshal(g); !bytes.Equal(got, raw) {
				t.Fatal("exposed immutable wire")
			}
		}
	}
	var g frozenSortGeometry
	if e := json.Unmarshal([]byte(`[{"x":7,"y":0}]`), &g); e == nil {
		t.Fatal("missing source ID accepted")
	}
	x := sealSortGeometry([]nativeHumanSortPoint{{"\xff", 1, 2}})
	y := sealSortGeometry([]nativeHumanSortPoint{{"\xfe", 1, 2}})
	if x.equal(y) || x.wire() != y.wire() {
		t.Fatal("confused original IDs with wire identity")
	}
}
