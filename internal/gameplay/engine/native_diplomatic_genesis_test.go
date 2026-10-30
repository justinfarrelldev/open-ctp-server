package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"math"
	"reflect"
	"testing"
)

func TestNativeDiplomaticGenesisCanonicalAllParticipantsAndNoBackfill(t *testing.T) {
	s, p := nativeIdentityFixture(t)
	for _, player := range s.Players {
		if err := InitializeNativePlayerIdentity(&s, player.ID, rules.NativeGenderMale, p); err != nil {
			t.Fatal(err)
		}
	}
	if err := InitializeNativeDiplomaticGenesis(&s, p); err != nil {
		t.Fatal(err)
	}
	for _, player := range s.Players {
		g, err := OwnNativeDiplomaticGenesis(s, player.ID)
		if err != nil || g == nil {
			t.Fatal("all controller kinds need actual source birth", err)
		}
		if g.NativeIdentityHash == "" || g.BirthTurn != 1 || g.BirthRevision != 0 || g.BirthSequence != 0 || g.Political != (*player.NativeIndex != 0) {
			t.Fatal("wrong actual genesis", g)
		}
	}
	before := s.NativeDiplomaticGenesis
	if err := InitializeNativeDiplomaticGenesis(&s, p); err == nil || !reflect.DeepEqual(before, s.NativeDiplomaticGenesis) {
		t.Fatal("genesis reentry/backfill mutated baseline")
	}
	raw, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(restored.NativeDiplomaticGenesis, s.NativeDiplomaticGenesis) {
		t.Fatal("restart changed actual birth")
	}
}

func TestNativeDiplomaticGenesisActualLateBirthFrontierAndAtomicFailure(t *testing.T) {
	s, p := nativeIdentityFixture(t)
	for _, player := range s.Players {
		if err := InitializeNativePlayerIdentity(&s, player.ID, rules.NativeGenderMale, p); err != nil {
			t.Fatal(err)
		}
	}
	if err := InitializeNativeDiplomaticGenesis(&s, p); err != nil {
		t.Fatal(err)
	}
	s.Phase.Turn = 5
	s.Revision = 7
	s.EventSequence = 9
	runtime, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	player := s.Players[0]
	player.ID = "late"
	player.NationID = "late-nation"
	index := 3
	player.NativeIndex = &index
	s.Players = append(s.Players, player)
	nation := s.Nations[0]
	nation.ID = "late-nation"
	nation.NativeIdentity = nil
	s.Nations = append(s.Nations, nation)
	before := cloneNativeDiplomaticGenesis(s.NativeDiplomaticGenesis)
	oldSources := s.NativeDiplomaticGenesis.Sources
	s.NativeDiplomaticGenesis.Sources = []NativeDiplomaticStaticSource{}
	if err := initializeNativeBornIdentity(&s, "late", rules.NativeGenderMale, runtime); err == nil {
		t.Fatal("missing admitted static source accepted")
	}
	if s.Nations[len(s.Nations)-1].NativeIdentity != nil || len(s.NativeDiplomaticGenesis.Entries) != len(before.Entries) {
		t.Fatal("failed birth partially installed identity/genesis")
	}
	s.NativeDiplomaticGenesis.Sources = oldSources
	if err := initializeNativeBornIdentity(&s, "late", rules.NativeGenderMale, runtime); err != nil {
		t.Fatal(err)
	}
	g, err := OwnNativeDiplomaticGenesis(s, "late")
	if err != nil || g == nil || g.BirthTurn != 5 || g.BirthRevision != 7 || g.BirthSequence != 9 || !g.Political {
		t.Fatal("actual late birth frontier lost", g, err)
	}
	raw, err := CanonicalStateJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeCanonicalStateJSON(raw); err != nil {
		t.Fatal(err)
	}
}
func TestNativeDiplomaticGenesisRejectsNonfiniteCanonicalStaticCoefficient(t *testing.T) {
	s, p := nativeIdentityFixture(t)
	for _, player := range s.Players {
		if err := InitializeNativePlayerIdentity(&s, player.ID, rules.NativeGenderMale, p); err != nil {
			t.Fatal(err)
		}
	}
	if err := InitializeNativeDiplomaticGenesis(&s, p); err != nil {
		t.Fatal(err)
	}
	s.NativeDiplomaticGenesis.Sources[0].ThreatFollowThrough = math.Inf(1)
	if err := ValidateState(s); err == nil {
		t.Fatal("nonfinite native static source accepted")
	}
}
