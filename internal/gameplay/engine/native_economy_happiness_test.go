package engine

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Happy::CalcPeaceMovement / PlayerHappiness::CalcPeaceMovement. Unit.h's
// IsContentOverseas returns FALSE. Robot-only military exemption is excluded
// under the explicitly controller-neutral native profile, equally for both.
func TestNativeEconomyOwnOverseasAndWarDiscontentControllerNeutral(t *testing.T) {
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		t.Run(controller, func(t *testing.T) {
			state, runtime := nativeEconomyState(t)
			for n := range runtime.NativeEconomy.Governments {
				if runtime.NativeEconomy.Governments[n].ID == "GOV_NATIVE_TEST" {
					g := runtime.NativeEconomy.Governments[n].Values
					g["OverseasCoef"] = .5
					g["AtHomeRadius"] = 2
					g["WarDiscontentMaxUnits"] = 0
					g["WarDiscontentPerUnit"] = .25
				}
			}
			raw, hash, err := rules.CanonicalRuntimeDefinitions(*runtime)
			if err != nil {
				t.Fatal(err)
			}
			state.Rules.Definitions = raw
			state.Rules.ContentHash = hash
			state.Cities[0].NativeEconomy.RulesHash = hash
			for n := range state.Players {
				if state.Players[n].ID == "player-a" {
					state.Players[n].Controller = controller
				}
			}
			state.Tiles = append(state.Tiles, Tile{ID: "away", X: 5, Terrain: "TERRAIN_PLAINS", Open: true})
			state.Units = []Unit{{ID: "military", TypeID: "UNIT_WARRIOR", OwnerID: "player-a", TileID: "away", Attack: 1, Health: 10, MaxHealth: 10, Domain: DomainLand}}
			inspector, err := NewNativeEconomicInspector(state)
			if err != nil {
				t.Fatal(err)
			}
			result, err := inspector.City(context.Background(), "home", "player-a", nil, nil)
			// distance5-radius2=3 *.5 ->1.5 overseas; one outside military*.25.
			if err != nil || result == nil || !result.HappinessKnown || result.Happiness != 73.25 {
				t.Fatalf("own source terms/controller-neutral exclusion: %+v %v", result, err)
			}
		})
	}
}
