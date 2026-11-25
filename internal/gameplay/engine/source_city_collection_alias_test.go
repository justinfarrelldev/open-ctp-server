package engine

import "testing"

func TestSourceCollectionRejectsAliasedClaimedCoordinates(t *testing.T) {
	s, r := sourceCollectionFixture(t)
	alias := s.Tiles[0]
	alias.ID = "different-id-same-physical-cell"
	s.Tiles = append(s.Tiles, alias)
	if _, _, err := collectSourceCityResources(s, s.Cities[0], r); err == nil {
		t.Fatal("two IDs for one physical cell amplified terrain output")
	}
}
