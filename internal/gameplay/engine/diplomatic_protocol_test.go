package engine

import (
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"reflect"
	"testing"
)

func diplomaticProtocolProgram(t *testing.T) *rules.OriginalAIProgram {
	t.Helper()
	files := map[string][]byte{}
	for _, name := range rules.OriginalAIFilenames() {
		files[name] = []byte("ROOT {}")
	}
	files["personalities.txt"] = []byte("P0 {} P1 { Trustworthiness:Lawful ThreatFollowThrough 0.5 } P2 { Trustworthiness:Chaotic ThreatFollowThrough 0.5 }")
	catalog, err := rules.CompileOriginalAI(rules.OriginalAIInput{Files: files})
	if err != nil {
		t.Fatal(err)
	}
	p, err := rules.NewOriginalAIProgram(catalog)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// Actual parent fresh identity helper consumes raw civilization mappings and
// explicit setup genders. Full game/latent/read/locked-submit wiring is separate.
func diplomaticProtocolFixture(t *testing.T) (State, *rules.OriginalAIProgram) {
	return diplomaticProtocolConfiguredFixture(t, nil)
}
func diplomaticProtocolConfiguredFixture(t *testing.T, configure func(*rules.RuntimeRules)) (State, *rules.OriginalAIProgram) {
	t.Helper()
	return diplomaticProtocolStateFixture(t, runtimeStartedState(t), configure)
}

// The blueprint selects IDs/controllers before any native identity is born.
func diplomaticProtocolStateFixture(t *testing.T, s State, configure func(*rules.RuntimeRules)) (State, *rules.OriginalAIProgram) {
	t.Helper()
	p := diplomaticProtocolProgram(t)
	r, err := rules.CompileRuntime(s.Rules.Definitions, s.Rules.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	r.DiplomaticCommandsVersion = rules.OriginalDiplomaticCommandsVersion
	r.PlayerIndexVersion = rules.OriginalPlayerIndexVersion
	r.NativePersonalities, err = rules.ImportNativeCivilizationPersonalities([]byte(`CIV_FIXTURE {
 CIV_PERSONALITY_MALE P1
 CIV_PERSONALITY_FEMALE P2
 }`), p)
	if err != nil {
		t.Fatal(err)
	}
	r.RandomPolicy = ctp2rng.Version
	if configure != nil {
		configure(&r)
	}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	s.Rules = RulesPin{Version: rules.CTP2CompatibilityVersion, Definitions: raw, ContentHash: hash}
	rng := ctp2rng.New(123)
	s.RetailRNG = &rng
	s.AIControl = &AIControlState{Version: AIControllerVersion, GameID: 7, RulesHash: s.Rules.ContentHash, CatalogHash: p.ContentHash()}
	for n := range s.Players {
		index := n + 1
		s.Players[n].NativeIndex = &index
		s.Nations[n].CivilizationID = "CIV_FIXTURE"
	}
	for n, gender := range []string{rules.NativeGenderMale, rules.NativeGenderFemale} {
		if err := InitializeNativePlayerIdentity(&s, s.Players[n].ID, gender, p); err != nil {
			t.Fatal(err)
		}
	}

	if err := InitializeNativeDiplomaticGenesis(&s, p); err != nil {
		t.Fatal(err)
	}
	return s, p
}
func TestDiplomaticProtocolFreshCanonicalOwnPolicyForAllParticipants(t *testing.T) {
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		t.Run(controller, func(t *testing.T) {
			s, p := diplomaticProtocolFixture(t)
			for n := range s.Players {
				s.Players[n].Controller = controller
			}
			next, err := InitializeDiplomaticProtocol(s, p)
			if err != nil {
				t.Fatal(err)
			}
			if next.DiplomaticProtocol == nil || len(next.DiplomaticProtocol.Policies) != 2 || next.DiplomaticProtocol.Version != rules.OriginalDiplomaticCommandsVersion {
				t.Fatal("missing all-participant protocol", next.DiplomaticProtocol)
			}
			if next.RetailRNG.Calls != 0 || s.DiplomaticProtocol != nil {
				t.Fatal("constructor mutated source/consumed game RNG")
			}
			first := next.DiplomaticProtocol.Policies[0]
			if first.PlayerID != "player-a" || first.NationID != "nation-a" || first.Lawful == nil || !*first.Lawful || first.ThreatFollowThrough == nil || *first.ThreatFollowThrough != 0.5 || first.HasLaunchedNukes == nil || *first.HasLaunchedNukes {
				t.Fatal("actual admitted own policy values", first)
			}
			identity, err := OwnNativePlayerIdentity(next, "player-a")
			if err != nil {
				t.Fatal(err)
			}
			want, err := NativePlayerIdentityHash(*identity)
			if err != nil || first.NativeIdentityHash != want {
				t.Fatal("canonical identity binding", first, err)
			}
			raw, err := CanonicalStateJSON(next)
			if err != nil {
				t.Fatal(err)
			}
			restored, err := DecodeCanonicalStateJSON(raw)
			if err != nil || !reflect.DeepEqual(next.DiplomaticProtocol, restored.DiplomaticProtocol) {
				t.Fatal("closed protocol restart", err)
			}
			*next.DiplomaticProtocol.Policies[0].Lawful = false
			if s.Nations[0].NativeIdentity.PersonalityID != "P1" {
				t.Fatal("protocol coefficient aliased actual identity")
			}
		})
	}
}
func TestDiplomaticProtocolNoMissingIdentityLateBirthMigrationOrLegacyDefault(t *testing.T) {
	s, p := diplomaticProtocolFixture(t)
	s.Nations[0].NativeIdentity = nil
	if _, err := InitializeDiplomaticProtocol(s, p); err == nil {
		t.Fatal("unknown actual identity fabricated own policy")
	}
	s, p = diplomaticProtocolFixture(t)
	s.Revision = 1
	s.EventSequence = 1
	if _, err := InitializeDiplomaticProtocol(s, p); err == nil {
		t.Fatal("old world silently enrolled")
	}
	s, p = diplomaticProtocolFixture(t)
	var r rules.RuntimeRules
	_ = json.Unmarshal(s.Rules.Definitions, &r)
	r.DiplomaticCommandsVersion = ""
	raw, hash, err := rules.CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	s.Rules.Definitions = raw
	s.Rules.ContentHash = hash
	if _, err := InitializeDiplomaticProtocol(s, p); err == nil {
		t.Fatal("legacy rules acquired closed native bodies")
	}
}

func TestDiplomaticProtocolConstructorOwnsGeneratorAndCannotMixV2History(t *testing.T) {
	s, p := diplomaticProtocolFixture(t)
	next, err := InitializeDiplomaticProtocol(s, p)
	if err != nil {
		t.Fatal(err)
	}
	next.RetailRNG.Next(100)
	if s.RetailRNG.Calls != 0 {
		t.Fatal("returned protocol state borrowed input generator")
	}
	s, p = diplomaticProtocolFixture(t)
	s.AIControl.DiplomaticHistoryVersion = AIDiplomaticObservationVersion2
	if _, err := InitializeDiplomaticProtocol(s, p); err == nil {
		t.Fatal("native wire semantics silently added to closed V2 profile")
	}
}

func TestDiplomaticProtocolStaticPolicyCannotDetachFromCanonicalGenesis(t *testing.T) {
	s, p := diplomaticProtocolFixture(t)
	var err error
	s, err = InitializeDiplomaticProtocol(s, p)
	if err != nil {
		t.Fatal(err)
	}
	value := 0.9
	s.DiplomaticProtocol.Policies[0].ThreatFollowThrough = &value
	if err := ValidateState(s); err == nil {
		t.Fatal("actual identity hash laundered changed native static policy")
	}
}

func TestDiplomaticProtocolActualLateIdentityBirthGetsSameSharedStaticPolicy(t *testing.T) {
	s, p := diplomaticProtocolFixture(t)
	var err error
	s, err = InitializeDiplomaticProtocol(s, p)
	if err != nil {
		t.Fatal(err)
	}
	s.Phase.Turn = 5
	s.Revision = 7
	s.EventSequence = 9
	player := s.Players[0]
	player.ID = "late"
	player.NationID = "late-nation"
	index := 3
	player.NativeIndex = &index
	s.Players = append(s.Players, player)
	nation := s.Nations[0]
	nation.ID = player.NationID
	nation.NativeIdentity = nil
	s.Nations = append(s.Nations, nation)
	runtime, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	if err := initializeNativeBornIdentity(&s, "late", rules.NativeGenderFemale, runtime); err != nil {
		t.Fatal(err)
	}
	policy := nativeParticipantPolicy(&s, "late")
	if policy == nil || policy.Lawful == nil || *policy.Lawful || policy.ThreatFollowThrough == nil || *policy.ThreatFollowThrough != 0.5 || policy.PolicyPhase != nil {
		t.Fatal("actual late actor omitted or inherited other policy/phase")
	}
	if err := ValidateState(s); err != nil {
		t.Fatal(err)
	}
}

func TestDiplomaticProtocolCannotDropActualParticipantPolicy(t *testing.T) {
	s, p := diplomaticProtocolFixture(t)
	var err error
	s, err = InitializeDiplomaticProtocol(s, p)
	if err != nil {
		t.Fatal(err)
	}
	s.DiplomaticProtocol.Policies = s.DiplomaticProtocol.Policies[:1]
	if err := ValidateState(s); err == nil {
		t.Fatal("actual all-participant protocol lost a current canonical participant")
	}
}
