package visibility

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestWholeArmyAdjacentBoardingPublishedAsExactAuthoritativeManifest(t *testing.T) {
	s := fixtureState()
	s.Cities = nil
	s.Units = []engine.Unit{{ID: "p1", OwnerID: "a", ArmyID: "troops", TileID: "0,0", Domain: engine.DomainLand, Movement: 200, MaxMovement: 200, Health: 10, MaxHealth: 10, VisibilityRange: 3}, {ID: "p2", OwnerID: "a", ArmyID: "troops", TileID: "0,0", Domain: engine.DomainLand, Movement: 200, MaxMovement: 200, Health: 10, MaxHealth: 10, VisibilityRange: 3}, {ID: "ship", OwnerID: "a", TileID: "1,0", Domain: engine.DomainSea, CargoCapacity: 2, CargoDomains: []string{engine.DomainLand}, Health: 10, MaxHealth: 10, VisibilityRange: 2}}
	s.Armies = []engine.Army{{ID: "troops", OwnerID: "a", UnitIDs: []string{"p1", "p2"}}}
	p, err := Project(s, "a")
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, a := range p.LegalActions {
		if a.Command != engine.CommandEmbark {
			continue
		}
		var request engine.BoardingRequest
		if json.Unmarshal(a.Payload, &request) != nil || request.Version != engine.ArmyBoardingVersion {
			continue
		}
		found++
		if request.ArmyID != "troops" || !reflect.DeepEqual(request.PassengerIDs, []string{"p1", "p2"}) || !reflect.DeepEqual(request.TransportIDs, []string{"ship"}) {
			t.Fatal("published partial/invented boarding intention", request)
		}
	}
	if found != 1 {
		t.Fatal("one whole-army boarding action not published", found)
	}
	s.Units[2].CargoCapacity = 1
	p, err = Project(s, "a")
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range p.LegalActions {
		if a.Command == engine.CommandEmbark {
			t.Fatal("insufficient capacity still advertised", a)
		}
	}
}
