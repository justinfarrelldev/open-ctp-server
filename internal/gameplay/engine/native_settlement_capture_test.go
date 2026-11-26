package engine

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

func settlementCaptureWorld(dense bool) State {
	s := hugeSightBenchmarkState()
	g, _ := topology.New("flat", 70, 140)
	s.Topology = &g
	s.Phase.Turn = 2
	s.Units = s.Units[:1]
	s.Players = []Player{{ID: "a"}, {ID: "b"}}
	s.Fog = []FogObservation{{PlayerID: "a", TileID: "60,60", Turn: 1, Terrain: TerrainForest}, {PlayerID: "b", TileID: "40,40", Turn: 1}}
	if dense {
		s.Wonders = []Wonder{{OwnerID: "a", Effects: []Effect{{Kind: EffectGlobalRadar}}}}
	}
	return s
}

func BenchmarkNativeSettlementCapture9800(b *testing.B) {
	for _, name := range []string{"sparse", "dense"} {
		b.Run(name, func(b *testing.B) {
			s := settlementCaptureWorld(name == "dense")
			r := &rules.RuntimeRules{}
			ctx := context.Background()
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				f, e := nativeSourceSettlementObservation(ctx, s, "a", r)
				if e != nil {
					b.Fatal(e)
				}
				if _, e = nativeSettlementOpenSites(ctx, s, "a", f); e != nil {
					b.Fatal(e)
				}
			}
		})
	}
}

// The reference scans every tile, rather than interpreting a prepared row index.
func TestSettlementOpenSitesRechecksBorrowedSight(t *testing.T) {
	s := settlementCaptureWorld(true)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	frame, e := nativeSourceSettlementObservation(ctx, s, "a", &rules.RuntimeRules{})
	if e != nil {
		t.Fatal(e)
	}
	s.Wonders = nil
	open, e := nativeSettlementOpenSites(ctx, s, "a", frame)
	if e != nil {
		t.Fatal(e)
	}
	for id := range open {
		if !MovementSight(s, "a", true)[id] {
			t.Fatalf("stale global radar exposed %s", id)
		}
	}
}

func TestNativeSettlementCaptureAllTiles(t *testing.T) {
	for _, dense := range []bool{false, true} {
		s := settlementCaptureWorld(dense)
		ctx := context.Background()
		r := &rules.RuntimeRules{Movement: rules.RuntimeMovement{
			Configured: true, SettlementScoreVersion: rules.CellSettlementScoreVersion,
			Terrains: []rules.RuntimeTerrain{
				{ID: TerrainForest, Domains: []string{DomainLand}, StartScore: 20},
				{ID: TerrainPlains, Domains: []string{DomainLand}, StartScore: 10},
			},
		}}
		river, good := false, ""
		s.Fog[0].River = &river
		s.Fog[0].GoodID = &good
		plain, remembered := int64(10), int64(20)
		s.Tiles[0].OwnerID = "b"
		s.Fog[0].CityID, s.Fog[0].CityOwnerID = "remembered", "b"
		// Current terrain is not proof of foreign city or transported unit visibility.
		s.Cities = []City{{ID: "undisclosed", OwnerID: "b", TileID: "1,0", NativeEconomy: &NativeCityEconomyState{}}}
		s.Units = append(s.Units, Unit{ID: "cargo", OwnerID: "b", TileID: "1,0", TransportID: "ship"}, Unit{ID: "blocker", OwnerID: "b", TileID: "0,1"})
		for pass := 0; pass < 2; pass++ {
			sight := referenceMovementSight(s, "a", true)
			var cells []retail.SettlementObservedCell
			var cities []retail.SettlementObservedCity
			open := map[string]bool{}
			for _, f := range s.Fog {
				if f.PlayerID != "a" || sight[f.TileID] {
					continue
				}
				for _, tile := range s.Tiles {
					if tile.ID == f.TileID {
						cities = append(cities, retail.SettlementObservedCity{ID: "remembered", X: tile.X, Y: tile.Y, Stale: true})
						cells = append(cells, retail.SettlementObservedCell{ID: tile.ID, X: tile.X, Y: tile.Y, Land: true, LandKnown: true, Score: &remembered, Stale: true})
					}
				}
			}
			for _, tile := range s.Tiles {
				if sight[tile.ID] {
					cells = append(cells, retail.SettlementObservedCell{ID: tile.ID, X: tile.X, Y: tile.Y, Land: true, LandKnown: true, Score: &plain})
					if tile.OwnerID == "" && tile.ID != "0,1" {
						open[tile.ID] = true
					}
				}
			}
			frame, err := nativeSourceSettlementObservation(ctx, s, "a", r)
			if err != nil {
				t.Fatal(err)
			}
			actual, err := nativeSettlementOpenSites(ctx, s, "a", frame)
			if err != nil || !reflect.DeepEqual(frame.Cells, cells) || !reflect.DeepEqual(frame.Cities, cities) || !reflect.DeepEqual(open, actual) {
				t.Fatalf("capture mismatch dense=%t pass=%d: %v", dense, pass, err)
			}
			// Mutate shared backing arrays without changing revision before recapture.
			s.Units[0].TileID = "60,60"
			s.Tiles[0], s.Tiles[100] = s.Tiles[100], s.Tiles[0]
			s.Fog[0].TileID = "50,50"
		}
	}
}

func TestNativeSettlementCaptureSparseWork(t *testing.T) {
	s := settlementCaptureWorld(false)
	r := &rules.RuntimeRules{}
	allocs := testing.AllocsPerRun(5, func() {
		if _, err := nativeSourceSettlementObservation(context.Background(), s, "a", r); err != nil {
			t.Fatal(err)
		}
	})
	if allocs > 500 {
		t.Fatalf("sparse capture allocated %.0f times for only a handful of observed cells", allocs)
	}
}

func TestNativeSettlementCaptureRejectsInvalidOwnRows(t *testing.T) {
	s := settlementCaptureWorld(false)
	r := &rules.RuntimeRules{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := nativeSourceSettlementObservation(ctx, s, "a", r); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled capture: %v", err)
	}
	for _, tc := range []struct {
		name   string
		change func(*State)
		want   string
	}{
		{"duplicate own fog", func(s *State) { s.Fog = append(s.Fog, s.Fog[0]) }, "invalid own settlement observation"},
		{"missing remembered tile", func(s *State) { s.Fog[0].TileID = "missing" }, "unknown own observed settlement handle"},
		{"duplicate observed ID", func(s *State) { s.Tiles = append(s.Tiles, s.Tiles[0]) }, "invalid observed settlement handle geometry"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := settlementCaptureWorld(false)
			tc.change(&s)
			if _, err := nativeSourceSettlementObservation(context.Background(), s, "a", r); err == nil || err.Error() != tc.want {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}
