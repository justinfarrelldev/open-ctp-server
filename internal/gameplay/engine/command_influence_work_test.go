package engine

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestQueueMutationDoesNotRebuildUnchangedCityInfluence(t *testing.T) {
	s, r := territoryState(t)
	r.Production = append(r.Production, rules.RuntimeProduction{ID: "warehouse", Kind: ProductionBuilding, Cost: 20})
	raw, hash, err := rules.CanonicalRuntimeDefinitions(*r)
	if err != nil {
		t.Fatal(err)
	}
	s.Rules.Definitions, s.Rules.ContentHash = raw, hash
	if err := foundCity(&s, "player-a", FoundCityPayload{UnitID: "settler-a", CityID: "home"}, r); err != nil {
		t.Fatal(err)
	}
	// Preserve this valid sparse retained claim. A queue operation is not a map
	// repair/migration and must never assign unrelated city radius cells.
	for i := range s.Tiles {
		if s.Tiles[i].ID == "1,1" {
			s.Tiles[i].InfluenceCityID = ""
		}
	}
	s, err = canonicalClone(s)
	if err != nil {
		t.Fatal(err)
	}
	before := append([]Tile(nil), s.Tiles...)
	command := Command{SchemaVersion: CommandSchemaV1, ID: "queue-local", ActorPlayerID: "player-a", Type: CommandQueueProduction, Payload: json.RawMessage(`{"city_id":"home","item":{"id":"warehouse"}}`)}
	next, _, _, err := Apply(s, command, s.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(next.Tiles, before) {
		t.Fatal("city queue mutation rebuilt unrelated map influence")
	}
	if len(next.Cities[0].Queue) != 1 || next.Cities[0].Queue[0].ID != "warehouse" {
		t.Fatal("queue body did not run")
	}
}
func TestInfluenceDependenciesNoticeActualCityExtentAndOwnerChanges(t *testing.T) {
	s, r := territoryState(t)
	s.Cities = []City{{ID: "home", OwnerID: "player-a", TileID: "0,0", Population: 1}}
	before := captureCityInfluenceDependencies(s, r)
	if !before.unchanged(s, r) {
		t.Fatal("unchanged city inputs invalidated territory")
	}
	s.Cities[0].Population = 2
	if !before.unchanged(s, r) {
		t.Fatal("same pinned radius bucket needlessly invalidated territory")
	}
	for _, kind := range []string{"growth", "owner", "removal", "center"} {
		t.Run(kind, func(t *testing.T) {
			next := s
			next.Cities = append([]City(nil), s.Cities...)
			switch kind {
			case "growth":
				next.Cities[0].Population = 7
			case "owner":
				next.Cities[0].OwnerID = "player-b"
			case "removal":
				next.Cities = nil
			case "center":
				next.Cities[0].TileID = "1,0"
			}
			if before.unchanged(next, r) {
				t.Fatal("actual territory dependency change ignored")
			}
		})
	}
}
func BenchmarkQueueInfluenceDependencies9800(b *testing.B) {
	s := State{Cities: []City{{ID: "home", OwnerID: "a", TileID: "0", Population: 1}}}
	for i := 0; i < 9800; i++ {
		s.Tiles = append(s.Tiles, Tile{ID: fmt.Sprint(i), X: i % 100, Y: i / 100})
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		snapshot := captureCityInfluenceDependencies(s, nil)
		if !snapshot.unchanged(s, nil) {
			b.Fatal("unchanged input invalidated")
		}
	}
}
