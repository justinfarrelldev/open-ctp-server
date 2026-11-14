package ai

import (
	"context"
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"reflect"
	"testing"
	"time"
)

func nativeDiplomacyFixture(t *testing.T) (engine.State, *rules.OriginalAIProgram, ControllerInput) {
	return nativeDiplomacyConfiguredFixture(t, nil)
}
func nativeDiplomacyConfiguredFixture(t *testing.T, configure func(*engine.State)) (engine.State, *rules.OriginalAIProgram, ControllerInput) {
	t.Helper()
	p := persistentDiplomacyProgram(t)
	s, _ := observedResearchStopsFixture(t)
	r, compileErr := rules.CompileRuntime(s.Rules.Definitions, s.Rules.ContentHash)
	if compileErr != nil {
		t.Fatal(compileErr)
	}
	s.Cities = nil
	s.Diplomacy = nil
	s.Proposals = nil
	s.AIControl.Players = nil
	r.DiplomaticCommandsVersion = rules.OriginalDiplomaticCommandsVersion
	r.PlayerIndexVersion = rules.OriginalPlayerIndexVersion
	var err error
	r.NativePersonalities, err = rules.ImportNativeCivilizationPersonalities([]byte("CIV {\n CIV_PERSONALITY_MALE P\n CIV_PERSONALITY_FEMALE P\n}"), p)
	if err != nil {
		t.Fatal(err)
	}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	s.Rules.Definitions = raw
	s.Rules.ContentHash = hash
	s.AIControl.RulesHash = hash
	s.AIControl.CatalogHash = p.ContentHash()
	for n := range s.Players {
		index := n + 1
		s.Players[n].NativeIndex = &index
	}
	if configure != nil {
		configure(&s)
	}
	for n := range s.Nations {
		s.Nations[n].CivilizationID = "CIV"
	}
	for _, player := range s.Players {
		if err := engine.InitializeNativePlayerIdentity(&s, player.ID, rules.NativeGenderMale, p); err != nil {
			t.Fatal(err)
		}
	}
	if err := engine.InitializeNativeDiplomaticGenesis(&s, p); err != nil {
		t.Fatal(err)
	}
	s, err = engine.InitializeDiplomaticProtocol(s, p)
	if err != nil {
		t.Fatal(err)
	}
	s, err = engine.InitializeDiplomaticHistoryV3(s)
	if err != nil {
		t.Fatal(err)
	}
	return s, p, ownedRallyPassInput(t, s)
}
func TestNativeDiplomacyGenesisRequiresActualIdentityAndOwnProtocolNotLibraryName(t *testing.T) {
	ctx := context.Background()
	_, p, in := nativeDiplomacyFixture(t)
	m, err := NewNativeDiplomacy(ctx, in, p)
	if err != nil {
		t.Fatal(err)
	}
	if m.Snapshot().Core.Version != NativeDiplomacyVersion || m.Snapshot().Core.PersonalityID != "P" || m.Snapshot().Core.NativeIdentityHash == "" || !m.Snapshot().Core.AttributesPending {
		t.Fatal("actual new native constructor binding", m.Snapshot())
	}
	missing := in
	missing.Projection.OwnNativeIdentity = nil
	if _, err := NewNativeDiplomacy(ctx, missing, p); err == nil {
		t.Fatal("native genesis invented a library/default own assignment")
	}
	tr, err := PrepareNativeDiplomacyCheckpoint(ctx, in, p, m)
	if err != nil {
		t.Fatal(err)
	}
	before := in
	in.Work = &tr.Next
	root, err := controllerWorkRoot(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateDiplomaticControllerDraft(ctx, before, map[string]json.RawMessage{}, in, root); err == nil {
		t.Fatal("raw V3 birth used source hash/library profile instead of actual admission")
	}
	admitted, err := AdmitNativeDiplomaticSource(ctx, before, p)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateDiplomaticControllerDraft(ctx, admitted, map[string]json.RawMessage{}, in, root); err != nil {
		t.Fatal(err)
	}
	restored, err := NativeDiplomacyFromWork(ctx, in, p)
	if err != nil || restored == nil {
		t.Fatal(err)
	}
	if restored.Snapshot().Core.NativeIdentityHash != m.Snapshot().Core.NativeIdentityHash {
		t.Fatal("restart changed actual birth")
	}
}

func TestNativeDiplomacyActualCounterReplayAndPhaseOrderedRestart(t *testing.T) {
	ctx := context.Background()
	s, p, in := nativeDiplomacyFixture(t)
	m, err := NewNativeDiplomacy(ctx, in, p)
	if err != nil {
		t.Fatal(err)
	}
	birthCheckpoint, err := PrepareNativeDiplomacyCheckpoint(ctx, in, p, m)
	if err != nil {
		t.Fatal(err)
	}
	own := in.Identity().PlayerID
	other := ""
	fromIndex, toIndex := 0, 0
	for _, player := range s.Players {
		if player.ID == own {
			toIndex = *player.NativeIndex
		} else if player.NativeIndex != nil && *player.NativeIndex > 0 {
			other = player.ID
			fromIndex = *player.NativeIndex
		}
	}
	entries := []DiplomaticHistoryEntry{}
	apply := func(actor, kind, body string) {
		t.Helper()
		c := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: kind + "-" + actor, ActorPlayerID: actor, Type: kind, Payload: json.RawMessage(body)}
		if actor == own && birthCheckpoint != nil {
			c.AI = birthCheckpoint
			birthCheckpoint = nil
		}
		next, events, _, err := engine.Apply(s, c, s.Rules, engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("native"), RNG: noSettlementCheckpointRNG{}})
		if err != nil {
			t.Fatal(err)
		}
		s = next
		for _, event := range events {
			ordinal := 0
			if event.AIObservations == nil {
				continue
			}
			for _, f := range event.AIObservations.Diplomacy {
				if f.PlayerID != own {
					continue
				}
				f.Ordinal = ordinal
				ordinal++
				entries = append(entries, DiplomaticHistoryEntry{Sequence: event.Sequence, Revision: s.Revision, Observation: f})
			}
		}
	}
	apply(own, engine.CommandEstablishContact, `{"target_player_id":"`+other+`"}`)
	id, _ := engine.NativeDiplomaticProposalID(fromIndex, toIndex, 1)
	apply(other, engine.CommandProposeAgreement, `{"proposal_id":"`+id+`","target_player_id":"`+own+`","kind":"peace"}`)
	apply(own, engine.CommandCounterAgreement, `{"proposal_id":"`+id+`","second":{"kind":"trade"}}`)
	apply(other, engine.CommandRespondAgreement, `{"proposal_id":"`+id+`","accept":true}`)
	in = ownedRallyPassInput(t, s)
	page := DiplomaticHistoryPage{Schema: NativeDiplomaticHistoryPageVersion, GameID: in.GameID, PlayerID: own, RulesHash: in.RulesHash, CatalogHash: in.CatalogHash, From: DiplomaticHistoryCursor{ActorOrdinal: -1}, Next: DiplomaticHistoryCursor{Sequence: in.EventSequence, ActorOrdinal: -1}, ThroughSequence: in.EventSequence, Complete: true, Diplomacy: entries}
	m, err = ReplayNativeDiplomacy(ctx, in, p, m, page)
	if err != nil {
		t.Fatal(err)
	}
	state := m.Snapshot()
	if len(state.Directions) != 1 || state.Directions[0].Latest.Proposal.FromPlayerID != other || len(state.Pacts) != 2 || !state.Core.Peers[0].Trade || !state.Core.Peers[0].History.PeaceActive || !state.Core.Peers[0].RegardComplete {
		t.Fatal("native counter lost generation/effects or treated excluded private coefficients as missing own influence", state)
	}
	m, err = AdvanceNativeDiplomaticAttributesAndRegard(ctx, in, p, m, newDiplomaticAttributesBoundary(in))
	if err != nil {
		t.Fatal(err)
	}
	retained := m.Snapshot().Core.Strategy
	m, err = FinishNativeDiplomaticTurn(ctx, in, p, m, newDiplomaticStrategyBoundary(in, retained))
	if err != nil {
		t.Fatal(err)
	}
	if m.Snapshot().Core.AttributesPending || m.Snapshot().Core.NeedsStrategy {
		t.Fatal("native source phase did not finish")
	}
	checkpoint, err := PrepareNativeDiplomacyCheckpoint(ctx, in, p, m)
	if err != nil {
		t.Fatal("native real-history checkpoint", err)
	}
	in.Work = &checkpoint.Next
	restored, err := NativeDiplomacyFromWork(ctx, in, p)
	if err != nil || restored == nil {
		t.Fatal("native real-history restart", err)
	}
	if !reflect.DeepEqual(restored.Snapshot(), m.Snapshot()) {
		t.Fatal("native restart changed actual counter/source phase")
	}

}

func TestNativeDiplomacyMissingActualSharedProtocolIsUnavailableNotKnownEmpty(t *testing.T) {
	ctx := context.Background()
	_, p, in := nativeDiplomacyFixture(t)
	in.Projection.Diplomacy.NativeProtocol = nil
	if _, err := NewNativeDiplomacy(ctx, in, p); err == nil {
		t.Fatal("native runtime reconstructed shared protocol from missing owner DTO")
	}
	if _, err := AdmitNativeDiplomaticSource(ctx, in, p); err == nil {
		t.Fatal("native source admission ignored missing actual owner protocol")
	}
}
