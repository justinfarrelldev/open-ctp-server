package engine

import (
	"bytes"
	"encoding/json"
	"math"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

func TestSourceCollectionRectTopologyAndTinyWorldDoNotAmplifyCells(t *testing.T) {
	for _, shape := range []string{topology.Flat, topology.Earth, topology.Donut} {
		t.Run(shape, func(t *testing.T) {
			s, r := sourceCollectionFixture(t)
			s.Topology = &topology.Grid{Shape: shape, Width: 3, Height: 3}
			for n := range s.Tiles {
				s.Tiles[n].X++
				s.Tiles[n].Y++
			}
			got, _, err := collectSourceCityResources(s, s.Cities[0], r)
			if err != nil || got.Production != 75 {
				t.Fatal("rect wrap changed aggregate unique cell utilization", got, err)
			}
			center, _ := tileByID(s, "site")
			center.X, center.Y = 0, 0
			s.Tiles = []Tile{center}
			s.Topology.Width, s.Topology.Height = 1, 1
			got, _, err = collectSourceCityResources(s, s.Cities[0], r)
			if err != nil || got.Production != 15 {
				t.Fatal("tiny world duplicated physical center", got, err)
			}
		})
	}
}
func TestSourceCollectionOverflowInvalidWorkersAndMissingTableDenyWithoutMutation(t *testing.T) {
	for _, kind := range []string{"overflow", "workers", "table"} {
		t.Run(kind, func(t *testing.T) {
			s, r := sourceCollectionFixture(t)
			switch kind {
			case "overflow":
				r.Movement.Terrains[1].Production = math.MaxInt32
			case "workers":
				s.Cities[0].Specialists = map[string]int{"POP_ENTERTAINER": 4}
			case "table":
				r.CityTerritory.Collection.MaxWorkers = nil
			}
			raw, err := json.Marshal(s)
			if err != nil {
				t.Fatal(err)
			}
			if _, _, err := collectSourceCityResources(s, s.Cities[0], r); err == nil {
				t.Fatal("invalid source collection admitted", kind)
			}
			after, err := json.Marshal(s)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(raw, after) {
				t.Fatal("failed source collection changed input")
			}
		})
	}
}
