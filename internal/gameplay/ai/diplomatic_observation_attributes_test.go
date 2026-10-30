package ai

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
	"reflect"
	"testing"
)

// Source CharacterizeArmy and UpdateAttributes4720+: current, detected public
// independent positives; actual turn1 constructor then gap to turn8. AI-064
// removes only stale-date suppression. Raw movement intel is not a clock update.
func TestPersistentDiplomacyIncursionCurrentPublicPredicatesAndAI064(t *testing.T) {
	ctx := context.Background()
	p := persistentDiplomacyProgram(t)
	in := diplomaticRuntimeInput(p)
	in.Projection.Turn = 8
	in.Projection.Diplomacy.DiplomaticHistoryVersion = engine.AIDiplomaticObservationVersion2
	own := "own"
	in.Projection.Tiles = []visibility.TileProjection{{ID: "home", OwnerID: &own, Observed: 8}}
	in.Projection.Units = []visibility.UnitProjection{{ID: "seen", OwnerID: "enemy", TypeID: "known", TileID: "home"}}
	in.Projection.Rules = &visibility.RulesProjection{Units: []rules.RuntimeUnitDefinition{{ID: "known", OriginalClass: &rules.RuntimeUnitClass{Version: rules.OriginalUnitClassVersion}}}}
	old := int64(1)
	for _, positive := range []string{"attack", "zoc", "capture", "bombard"} {
		t.Run(positive, func(t *testing.T) {
			def := &in.Projection.Rules.Units[0]
			def.Attack = 0
			def.ZOC = false
			def.OriginalClass.CanCaptureCity = false
			def.OriginalClass.CanBombard = false
			switch positive {
			case "attack":
				def.Attack = 1
			case "zoc":
				def.ZOC = true
			case "capture":
				def.OriginalClass.CanCaptureCity = true
			case "bombard":
				def.OriginalClass.CanBombard = true
			}
			source, err := compileDiplomaticSourceSnapshot(ctx, p, "P")
			if err != nil {
				t.Fatal(err)
			}
			state := PersistentDiplomaticState{Participants: []string{"own", "enemy"}, Identity: in.Identity(), Source: source, Turn: 8, AttributesPending: true}
			peer, err := persistentPeer(&state, "enemy")
			if err != nil {
				t.Fatal(err)
			}
			peer.Contact = true
			peer.LastIncursion = &old
			quote, err := observeDiplomaticIncursions(ctx, in, state.Peers)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(quote.Positives, []string{"enemy"}) || len(quote.Unknown) != 0 {
				t.Fatal("independent positive required irrelevant cargo", quote)
			}
			if err := advanceDiplomaticAttributesAndRegard(ctx, p, &state, 8, quote); err != nil {
				t.Fatal(err)
			}
			if state.Peers[0].LastIncursion == nil || *state.Peers[0].LastIncursion != 8 {
				t.Fatal("AI064 old stamp suppressed current positive", state.Peers[0])
			}
			state.NeedsStrategy = false
			state.AttributesPending = true
			state.Turn = 9
			quote.Turn = 9
			in.Projection.Turn = 9
			in.Projection.Tiles[0].Observed = 9
			if err := advanceDiplomaticAttributesAndRegard(ctx, p, &state, 9, quote); err != nil {
				t.Fatal(err)
			}
			if *state.Peers[0].LastIncursion != 9 {
				t.Fatal("continual intrusion did not refresh")
			}
			in.Projection.Turn = 8
			in.Projection.Tiles[0].Observed = 8
		})
	}
}
func TestPersistentDiplomacyIncursionFreshnessAndUnknownCargo(t *testing.T) {
	ctx := context.Background()
	p := persistentDiplomacyProgram(t)
	in := diplomaticRuntimeInput(p)
	in.Projection.Turn = 2
	own := "own"
	in.Projection.Tiles = []visibility.TileProjection{{ID: "home", OwnerID: &own, Observed: 2}}
	in.Projection.Units = []visibility.UnitProjection{{ID: "seen", OwnerID: "enemy", TypeID: "carrier", TileID: "home"}}
	in.Projection.Rules = &visibility.RulesProjection{Units: []rules.RuntimeUnitDefinition{{ID: "carrier", TransportCapacity: 3, OriginalClass: &rules.RuntimeUnitClass{Version: rules.OriginalUnitClassVersion}}}}
	peers := []PersistentDiplomaticPeer{{PlayerID: "enemy", Contact: true}}
	quote, err := observeDiplomaticIncursions(ctx, in, peers)
	if err != nil {
		t.Fatal(err)
	}
	if len(quote.Positives) != 0 || !reflect.DeepEqual(quote.Unknown, []string{"enemy"}) {
		t.Fatal("capacity guessed actual hidden cargo", quote)
	}
	// A current public positive decides despite unknown cargo. A stale cell does not.
	in.Projection.Rules.Units[0].OriginalClass.CanCaptureCity = true
	quote, err = observeDiplomaticIncursions(ctx, in, peers)
	if err != nil || len(quote.Positives) != 1 {
		t.Fatal(quote, err)
	}
	in.Projection.Tiles[0].Stale = true
	quote, err = observeDiplomaticIncursions(ctx, in, peers)
	if err != nil || len(quote.Positives) != 0 || len(quote.Unknown) != 1 {
		t.Fatal("stale remembered owner asserted current entry", quote, err)
	}
	// War independently excludes the source incursion branch.
	peers[0].History.WarActive = true
	quote, err = observeDiplomaticIncursions(ctx, in, peers)
	if err != nil || len(quote.Positives) != 0 || len(quote.Unknown) != 0 {
		t.Fatal("war exclusion demanded irrelevant classification", quote, err)
	}
}
func TestPersistentDiplomacyAttributesCannotSurviveInterveningCanonicalRevision(t *testing.T) {
	ctx := context.Background()
	p := persistentDiplomacyProgram(t)
	in := diplomaticRuntimeInput(p)
	in.Projection.Diplomacy.DiplomaticHistoryVersion = engine.AIDiplomaticObservationVersion2
	m, err := NewPersistentDiplomacy(ctx, in, p, "P", PersistentDiplomacyVersion)
	if err != nil {
		t.Fatal(err)
	}
	oldProof := newDiplomaticAttributesBoundary(in)
	m, err = AdvanceDiplomaticAttributesAndRegard(ctx, in, p, m, oldProof)
	if err != nil {
		t.Fatal(err)
	}
	changed := in
	changed.Projection.Revision++
	changed.EventSequence++
	if _, err := FinishDiplomaticTurn(ctx, changed, p, m, newDiplomaticStrategyBoundary(changed, m.state.Strategy)); err == nil {
		t.Fatal("fresh strategy proof laundered stale attributes/vision snapshot")
	}
	if _, err := AdvanceDiplomaticAttributesAndRegard(ctx, changed, p, m, oldProof); err == nil {
		t.Fatal("old attributes proof survived intervening revision")
	}
}
