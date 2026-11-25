package engine

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeSourceOfferRegardUsesReleasedOrderedTerms(t *testing.T) {
	root := "../../../ctp2/ctp2_released_game/ctp2_data/default/aidata"
	files := make(map[string][]byte)
	for _, name := range rules.OriginalAIFilenames() {
		files[name] = []byte("ROOT {}")
	}
	for _, name := range []string{"diplomacy.txt", "diplomacyproposal.txt"} {
		raw, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		files[name] = raw
	}
	catalog, err := rules.CompileOriginalAI(rules.OriginalAIInput{Files: files})
	if err != nil {
		t.Fatal(err)
	}
	raw, hash, err := rules.CanonicalOriginalAI(catalog)
	if err != nil {
		t.Fatal(err)
	}
	r := &rules.RuntimeRules{NativeController: &rules.RuntimeNativeController{Version: rules.NativeParticipantLifecycleVersion, Catalog: raw, CatalogHash: hash}}
	for _, c := range []struct {
		terms nativeSourceOfferTerms
		want  [2]int64
	}{{nativeEndEmbargoTerms, [2]int64{50, 0}}, {nativePeaceTerms, [2]int64{200, 200}}, {nativeMapTerms, [2]int64{100, 90}}} {
		if got, known, err := invariantSourceOfferRegard(r, c.terms); err != nil || !known || got != c.want {
			t.Fatalf("%+v: regard = %v (%v, %v); want %v", c.terms, got, known, err, c.want)
		}
	}
}

func TestNativeSourceMapRegardUsesLastAcceptedAgreementAge(t *testing.T) {
	for _, tc := range []struct{ age, want int64 }{{-1, 50}, {0, 0}, {10, 25}, {19, 47}, {20, 0}} {
		got, err := scaleNativeAgreementRegard([2]int64{50, -50}, tc.age)
		if err != nil || got != [2]int64{tc.want, -tc.want} {
			t.Fatalf("agreement age %d: got %v (%v), want ±%d", tc.age, got, err, tc.want)
		}
	}
}

func TestNativeSourcePeaceRejectionRequiresAbsenceOfActualAlliance(t *testing.T) {
	s := State{DiplomaticProtocol: &DiplomaticProtocolState{Pacts: []DiplomaticPact{{A: "peer", B: "sender", Kind: "alliance"}}}}
	if nativeSourceNoThreatReject(s, "sender", nativePeaceTerms) || !nativeSourceNoThreatReject(s, "sender", nativeMapTerms) || !nativeSourceNoThreatReject(s, "sender", nativeEndEmbargoTerms) {
		t.Fatal("source allied invasion rejects only a Peace offer")
	}
	ended := 3
	s.DiplomaticProtocol.Pacts[0].EndedTurn = &ended
	if !nativeSourceNoThreatReject(s, "sender", nativePeaceTerms) {
		t.Fatal("retired alliance supplied a live threat recipe")
	}
}
