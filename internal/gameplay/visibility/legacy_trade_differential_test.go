package visibility

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

func TestLegacyTradePreparationMatchesFrozenAllActions(t *testing.T) {
	positive := 0
	for _, shape := range []string{"", topology.Flat, topology.Earth, topology.Donut} {
		for _, scenario := range []string{"normal", "no-diplomacy", "capacity", "overused", "outgoing-cap", "incoming-cap", "existing", "stale", "foreign-unknown", "foreign-trade", "foreign-war", "missing-tile", "first-tile", "first-city", "missing-pin", "bad-pin", "native-history", "no-owned"} {
			t.Run(shape+"/"+scenario, func(t *testing.T) {
				state, p := legacyTradePreparationFixture(t, 4)
				if shape != "" {
					state.Topology = &topology.Grid{Shape: shape, Width: 100, Height: 98}
				}
				p.Rules = &RulesProjection{Governments: []rules.RuntimeGovernmentDefinition{{ID: "gov", MaxOutgoingTrade: 1, MaxIncomingTrade: 1}}}
				switch scenario {
				case "no-diplomacy":
					p.Diplomacy = nil
				case "capacity":
					p.Diplomacy.TradeTransportPoints = 8
				case "overused":
					p.Diplomacy.TradeTransportPoints = 8
					p.Diplomacy.UsedTradeTransportPoints = 9
				case "outgoing-cap":
					p.Diplomacy.GovernmentID = "gov"
					state.TradeRoutes = []engine.TradeRoute{{SourceCityID: p.Cities[0].ID, DestinationCityID: "missing"}}
				case "incoming-cap":
					p.Diplomacy.GovernmentID = "gov"
					state.TradeRoutes = []engine.TradeRoute{{SourceCityID: "missing", DestinationCityID: p.Cities[1].ID}}
				case "existing":
					state.TradeRoutes = []engine.TradeRoute{{SourceCityID: p.Cities[0].ID, DestinationCityID: p.Cities[1].ID}}
				case "stale":
					p.Cities[1].Stale = true
				case "foreign-unknown", "foreign-trade", "foreign-war":
					p.Cities[1].OwnerID = "b"
					if scenario != "foreign-unknown" {
						p.Diplomacy.Relations = []DiplomacyRelationProjection{{TargetPlayerID: "b", Trade: true}}
						if scenario == "foreign-war" {
							p.Diplomacy.Relations[0].Regard = "hotwar"
						}
					}
				case "missing-tile":
					p.Cities[0].TileID = "missing"
				case "first-tile":
					state.Tiles = append([]engine.Tile{{ID: state.Tiles[0].ID, X: 98, Y: 97}}, state.Tiles...)
				case "first-city":
					state.Cities = append([]engine.City{{ID: p.Cities[0].ID, OwnerID: "b"}}, state.Cities...)
					state.TradeRoutes = []engine.TradeRoute{{SourceCityID: p.Cities[0].ID, DestinationCityID: p.Cities[1].ID}}
				case "missing-pin":
					state.Rules.Definitions = nil
				case "bad-pin":
					state.Rules.ContentHash = "bad"
				case "native-history":
					state.NativeTradeRoutes = &engine.NativeTradeRouteState{}
				case "no-owned":
					for n := range p.Cities {
						p.Cities[n].OwnerID = "b"
					}
				}
				got := tradeRouteActions(state, p, "a")
				want := frozenOriginalTradeRouteActions(state, p, "a")
				positive += len(want)
				if !reflect.DeepEqual(got, want) {
					t.Fatal("ordered actions/bytes/fallbacks/caps/guards differ", got, want)
				}
			})
		}
	}
	if positive == 0 {
		t.Fatal("vacuous trade matrix")
	}
}

func TestLegacyTradePreparationCostMatchesOldIntegerAndAliasRules(t *testing.T) {
	for _, coefficient := range []int{0, 1, 4, 150, int(^uint(0) >> 1)} {
		for _, shape := range []string{"", topology.Flat, topology.Earth, topology.Donut} {
			t.Run(fmt.Sprint(coefficient, "/", shape), func(t *testing.T) {
				state, p := legacyTradePreparationFixture(t, 4)
				runtime, ok := runtimeRules(state)
				if !ok {
					t.Fatal("missing fixture rules")
				}
				runtime.Constants.CaravanCoefPercent = coefficient
				raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
				if err != nil {
					t.Fatal(err)
				}
				state.Rules.Definitions, state.Rules.ContentHash = raw, hash
				if shape != "" {
					state.Topology = &topology.Grid{Shape: shape, Width: 100, Height: 98}
				}
				p.Cities = append(p.Cities, CityProjection{ID: "missing", OwnerID: "a", TileID: "missing"})
				state.Tiles = append([]engine.Tile{{ID: state.Tiles[0].ID, X: 99, Y: 97}}, state.Tiles...)
				// Preparation receives only the admitted scalar, just like the
				// production native-profile guard. Oversized raw declarations may
				// be rejected by runtime compilation; legacy cost is then zero.
				admittedCoefficient := 0
				if admitted, known := runtimeRules(state); known {
					admittedCoefficient = admitted.Constants.CaravanCoefPercent
				}
				prepared := prepareLegacyTrade(&state, p.Cities, admittedCoefficient, 0, 0)
				for _, source := range p.Cities {
					for _, destination := range p.Cities {
						got := prepared.cost(source, destination)
						want := frozenOriginalProjectedTradeRouteTransportCost(state, source, destination)
						if got != want {
							t.Fatal("old scalar arithmetic/first alias/missing tile changed", source.ID, destination.ID, got, want)
						}
					}
				}
				if coefficient > 0 && len(prepared.tiles) > len(p.Cities) {
					t.Fatal("prepared unrelated world identities", len(prepared.tiles))
				}
			})
		}
	}
}
