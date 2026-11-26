package visibility

import (
	"bytes"
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"strings"
	"testing"
)

func TestDiplomaticHistoryProjectionOwnTermsAndLegacyOmission(t *testing.T) {
	state := fixtureState()
	state.AIControl = &engine.AIControlState{Version: engine.AIControllerVersion, GameID: 44, RulesHash: state.Rules.ContentHash, CatalogHash: strings.Repeat("a", 64), DiplomaticHistoryVersion: engine.AIDiplomaticObservationVersion}
	state.Players = append(state.Players, engine.Player{ID: "c", NationID: "c", Lifecycle: engine.PlayerActive, Controller: engine.ControllerHuman})
	state.Proposals = []engine.DiplomaticProposal{{ID: "own", FromPlayerID: "b", ToPlayerID: "a", Kind: "offer-stop-research", AdvanceID: "Z", CreatedTurn: 3}, {ID: "FOREIGN_TERMS_CANARY", FromPlayerID: "b", ToPlayerID: "c", Kind: "offer-stop-research", AdvanceID: "PRIVATE_ADVANCE_CANARY", CreatedTurn: 2}}
	projection := diplomacyProjection(state, "a", engine.Nation{}, &projectionRules{})
	raw, _ := json.Marshal(projection)
	if bytes.Contains(raw, []byte("CANARY")) || len(projection.Proposals) != 1 || projection.Proposals[0].AdvanceID != "Z" || projection.Proposals[0].CreatedTurn == nil || *projection.Proposals[0].CreatedTurn != 3 {
		t.Fatalf("owner terms %+v", projection)
	}
	*projection.Proposals[0].CreatedTurn = 9
	if state.Proposals[0].CreatedTurn != 3 {
		t.Fatal("projected date aliases canonical")
	}
	state.AIControl.DiplomaticHistoryVersion = ""
	projection = diplomacyProjection(state, "a", engine.Nation{}, &projectionRules{})
	raw, _ = json.Marshal(projection)
	if bytes.Contains(raw, []byte("advance_id")) || bytes.Contains(raw, []byte("created_turn")) || bytes.Contains(raw, []byte("diplomatic_history_version")) {
		t.Fatal("old policy projection migrated")
	}
}
