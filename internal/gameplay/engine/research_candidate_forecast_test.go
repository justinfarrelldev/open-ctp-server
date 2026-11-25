package engine

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"reflect"
	"sync"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func researchCandidateFixture(t *testing.T, preserve bool) State {
	t.Helper()
	s := nativeResearchGoalFixture(t)
	r := mustNativeGoalRules(t, s)
	for n := range r.Advances {
		if r.Advances[n].ID == "A" {
			r.Advances[n].Cost = 10
		}
		if r.Advances[n].ID == "Z" {
			r.Advances[n].Cost = 30
		}
	}
	if preserve {
		r.ResearchCommandsVersion = rules.OriginalResearchCommandsVersion
	}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	s.Rules.Definitions, s.Rules.ContentHash = raw, hash
	owner := nationForID(&s, "nation-a")
	owner.ResearchTargetID = "A"
	owner.ResearchProgress = 4
	return s
}
func TestResearchCandidateMatchesActualVersionedSwitchWithoutMutatingTarget(t *testing.T) {
	for _, preserve := range []bool{false, true} {
		s := researchCandidateFixture(t, preserve)
		before, err := CanonicalStateJSON(s)
		if err != nil {
			t.Fatal(err)
		}
		inspector, err := NewInspector(s)
		if err != nil {
			t.Fatal(err)
		}
		preview := inspector.ResearchCandidate("player-a", "Z")
		want := 0
		if preserve {
			want = 4
		}
		if preview == nil || preview.Progress == nil || *preview.Progress != want || preview.Cost == nil || *preview.Cost != 30 || preview.RulesHash != s.Rules.ContentHash || preview.PlayerID != "player-a" || preview.CandidateID != "Z" || preview.Revision != s.Revision {
			t.Fatal("candidate pin/actor/switch progress mismatch", preview)
		}
		payload, _ := json.Marshal(setResearchPayload{AdvanceID: "Z"})
		next, _, _, err := Apply(s, Command{SchemaVersion: CommandSchemaV1, ID: "retarget", ActorPlayerID: "player-a", Type: CommandSetResearch, Payload: payload}, s.Rules, fixtureSources())
		if err != nil {
			t.Fatal(err)
		}
		if got := nationForID(&next, "nation-a"); got.ResearchProgress != *preview.Progress || got.ResearchTargetID != "Z" {
			t.Fatal("preview disagreed with actual ordinary target switch", preview, got)
		}
		after, _ := CanonicalStateJSON(s)
		if !bytes.Equal(before, after) {
			t.Fatal("candidate preview mutated active target/private work/RNG")
		}
		active := inspector.ResearchCandidate("player-a", "A")
		if active.Progress == nil || *active.Progress != 4 || active.ProgressPolicy != "retain-current-target" {
			t.Fatal("highlighting current target performed legacy reselection", active)
		}
		*preview.Cost = 999
		*preview.Progress = 999
		again := inspector.ResearchCandidate("player-a", "Z")
		if *again.Cost != 30 || *again.Progress != want {
			t.Fatal("returned scalar pointers aliased snapshot")
		}
	}
}
func TestResearchCandidateKnownRateIsSharedAndConcurrentAcrossChoices(t *testing.T) {
	s := researchCandidateFixture(t, true)
	inspector, err := NewInspector(s)
	if err != nil {
		t.Fatal(err)
	}
	a, b := inspector.ResearchCandidate("player-a", "A"), inspector.ResearchCandidate("player-a", "Z")
	if a == nil || b == nil || a.Rate == nil || b.Rate == nil || *a.Rate != *b.Rate || a.Turns == nil || b.Turns == nil || *a.Turns >= *b.Turns {
		t.Fatal("different candidate prices reused active remaining forecast", a, b)
	}
	if len(inspector.researchRates) != 1 {
		t.Fatal("actor rate repeatedly prepared")
	}
	var wait sync.WaitGroup
	for n := 0; n < 8; n++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for i := 0; i < 8; i++ {
				got := inspector.ResearchCandidate("player-a", "Z")
				if !reflect.DeepEqual(got, b) {
					t.Error("concurrent candidate forecast changed")
				}
			}
		}()
	}
	wait.Wait()
	if inspector.ResearchCandidate("missing", "A") != nil || inspector.ResearchCandidate("player-a", "unoffered") != nil {
		t.Fatal("unknown actor/choice received a quote")
	}
}
func TestResearchCandidateRetailZeroScienceIsStalledNotZeroTurns(t *testing.T) {
	db, err := rules.LoadRetailRulesFromDirectory(filepath.Join("..", "..", "..", "ctp2", "ctp2_released_game", "ctp2_data", "default", "gamedata"))
	if err != nil {
		t.Fatal(err)
	}
	r := rules.ProjectRetailRuntime(db)
	s := runtimeStartedState(t)
	s.Cities = nil
	for n := range s.Nations {
		s.Nations[n].Advances = nil
		s.Nations[n].ResearchProgress = 0
		s.Nations[n].ResearchTargetID = ""
	}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	s.Rules = RulesPin{Version: r.CompatibilityVersion, ContentHash: hash, Definitions: raw}
	candidate := ""
	for _, a := range r.Advances {
		if canResearchAdvance(s.Nations[0], r, a.ID) {
			candidate = a.ID
			break
		}
	}
	if candidate == "" {
		t.Fatal("retail fixture has no initial legal research")
	}
	inspector, err := NewInspector(s)
	if err != nil {
		t.Fatal(err)
	}
	forecast := inspector.ResearchCandidate("player-a", candidate)
	if forecast == nil || forecast.Status != "stalled" || forecast.Rate == nil || *forecast.Rate != 0 || forecast.Turns != nil || forecast.Cost == nil || *forecast.Cost <= 0 {
		t.Fatalf("zero science invented zero-turn completion: %+v", forecast)
	}
	// Own knowledge changes the REAL difficulty-adjusted candidate price.
	s.Nations[0].Advances = []string{candidate}
	candidate = ""
	for _, a := range r.Advances {
		if canResearchAdvance(s.Nations[0], r, a.ID) {
			candidate = a.ID
			break
		}
	}
	if candidate == "" {
		t.Fatal("retail fixture has no next legal research")
	}
	d := r.DifficultyEffects()
	if d == nil {
		t.Fatal("retail difficulty missing")
	}
	// A legacy AI price can depend on hidden foreign strength. Do not add a
	// candidate-by-candidate probe of that strength to the snapshot contract.
	actor, _ := playerByID(&s, "player-a")
	actor.Controller = ControllerAI
	inspector, err = NewInspector(s)
	if err != nil {
		t.Fatal(err)
	}
	forecast = inspector.ResearchCandidate("player-a", candidate)
	if forecast == nil || forecast.Status != "unavailable" || forecast.Cost != nil || forecast.Turns != nil {
		t.Fatal("candidate price disclosed the legacy AI difficulty multiplier", forecast)
	}
	d.ScienceHandicap = 7
	d.ControllerPolicy = rules.ControllerNeutralDifficultyV1
	raw, hash, err = rules.CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	s.Rules = RulesPin{Version: r.CompatibilityVersion, ContentHash: hash, Definitions: raw}
	inspector, err = NewInspector(s)
	if err != nil {
		t.Fatal(err)
	}
	forecast = inspector.ResearchCandidate("player-a", candidate)
	a, _ := r.Advance(candidate)
	if forecast == nil || forecast.Cost == nil || *forecast.Cost != a.Cost+7 {
		t.Fatal("candidate price omitted own-knowledge handicap", forecast, a.Cost)
	}
}

func TestResearchCandidateUnknownEconomyPublishesNoRateOrTurns(t *testing.T) {
	s := researchCandidateFixture(t, true)
	if len(s.Tiles) == 0 {
		t.Fatal("missing fixture tile")
	}
	s.Tiles[0].Terrain = "unsupported-terrain"
	s.Cities = []City{{ID: "home", OwnerID: "player-a", TileID: s.Tiles[0].ID, Population: 1}}
	inspector, err := NewInspector(s)
	if err != nil {
		t.Fatal(err)
	}
	forecast := inspector.ResearchCandidate("player-a", "Z")
	if forecast == nil || forecast.Status != "unavailable" || forecast.Rate != nil || forecast.Turns != nil || forecast.Cost == nil || *forecast.Cost != 30 {
		t.Fatal("unknown economy invented an estimate or lost known price", forecast)
	}
}

func TestResearchCandidateSharedNationDoesNotDiscloseAnotherActorsResearch(t *testing.T) {
	s := researchCandidateFixture(t, true)
	s.Players = append(s.Players, Player{ID: "foreign-alias", NationID: "nation-a", Lifecycle: PlayerActive})
	inspector, err := NewInspector(s)
	if err != nil {
		t.Fatal(err)
	}
	if inspector.ResearchCandidate("player-a", "A") != nil {
		t.Fatal("shared-nation alias disclosed another actor's research economy")
	}
}
