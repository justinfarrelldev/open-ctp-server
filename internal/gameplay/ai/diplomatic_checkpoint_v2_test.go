package ai

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"testing"
)

func TestPersistentDiplomacyCheckpointUsesBoundedStateAndRejectsRebinding(t *testing.T) {
	ctx := context.Background()
	p := persistentDiplomacyProgram(t)
	in := diplomaticRuntimeInput(p)
	in.Projection.Diplomacy.DiplomaticHistoryVersion = "ctp2-ai-own-diplomatic-events-v2"
	m, err := NewPersistentDiplomacy(ctx, in, p, "P", PersistentDiplomacyVersion)
	if err != nil {
		t.Fatal(err)
	}
	tr, err := PreparePersistentDiplomacyCheckpoint(ctx, in, p, m)
	if err != nil {
		t.Fatal(err)
	}
	in.Work = &tr.Next
	restored, err := PersistentDiplomacyFromWork(ctx, in, p)
	if err != nil || restored == nil {
		t.Fatal(err)
	}
	m.state.PersonalityID = "REBOUND"
	if _, err := PreparePersistentDiplomacyCheckpoint(ctx, in, p, m); err == nil {
		t.Fatal("persistent personality rebound")
	}
	root, err := controllerWorkRoot(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateDiplomaticControllerRoot(ctx, in, root); err != nil {
		t.Fatal(err)
	}
}

func TestPersistentDiplomacyCheckpointCannotSubstituteNativeMotivationCoefficients(t *testing.T) {
	ctx := context.Background()
	p := persistentDiplomacyProgram(t)
	in := diplomaticRuntimeInput(p)
	in.Projection.Diplomacy.DiplomaticHistoryVersion = "ctp2-ai-own-diplomatic-events-v2"
	m, err := NewPersistentDiplomacy(ctx, in, p, "P", PersistentDiplomacyVersion)
	if err != nil {
		t.Fatal(err)
	}
	m, err = AdvanceDiplomaticAttributesAndRegard(ctx, in, p, m, newDiplomaticAttributesBoundary(in))
	if err != nil {
		t.Fatal(err)
	}
	m, err = FinishDiplomaticTurn(ctx, in, p, m, newDiplomaticStrategyBoundary(in, m.state.Strategy))
	if err != nil {
		t.Fatal(err)
	}
	fabricated := int64(999999)
	m.draft[len(m.draft)-1].Boundary.motivationPolicy.MakeFriend = &fabricated
	for n := range m.state.Motivations {
		if m.state.Motivations[n].Kind == "make-friend" {
			m.state.Motivations[n].Priority = fabricated
		}
	}
	if _, err := PreparePersistentDiplomacyCheckpoint(ctx, in, p, m); err == nil {
		t.Fatal("source snapshot hash laundered fabricated per-strategy motivation coefficient")
	}
}

func TestPersistentDiplomacyRawBirthRequiresTrustedSourceAdmission(t *testing.T) {
	ctx := context.Background()
	p := persistentDiplomacyProgram(t)
	in := diplomaticRuntimeInput(p)
	in.Projection.Diplomacy.DiplomaticHistoryVersion = "ctp2-ai-own-diplomatic-events-v2"
	m, err := NewPersistentDiplomacy(ctx, in, p, "P", PersistentDiplomacyVersion)
	if err != nil {
		t.Fatal(err)
	}
	tr, err := PreparePersistentDiplomacyCheckpoint(ctx, in, p, m)
	if err != nil {
		t.Fatal(err)
	}
	candidate := in
	candidate.Work = &tr.Next
	before, _ := controllerWorkRoot(ctx, in)
	after, _ := controllerWorkRoot(ctx, candidate)
	if err := validateDiplomaticControllerDraft(ctx, in, before, candidate, after); err == nil {
		t.Fatal("raw first birth has no authenticated source closure")
	}
}

func TestPersistentDiplomacySourceAdmissionBindsOwnedConstructorAndSnapshot(t *testing.T) {
	ctx := context.Background()
	p := persistentDiplomacyProgram(t)
	in := diplomaticRuntimeInput(p)
	in.Projection.Diplomacy.DiplomaticHistoryVersion = "ctp2-ai-own-diplomatic-events-v2"
	m, err := NewPersistentDiplomacy(ctx, in, p, "P", PersistentDiplomacyVersion)
	if err != nil {
		t.Fatal(err)
	}
	admitted, err := AdmitOriginalDiplomaticSource(ctx, in, p, m.state.InitialStrategy)
	if err != nil {
		t.Fatal(err)
	}
	tr, err := PreparePersistentDiplomacyCheckpoint(ctx, admitted, p, m)
	if err != nil {
		t.Fatal(err)
	}
	candidate := admitted
	candidate.Work = &tr.Next
	before, _ := controllerWorkRoot(ctx, admitted)
	after, _ := controllerWorkRoot(ctx, candidate)
	if err := validateDiplomaticControllerDraft(ctx, admitted, before, candidate, after); err != nil {
		t.Fatal("valid actual constructor admission", err)
	}
	for _, kind := range []string{"coefficient", "assignment", "constructor"} {
		forged := m.Snapshot()
		switch kind {
		case "coefficient":
			x := int64(999)
			forged.Source.Default.NoWarTrustBonus = &x
		case "assignment":
			forged.PersonalityID = "P0"
			forged.InitialStrategy.PersonalityID = "P0"
			forged.Strategy.PersonalityID = "P0"
		case "constructor":
			forged.InitialStrategy.Composition.Base = "OTHER"
			forged.Strategy = forged.InitialStrategy
		}
		raw, _ := json.Marshal(persistentDiplomaticCheckpoint{State: forged, ReadTurn: 1})
		sum := sha256.Sum256(raw)
		scratch, _ := controllerWorkRoot(ctx, admitted)
		update, err := prepareControllerComponentWork(admitted, scratch, persistentDiplomaticWorkKey, raw, hex.EncodeToString(sum[:]))
		if err != nil {
			t.Fatal(err)
		}
		next := admitted
		next.Work = &update.Next
		root, _ := controllerWorkRoot(ctx, next)
		if err := validateDiplomaticControllerDraft(ctx, admitted, before, next, root); err == nil {
			t.Fatal("raw birth replaced actual native admission", kind)
		}
	}
	// The admission owns its fields rather than borrowing mutable saved memory.
	snapshot := m.Snapshot()
	*snapshot.Source.Default.NoWarTrustBonus = 999
	if err := validateDiplomaticControllerDraft(ctx, admitted, before, candidate, after); err != nil {
		t.Fatal("snapshot alias changed admission", err)
	}
	// Opaque provenance cannot survive JSON input roundtrip.
	raw, _ := json.Marshal(admitted)
	var decoded ControllerInput
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if err := validateDiplomaticControllerDraft(ctx, decoded, before, candidate, after); err == nil {
		t.Fatal("JSON reconstructed trusted source admission")
	}
	wrong := admitted
	wrong.Projection.Revision = 1
	wrong.EventSequence = 1
	if err := validateDiplomaticSourceBirth(wrong, m.state); err == nil {
		t.Fatal("admission survived changed actual snapshot")
	}
	ctor := m.state.InitialStrategy
	ctor.Composition.Base = "OTHER"
	if _, err := AdmitOriginalDiplomaticSource(ctx, in, p, ctor); err == nil {
		t.Fatal("caller-selected constructor accepted")
	}
}

func TestPersistentDiplomacyUnsupportedOwnLossSurvivesRestartAndLaterContact(t *testing.T) {
	ctx := context.Background()
	p := persistentDiplomacyProgram(t)
	in := diplomaticRuntimeInput(p)
	in.Projection.Diplomacy.DiplomaticHistoryVersion = "ctp2-ai-own-diplomatic-events-v2"
	m, err := NewPersistentDiplomacy(ctx, in, p, "P", PersistentDiplomacyVersion)
	if err != nil {
		t.Fatal(err)
	}
	initial, err := PreparePersistentDiplomacyCheckpoint(ctx, in, p, m)
	if err != nil {
		t.Fatal(err)
	}
	in.Work = &initial.Next
	in.EventSequence = 2
	in.Projection.Revision = 2
	page := DiplomaticHistoryPage{Schema: DiplomaticHistoryPageVersion2, GameID: in.GameID, PlayerID: "own", RulesHash: in.RulesHash, CatalogHash: in.CatalogHash, ThroughSequence: 2, From: DiplomaticHistoryCursor{ActorOrdinal: -1}, Next: DiplomaticHistoryCursor{Sequence: 2, ActorOrdinal: -1}, Complete: true, Diplomacy: []DiplomaticHistoryEntry{
		{Sequence: 1, Revision: 1, Observation: engine.AIDiplomaticObservation{PlayerID: "own", Turn: 1, Kind: "local-regard-unsupported", Reason: "city-loss", FromPlayerID: "own", ToPlayerID: "own"}},
		{Sequence: 2, Revision: 2, Observation: engine.AIDiplomaticObservation{PlayerID: "own", Turn: 1, Kind: "contact", FromPlayerID: "own", ToPlayerID: "enemy"}},
	}}
	m, err = ReplayPersistentDiplomacy(ctx, in, p, m, page)
	if err != nil {
		t.Fatal(err)
	}
	tr, err := PreparePersistentDiplomacyCheckpoint(ctx, in, p, m)
	if err != nil {
		t.Fatal(err)
	}
	in.Work = &tr.Next
	loaded, err := PersistentDiplomacyFromWork(ctx, in, p)
	if err != nil || loaded == nil {
		t.Fatal(err)
	}
	if !loaded.state.LocalUnsupportedEffects || loaded.state.Peers[0].RegardComplete || loaded.state.Peers[0].TrustComplete {
		t.Fatal("restart/later contact recertified unsupported own history", loaded.state)
	}
	next, err := AdvanceDiplomaticAttributesAndRegard(ctx, in, p, *loaded, newDiplomaticAttributesBoundary(in))
	if err != nil {
		t.Fatal(err)
	}
	if next.state.Peers[0].RegardComplete || next.state.FriendCountKnown {
		t.Fatal("fresh current quote certified missing past effects", next.state)
	}
}

func TestDiplomaticSourceAdmissionCannotOverrideActualOwnedIdentityDTO(t *testing.T) {
	ctx := context.Background()
	p := persistentDiplomacyProgram(t)
	in := diplomaticRuntimeInput(p)
	in.Projection.Diplomacy.DiplomaticHistoryVersion = engine.AIDiplomaticObservationVersion2
	ctor, _, err := InitializeOriginalStrategicPolicy(ctx, p, "P")
	if err != nil {
		t.Fatal(err)
	}
	in.Projection.OwnNativeIdentity = &engine.NativePlayerIdentity{Version: engine.NativePlayerIdentityVersion, GameID: in.GameID, PlayerID: "own", NationID: "nation-own", NativeIndex: 1, CreatedTurn: 1, CivilizationID: "CIV", Gender: "male", PersonalityID: "P0", RulesHash: in.RulesHash, CatalogHash: in.CatalogHash}
	if _, err := AdmitOriginalDiplomaticSource(ctx, in, p, ctor); err == nil {
		t.Fatal("library name selected a different actual own personality")
	}
	in.Projection.OwnNativeIdentity.PersonalityID = "P"
	admitted, err := AdmitOriginalDiplomaticSource(ctx, in, p, ctor)
	if err != nil {
		t.Fatal(err)
	}
	m, err := NewPersistentDiplomacy(ctx, admitted, p, "P", PersistentDiplomacyVersion)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateDiplomaticSourceBirth(admitted, m.state); err != nil {
		t.Fatal(err)
	}
	changed := admitted
	identity := *in.Projection.OwnNativeIdentity
	identity.Gender = "female"
	changed.Projection.OwnNativeIdentity = &identity
	if err := validateDiplomaticSourceBirth(changed, m.state); err == nil {
		t.Fatal("source admission borrowed another actual identity record with same tuple")
	}
}
