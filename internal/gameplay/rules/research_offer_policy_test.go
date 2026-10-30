package rules

import (
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"os"
	"path/filepath"
	"testing"
)

func TestResearchOfferPolicyExplicitClosedAdmissionAndNativeOrdinalClosure(t *testing.T) {
	runtime := settlementRuntimeFixture()
	runtime.RandomPolicy = ctp2rng.Version
	runtime.Advances = []RuntimeAdvanceDefinition{{ID: "Z", Cost: 1, SourceIndex: 1}, {ID: "A", Cost: 1, SourceIndex: 2}}
	min := 0
	runtime.Constants.AdvanceChoicesMin = &min
	runtime.ResearchOffers = &RuntimeResearchOfferPolicy{Version: OriginalResearchOfferVersion, MinimumChoices: 0}
	raw, hash, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	got, err := CompileRuntime(raw, hash)
	if err != nil || got.ResearchOffers == nil || got.ResearchOffers.MinimumChoices != 0 {
		t.Fatal("explicit source zero minimum/profile lost", err)
	}
	order, err := OriginalResearchAdvanceOrder(got)
	if err != nil || order[0].ID != "Z" || order[1].ID != "A" {
		t.Fatal("canonical ID sort replaced native DB ordinals", err)
	}
	*got.Constants.AdvanceChoicesMin = 99
	got.ResearchOffers.MinimumChoices = 99
	again, err := CompileRuntime(raw, hash)
	if err != nil || again.Constants.AdvanceChoicesMin == nil || *again.Constants.AdvanceChoicesMin != 0 || again.ResearchOffers.MinimumChoices != 0 {
		t.Fatal("source constant/cache ownership lost", err)
	}
	for _, kind := range []string{"version", "legacy-rng", "missing-source-ordinal", "duplicate-source-ordinal", "out-of-range-source-ordinal", "missing-constant", "different-constant"} {
		t.Run(kind, func(t *testing.T) {
			copyRaw, _ := json.Marshal(runtime)
			var changed RuntimeRules
			if err := json.Unmarshal(copyRaw, &changed); err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "version":
				changed.ResearchOffers.Version = "future"
			case "legacy-rng":
				changed.RandomPolicy = ""
			case "missing-source-ordinal":
				changed.Advances[0].SourceIndex = 0
			case "duplicate-source-ordinal":
				changed.Advances[1].SourceIndex = changed.Advances[0].SourceIndex
			case "out-of-range-source-ordinal":
				changed.Advances[1].SourceIndex = 3
			case "missing-constant":
				changed.Constants.AdvanceChoicesMin = nil
			case "different-constant":
				v := 1
				changed.Constants.AdvanceChoicesMin = &v
			}
			bytes, hash, err := CanonicalRuntimeDefinitions(changed)
			if err == nil {
				_, err = CompileRuntime(bytes, hash)
			}
			if err == nil {
				t.Fatal("unsupported/unbound native offering profile admitted")
			}
		})
	}
	runtime.ResearchOffers = nil
	runtime.Constants.AdvanceChoicesMin = nil
	for n := range runtime.Advances {
		runtime.Advances[n].SourceIndex = 0
	}
	raw, hash, err = CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	got, err = CompileRuntime(raw, hash)
	if err != nil || got.ResearchOffers != nil {
		t.Fatal("legacy prerequisite research silently migrated", err)
	}
}
func TestResearchOfferPolicyRejectsMissingNullDuplicateAndUnknownFields(t *testing.T) {
	for _, raw := range []string{`{}`, `{"version":"ctp2-source-default-research-offers-v1"}`, `{"version":"ctp2-source-default-research-offers-v1","minimum_choices":null}`, `{"version":"ctp2-source-default-research-offers-v1","minimum_choices":0,"minimum_choices":1}`, `{"version":"ctp2-source-default-research-offers-v1","minimum_choices":0,"mod_allowed":true}`} {
		var policy RuntimeResearchOfferPolicy
		if err := json.Unmarshal([]byte(raw), &policy); err == nil {
			t.Fatal("incomplete/unknown/duplicate offering profile admitted", raw)
		}
	}
}
func TestResearchOfferMinimumImportRetainsMissingVersusExplicitZero(t *testing.T) {
	for _, body := range []string{"", "ADVANCE_CHOICES_MIN 0", "ADVANCE_CHOICES_MIN 4"} {
		path := filepath.Join(t.TempDir(), "Const.txt")
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		constants, err := loadRetailConstants(path)
		if err != nil {
			t.Fatal(err)
		}
		if body == "" {
			if constants.AdvanceChoicesMin != nil {
				t.Fatal("missing source minimum fabricated")
			}
			continue
		}
		want := 0
		if body == "ADVANCE_CHOICES_MIN 4" {
			want = 4
		}
		if constants.AdvanceChoicesMin == nil || *constants.AdvanceChoicesMin != want {
			t.Fatal("native minimum literal/presence lost")
		}
	}
}

func TestResearchOfferMinimumProjectsPresenceWithoutActivatingUnverifiedModPolicy(t *testing.T) {
	min := 4
	db := RetailRules{Constants: RetailConstants{AdvanceChoicesMin: &min}}
	got := ProjectRetailRuntime(db)
	if got.Constants.AdvanceChoicesMin == nil || *got.Constants.AdvanceChoicesMin != 4 || got.ResearchOffers != nil {
		t.Fatal("native min missing or unverified default-mod profile silently activated")
	}
	*got.Constants.AdvanceChoicesMin = 99
	if *db.Constants.AdvanceChoicesMin != 4 {
		t.Fatal("projected minimum aliases source catalog")
	}
}
