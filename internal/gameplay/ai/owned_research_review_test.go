package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestOwnedResearchNativeMaskNotManualAvailableAndForeignBytesDoNotAffectChoice(t *testing.T) {
	state, policy := ownedResearchFixture(t, "Chaotic")
	in := ownedRallyPassInput(t, state)
	before, err := PlanOwnedResearch(context.Background(), in, policy)
	if err != nil || before.Command == nil {
		t.Fatal(err)
	}
	original, _ := json.Marshal(before)
	in.Projection.Units = append(in.Projection.Units, visibility.UnitProjection{ID: "FOREIGN_UNIT_PRIVATE", OwnerID: "enemy", TypeID: "secret", Health: 999})
	in.Projection.Cities = append(in.Projection.Cities, visibility.CityProjection{ID: "FOREIGN_CITY_PRIVATE", OwnerID: "enemy", Population: 999})
	changed, err := PlanOwnedResearch(context.Background(), in, policy)
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(changed)
	if !bytes.Equal(original, encoded) || bytes.Contains(encoded, []byte("PRIVATE")) {
		t.Fatal("foreign private roster affected research")
	}
	before.Command.Payload[0] = '['
	again, err := PlanOwnedResearch(context.Background(), in, policy)
	if err != nil || again.Command.Payload[0] != '{' {
		t.Fatal("research command aliased ordinary advertisement", err)
	}
	// Adversarial owner DTO still advertises manual Z, but actual mask withholds
	// that source slot. The observer must use the mask, not manual Available.
	for _, advance := range in.Projection.Rules.Advances {
		if advance.ID == "Z" {
			in.Projection.Research.NativeOffers.Offered[advance.SourceIndex-1] = false
		}
	}
	choice, err := PlanOwnedResearch(context.Background(), in, policy)
	if err != nil || !choice.Known || choice.AdvanceID != "A" || choice.Command != nil {
		t.Fatal("manual/preference substituted for withheld native research mask", choice, err)
	}
}
func TestOwnedResearchMissingNativeFactsAndSubstitutionsStayUnknownOrReject(t *testing.T) {
	for _, kind := range []string{"contract", "research", "advertisement", "version", "ordinals", "foreign-policy", "payload"} {
		t.Run(kind, func(t *testing.T) {
			state, policy := ownedResearchFixture(t, "Chaotic")
			in := ownedRallyPassInput(t, state)
			switch kind {
			case "contract":
				in.Projection.Contract = nil
			case "research":
				in.Projection.Research = nil
			case "advertisement":
				in.Projection.LegalActions = nil
			case "version":
				in.Projection.Research.NativeOffers.Version = "future"
			case "ordinals":
				in.Projection.Rules.Advances[0].SourceIndex = in.Projection.Rules.Advances[1].SourceIndex
			case "foreign-policy":
				copy := *policy
				copy.hash = "foreign"
				policy = &copy
			case "payload":
				for n := range in.Projection.LegalActions {
					if in.Projection.LegalActions[n].Command == engine.CommandSetResearch {
						in.Projection.LegalActions[n].Payload = []byte(`{"advance_id":"Z","extra":1}`)
					}
				}
			}
			step, err := PlanOwnedResearch(context.Background(), in, policy)
			if kind == "version" || kind == "ordinals" || kind == "foreign-policy" || kind == "payload" {
				if err == nil {
					t.Fatal("foreign/corrupt native research authority admitted")
				}
			} else if err != nil || step.Known || step.Command != nil {
				t.Fatal("unknown native research facts became defaults", err)
			}
		})
	}
}
func TestOwnedResearchNoNativeChoiceDoesNotNeedUnrelatedStopKnowledgeOrDisableScience(t *testing.T) {
	state, policy := ownedResearchFixture(t, "Lawful")
	in := ownedRallyPassInput(t, state)
	for i := range in.Projection.Research.NativeOffers.Offered {
		in.Projection.Research.NativeOffers.Offered[i] = false
	}
	choice, err := PlanOwnedResearch(context.Background(), in, policy)
	if err != nil || !choice.Known || choice.StopsRequired || choice.AdvanceID != "" || choice.Command != nil {
		t.Fatal("safe exhausted source list invented stop-history dependency or tax-zero command", choice, err)
	}
	program, _ := researchPolicyProgram(t, "Chaotic")
	files := originalPolicyTestFiles()
	catalog, err := rules.CompileOriginalAI(rules.OriginalAIInput{Files: files})
	if err != nil {
		t.Fatal(err)
	}
	emptyProgram, err := rules.NewOriginalAIProgram(catalog)
	if err != nil {
		t.Fatal(err)
	}
	strategy, _ := emptyProgram.Strategy("ROOT", nil)
	absent, err := CompileOriginalResearchPolicy(context.Background(), emptyProgram, strategy, "ROOT")
	if err != nil || len(absent.Order()) != 0 {
		t.Fatal("missing source Research pointer became record0", err)
	}
	in.CatalogHash = emptyProgram.ContentHash()
	in.Projection.Research = nil
	choice, err = PlanOwnedResearch(context.Background(), in, absent)
	if err != nil || !choice.Known || choice.Command != nil {
		t.Fatal("source missing-list no-change read irrelevant missing eligibility", err)
	}
	foreign, _ := program.Strategy("BASE", nil)
	if _, err := CompileOriginalResearchPolicy(context.Background(), emptyProgram, foreign, "ROOT"); err == nil {
		t.Fatal("foreign same-shaped research strategy accepted")
	}
}

func TestOwnedResearchStopSelectionReturnsActualPinnedAdvanceSpelling(t *testing.T) {
	state, policy := ownedResearchFixture(t, "Lawful")
	in := ownedRallyPassInput(t, state)
	policy.order = []string{"z", "a"}
	in.Projection.Rules.ResearchStopsVersion = rules.OriginalResearchStopsVersion
	if in.Projection.Diplomacy == nil {
		in.Projection.Diplomacy = &visibility.DiplomacyProjection{}
	}
	in.Projection.Diplomacy.OwnResearchStops = &engine.OwnResearchStopsProjection{Version: rules.OriginalResearchStopsVersion, PlayerID: in.Projection.ViewerPlayerID, Revision: in.Projection.Revision, Turn: in.Projection.Turn, Complete: true}
	d, err := PlanOwnedResearch(context.Background(), in, policy)
	if err != nil || d.Command == nil || d.Command.TargetID != "Z" {
		t.Fatal(d, err)
	}
}
