package engine

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeObserverLifecycleValidationSharesOwnedRules(t *testing.T) {
	s := nativePhysicalOrderFixture(t)
	if err := InitializeNativePhysicalOrder(&s); err != nil {
		t.Fatal(err)
	}
	measure := func() float64 {
		return testing.AllocsPerRun(8, func() {
			if err := ValidateState(s); err != nil {
				t.Fatal(err)
			}
		})
	}
	base := measure()
	// Even an empty persisted cohort checks static admission, but has no per-actor work.
	s.NativeObserverLifecycle = &NativeObserverLifecycleState{
		Version: NativeObserverLifecycleVersion, RulesHash: s.Rules.ContentHash,
		CatalogHash: s.AIControl.CatalogHash, Baselines: []NativeObserverLifecycleBaseline{},
	}
	if delta := measure() - base; delta > 8 {
		t.Fatalf("empty historical cohort added %.0f allocations", delta)
	}
}

// Run cold with -benchtime=1x in a fresh process. Only typed JSON decoding,
// not canonical admission or rules compilation, precedes the timer.
func BenchmarkCapturedNativeValidateState(b *testing.B) {
	path := os.Getenv("CTP_VALIDATION_CAPTURE")
	if path == "" {
		b.Skip("set CTP_VALIDATION_CAPTURE to a canonical state JSON file")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		b.Fatal(err)
	}
	var s State
	if err = json.Unmarshal(raw, &s); err != nil {
		b.Fatal(err)
	}
	if os.Getenv("CTP_VALIDATION_WARM") == "1" {
		if err := ValidateState(s); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := ValidateState(s); err != nil {
			b.Fatal(err)
		}
	}
}

// The economy validator also has callers outside ValidateState. Their runtime
// is not evidence for a government schedule or a modern agreement roster.
func TestNativeNationEconomyForeignRuntimeCannotSelectHistory(t *testing.T) {
	s, _ := nativePipelineState(t)
	foreign, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	n := s.Nations[0]
	p := n.NativeEconomy
	if err := validateNativeNationEconomy(s, n, foreign); err != nil {
		t.Fatal(err)
	}
	foreign.NativeGovernmentTransitions = &rules.RuntimeNativeGovernmentTransitions{Version: rules.NativeGovernmentTransitionsVersion}
	p.GovernmentTransition = &NativeGovernmentTransitionState{
		Version: rules.NativeGovernmentTransitionsVersion, OwnerID: p.OwnerID,
		RulesHash: s.Rules.ContentHash, TargetGovernmentID: n.GovernmentID, ChangeRound: -1,
	}
	if err := validateNativeNationEconomy(s, n, foreign); err == nil || err.Error() != "unbound source government schedule" {
		t.Fatalf("foreign government selection: %v", err)
	}
	p.GovernmentTransition = nil
	foreign.NativeSourceEventsVersion = rules.NativeSourceEventsVersion
	foreign.DiplomaticCommandsVersion = rules.OriginalDiplomaticCommandsVersion
	foreign.NativeDiplomaticTermsVersion = rules.NativeDiplomaticTermsVersion
	foreign.NativeDiplomaticParticipantVersion = rules.NativeDiplomaticParticipantVersion
	p.LegacyAgreements = &NativeLegacyAgreementRoster{
		Version: nativeLegacyAgreementRosterVersion, OwnerID: p.OwnerID,
		RulesHash: s.Rules.ContentHash, IDs: []string{},
	}
	if err := validateNativeNationEconomy(s, n, foreign); err == nil || err.Error() != "unbound/unsupported legacy agreement array" {
		t.Fatalf("foreign agreement selection: %v", err)
	}
}

func TestNativeLifecycleJournalValidationRechecksActualBirth(t *testing.T) {
	s := nativePhysicalOrderFixture(t)
	if err := InitializeNativePhysicalOrder(&s); err != nil {
		t.Fatal(err)
	}
	if err := InitializeNativeLifecycleJournal(&s, "player-a"); err != nil {
		t.Fatal(err)
	}
	if err := ValidateState(s); err != nil {
		t.Fatal(err)
	}
	s.NativeLifecycleJournal.Actors[0].Baseline.BirthSequence++
	if err := ValidateState(s); err == nil || err.Error() != "initial lifecycle lacks exact actual participant birth" {
		t.Fatalf("rebound birth history: %v", err)
	}
}
