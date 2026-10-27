package visibility

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

// Purpose: replacing all-player sight construction with a single-player query
// must retain the old roster gate. Even an inconsistent legacy owner identity
// cannot manufacture fresh terrain for a viewer not in the canonical roster.
func TestProjectionUnlistedViewerCannotBorrowSight(t *testing.T) {
	state := fixtureState()
	state.Units = append(state.Units, engine.Unit{ID: "unlisted-owned", OwnerID: "unlisted", TileID: "0,0"})
	projection, err := Project(state, "unlisted")
	if err != nil {
		t.Fatal(err)
	}
	if len(projection.Tiles) != 0 {
		t.Fatal("unlisted viewer received fresh terrain")
	}
}
