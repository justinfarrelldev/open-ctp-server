package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const NativeDiplomaticGenesisRuntimeVersion = "ctp2-source-diplomatic-genesis-runtime-v1"

// NativeDiplomaticSourceGenesis is an owned, nonserializable actual constructor
// closure. It is NOT a V2 memory/cursor and does not authorize a body or phase.
// The native history runtime must drain real facts after this actual lower bound
// before Selection if the owner is read after its birth transaction.
type NativeDiplomaticSourceGenesis struct {
	core  PersistentDiplomacy
	birth engine.OwnNativeDiplomaticGenesisObservation
}

func (g NativeDiplomaticSourceGenesis) Snapshot() PersistentDiplomaticState { return g.core.Snapshot() }
func (g NativeDiplomaticSourceGenesis) Birth() engine.OwnNativeDiplomaticGenesisObservation {
	copy := g.birth
	copy.Participants = append([]string{}, g.birth.Participants...)
	return copy
}
func validatedOwnedDiplomaticGenesis(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram) (engine.OwnNativeDiplomaticGenesisObservation, error) {
	if ctx == nil {
		return engine.OwnNativeDiplomaticGenesisObservation{}, fmt.Errorf("source genesis needs context")
	}
	if err := ctx.Err(); err != nil {
		return engine.OwnNativeDiplomaticGenesisObservation{}, err
	}
	if _, err := controllerWorkRoot(ctx, in); err != nil {
		return engine.OwnNativeDiplomaticGenesisObservation{}, err
	}
	identity := in.Projection.OwnNativeIdentity
	birth := in.Projection.OwnDiplomaticGenesis
	if p == nil || identity == nil || birth == nil || birth.Version != engine.NativeDiplomaticGenesisVersion || p.ContentHash() != in.CatalogHash || birth.CatalogHash != in.CatalogHash || birth.RulesHash != in.RulesHash || birth.GameID != in.GameID || birth.PlayerID != in.Identity().PlayerID || birth.PersonalityID != identity.PersonalityID || birth.NativeIndex != identity.NativeIndex || birth.Political != (identity.NativeIndex != 0) || birth.BirthTurn != identity.CreatedTurn || birth.BirthTurn < 1 || birth.BirthTurn > in.Projection.Turn || birth.BirthRevision < 0 || birth.BirthRevision > in.Projection.Revision || birth.BirthSequence < 0 || birth.BirthSequence > in.EventSequence {
		return engine.OwnNativeDiplomaticGenesisObservation{}, fmt.Errorf("actual owned canonical diplomatic genesis unavailable/rebound")
	}
	hash, err := engine.NativePlayerIdentityHash(*identity)
	if err != nil {
		return engine.OwnNativeDiplomaticGenesisObservation{}, err
	}
	if hash != birth.NativeIdentityHash || identity.GameID != in.GameID || identity.PlayerID != in.Identity().PlayerID || identity.RulesHash != in.RulesHash || identity.CatalogHash != in.CatalogHash {
		return engine.OwnNativeDiplomaticGenesisObservation{}, fmt.Errorf("actual genesis identity/pins changed")
	}
	source, err := p.CompileDiplomaticParticipantPolicy(identity.PersonalityID)
	if err != nil {
		return engine.OwnNativeDiplomaticGenesisObservation{}, err
	}
	record, known := p.Record("Personality", identity.PersonalityID)
	if !known || record.Ordinal != birth.Ordinal || source.Lawful != birth.Lawful || source.ThreatFollowThrough != birth.ThreatFollowThrough {
		return engine.OwnNativeDiplomaticGenesisObservation{}, fmt.Errorf("canonical genesis differs from actual pinned static source")
	}
	seen := map[string]bool{}
	for _, id := range birth.Participants {
		if id == "" || seen[id] {
			return engine.OwnNativeDiplomaticGenesisObservation{}, fmt.Errorf("invalid actual birth participant cohort")
		}
		seen[id] = true
	}
	if len(seen) > 32 || !seen[birth.PlayerID] {
		return engine.OwnNativeDiplomaticGenesisObservation{}, fmt.Errorf("actual birth owner missing from participant cohort")
	}
	copy := *birth
	copy.Participants = append([]string{}, birth.Participants...)
	return copy, nil
}
func PrepareNativeDiplomaticSourceGenesis(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram) (NativeDiplomaticSourceGenesis, error) {
	birth, err := validatedOwnedDiplomaticGenesis(ctx, in, p)
	if err != nil {
		return NativeDiplomaticSourceGenesis{}, err
	}
	retained, _, err := InitializeOriginalStrategicPolicy(ctx, p, birth.PersonalityID)
	if err != nil {
		return NativeDiplomaticSourceGenesis{}, err
	}
	source, err := compileDiplomaticSourceSnapshot(ctx, p, birth.PersonalityID)
	if err != nil {
		return NativeDiplomaticSourceGenesis{}, err
	}
	core := PersistentDiplomaticState{NativeIdentityHash: birth.NativeIdentityHash, Participants: append([]string{}, birth.Participants...), Source: source, Version: NativeDiplomaticGenesisRuntimeVersion, RegardPolicy: ObserverDiplomaticRegardPolicy, Identity: in.Identity(), PersonalityID: birth.PersonalityID, Turn: birth.BirthTurn, Revision: birth.BirthRevision, Cursor: DiplomaticHistoryCursor{Sequence: birth.BirthSequence, ActorOrdinal: -1}, ParentRevision: birth.BirthRevision, Frontier: birth.BirthSequence, AttributesPending: true, InitialStrategy: retained, Strategy: retained, FriendCountKnown: true, EnemyCountKnown: true}
	return NativeDiplomaticSourceGenesis{core: PersistentDiplomacy{state: core}, birth: birth}, nil
}

// AdmitNativeDiplomaticSourceGenesis is the trusted constructor/read/locked-submit
// adapter boundary. It selects ONLY actual owned canonical assignment/birth, not
// a library personality argument or a source hash from raw controller work.
func AdmitNativeDiplomaticSourceGenesis(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram) (ControllerInput, error) {
	g, err := PrepareNativeDiplomaticSourceGenesis(ctx, in, p)
	if err != nil {
		return ControllerInput{}, err
	}
	source := g.Snapshot().Source
	raw, err := json.Marshal(source)
	if err != nil {
		return ControllerInput{}, err
	}
	var owned DiplomaticSourceSnapshot
	if err := json.Unmarshal(raw, &owned); err != nil {
		return ControllerInput{}, err
	}
	birth := g.Birth()
	a := &diplomaticSourceAdmission{genesis: &birth, identity: in.Identity(), nativeIdentityHash: birth.NativeIdentityHash, version: in.Version, turn: in.Projection.Turn, revision: in.Projection.Revision, sequence: in.EventSequence, participants: append([]string{}, birth.Participants...), source: owned, constructor: g.core.state.InitialStrategy}
	if in.Work != nil {
		a.workSequence = in.Work.Sequence
		a.workHash = in.Work.ContentHash
	}
	in.diplomaticAdmission = a
	return in, nil
}
func validatePreparedNativeGenesis(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram, g NativeDiplomaticSourceGenesis) error {
	birth, err := validatedOwnedDiplomaticGenesis(ctx, in, p)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(birth, g.birth) || g.core.state.Identity != in.Identity() || g.core.state.Version != NativeDiplomaticGenesisRuntimeVersion {
		return fmt.Errorf("prepared native source genesis changed actual owner/birth")
	}
	return nil
}
func AdvanceNativeDiplomaticGenesisAttributes(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram, g NativeDiplomaticSourceGenesis, b *DiplomaticAttributesBoundary) (NativeDiplomaticSourceGenesis, error) {
	if err := validatePreparedNativeGenesis(ctx, in, p, g); err != nil {
		return NativeDiplomaticSourceGenesis{}, err
	}
	// Own native0 is NOT an UpdateAttributes exclusion. Its foreigner loop still
	// starts1. Personality ordinal0 independently selects BARBARIAN strategy.
	core, err := advanceDiplomaticCoreAttributes(ctx, in, p, g.core, b)
	if err != nil {
		return NativeDiplomaticSourceGenesis{}, err
	}
	return NativeDiplomaticSourceGenesis{core: core, birth: g.Birth()}, nil
}
func FinishNativeDiplomaticGenesisTurn(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram, g NativeDiplomaticSourceGenesis, b *DiplomaticStrategyBoundary) (NativeDiplomaticSourceGenesis, error) {
	if err := validatePreparedNativeGenesis(ctx, in, p, g); err != nil {
		return NativeDiplomaticSourceGenesis{}, err
	}
	core, err := finishDiplomaticCoreTurn(ctx, in, p, g.core, b)
	if err != nil {
		return NativeDiplomaticSourceGenesis{}, err
	}
	return NativeDiplomaticSourceGenesis{core: core, birth: g.Birth()}, nil
}
