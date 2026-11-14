package ai

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"math"
	"reflect"
	"unicode/utf8"
)

const persistentDiplomaticWorkKey = "diplomatic_runtime_v2"
const maxPersistentDiplomaticCheckpointBytes = 3 << 20

type diplomaticFinishRecord struct {
	Identity ControllerIdentity                 `json:"identity"`
	Turn     int                                `json:"turn"`
	Version  string                             `json:"version"`
	Sequence uint64                             `json:"sequence"`
	Hash     string                             `json:"hash"`
	Retained RetainedOriginalStrategicPolicy    `json:"retained"`
	Policy   DiplomaticMotivationPolicySnapshot `json:"policy"`
}
type diplomaticDeltaRecord struct {
	Page       *DiplomaticHistoryPage     `json:"page"`
	Attributes *diplomaticAttributeRecord `json:"attributes"`
	Finish     *diplomaticFinishRecord    `json:"finish"`
}
type persistentDiplomaticCheckpoint struct {
	State        PersistentDiplomaticState  `json:"state"`
	Base         *PersistentDiplomaticState `json:"base"`
	Transitions  []diplomaticDeltaRecord    `json:"transitions"`
	ReadTurn     int                        `json:"read_turn"`
	ReadRevision int64                      `json:"read_revision"`
	ReadSequence int64                      `json:"read_sequence"`
	WorkSequence uint64                     `json:"work_sequence"`
	WorkHash     string                     `json:"work_hash"`
}

func validatePersistentDiplomaticStructure(ctx context.Context, in ControllerInput, s PersistentDiplomaticState) error {
	return validateDiplomaticCoreStructure(ctx, in, s, PersistentDiplomacyVersion)
}
func validateDiplomaticCoreStructure(ctx context.Context, in ControllerInput, s PersistentDiplomaticState, expectedVersion string) error {
	return validateDiplomaticCoreStructureFromBirth(ctx, in, s, expectedVersion, 1)
}
func validateDiplomaticCoreStructureFromBirth(ctx context.Context, in ControllerInput, s PersistentDiplomaticState, expectedVersion string, birthTurn int) error {
	if ctx == nil {
		return fmt.Errorf("persistent checkpoint needs context")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if in.Projection.OwnNativeIdentity != nil || s.NativeIdentityHash != "" {
		hash, err := actualDiplomaticIdentityHash(in, s.PersonalityID)
		if expectedVersion == NativeDiplomacyVersion {
			hash, err = actualNativeDiplomaticIdentityHash(in, in.Projection.OwnNativeIdentity)
		}
		if err != nil {
			return err
		}
		if hash != s.NativeIdentityHash {
			return fmt.Errorf("persistent actual constructor identity changed or became unavailable")
		}
	}
	if s.CacheGeneration == 0 && s.AttributesFrame != nil || s.CacheGeneration > 0 && (s.AttributesFrame == nil || s.AttributesFrame.Turn != birthTurn+int(s.CacheGeneration)-1 || s.AttributesFrame.Revision < 0 || s.AttributesFrame.Revision > s.Revision || s.AttributesFrame.Sequence < 0 || s.AttributesFrame.Sequence > s.Frontier) {
		return fmt.Errorf("invalid attributes read frame")
	}
	if birthTurn < 1 || s.Turn < birthTurn {
		return fmt.Errorf("source memory predates actual birth")
	}
	expectedGeneration := uint64(s.Turn - birthTurn + 1)
	if s.AttributesPending {
		expectedGeneration--
	}
	expectedFinished := s.Turn
	if s.AttributesPending || s.NeedsStrategy {
		expectedFinished--
	}
	if expectedFinished < birthTurn {
		expectedFinished = 0
	}
	if s.AttributesPending && s.NeedsStrategy || s.MotivationsComplete || s.CacheGeneration != expectedGeneration || s.LastFinishedTurn != expectedFinished {
		return fmt.Errorf("invalid source attributes phase/completeness")
	}
	if s.Version != expectedVersion || s.RegardPolicy != ObserverDiplomaticRegardPolicy || s.Identity != in.Identity() || s.Source.CatalogHash != in.CatalogHash || s.PersonalityID == "" || len(s.PersonalityID) > 512 || !utf8.ValidString(s.PersonalityID) || s.Turn < 1 || s.Turn > in.Projection.Turn || s.Revision < 0 || s.Revision > in.Projection.Revision || s.Cursor.Sequence < 0 || s.Cursor.Sequence > in.EventSequence || s.Cursor.ActorOrdinal < -1 || s.Frontier < s.Cursor.Sequence || s.Frontier > in.EventSequence || s.ParentRevision < 0 || s.ParentRevision > s.Revision || s.Draining != (s.Cursor.Sequence != s.Frontier || s.Cursor.ActorOrdinal != -1) || len(s.Peers) > 31 || len(s.Pending) > 128 || len(s.Motivations) > 16 || s.FriendCount < 0 || s.EnemyCount < 0 || s.FriendCount+s.EnemyCount > 31 {
		return fmt.Errorf("invalid persistent diplomatic checkpoint header")
	}
	if s.Strategy.PersonalityID != s.PersonalityID || s.InitialStrategy.PersonalityID != s.PersonalityID || s.InitialStrategy.Composition.Base != s.Strategy.Composition.Base || len(s.InitialStrategy.Composition.Overlays) != 0 || s.InitialStrategy.Composition.CatalogHash != in.CatalogHash || s.Strategy.Composition.CatalogHash != in.CatalogHash {
		return fmt.Errorf("persistent strategy constructor rebound")
	}
	if _, err := rules.EncodeRetainedStrategy(s.InitialStrategy.Composition); err != nil {
		return err
	}
	if _, err := rules.EncodeRetainedStrategy(s.Strategy.Composition); err != nil {
		return err
	}
	born := map[string]bool{}
	for _, id := range s.Participants {
		if id == "" || len(id) > 512 || !utf8.ValidString(id) || born[id] {
			return fmt.Errorf("invalid initial source participant cohort")
		}
		born[id] = true
	}
	if len(born) == 0 || len(born) > 32 || !born[s.Identity.PlayerID] {
		return fmt.Errorf("missing native initial participant cohort")
	}
	peers := map[string]bool{}
	for _, peer := range s.Peers {
		if err := ctx.Err(); err != nil {
			return err
		}
		if s.Version != NativeDiplomacyVersion && peer.NativePacts != nil {
			return fmt.Errorf("native pact facts on legacy diplomacy")
		}
		if s.LocalUnsupportedEffects && (peer.RegardComplete || peer.TrustComplete) {
			return fmt.Errorf("unsupported local callback falsely recertified native totals")
		}
		if !born[peer.PlayerID] || peer.PlayerID == "" || peer.PlayerID == s.Identity.PlayerID || peers[peer.PlayerID] || peer.Trust < 0 || peer.Trust > 1000 || len(peer.LastNegotiations) > 10 {
			return fmt.Errorf("invalid persistent peer/slot")
		}
		peers[peer.PlayerID] = true
		if _, err := s.Source.state(peer.DiplomacyState); err != nil {
			return err
		}
		if !peer.WarDesire.Known && (peer.WarDesire.Value || peer.WarDesire.Estimated) {
			return fmt.Errorf("unknown war cache has value")
		}
		if _, err := retail.ObserveDiplomaticClocks(int64(s.Turn), peer.History); err != nil {
			return err
		}
		if peer.LastIncursion != nil && (*peer.LastIncursion < -1 || *peer.LastIncursion > int64(s.Turn)) {
			return fmt.Errorf("invalid persistent incursion clock")
		}
		if peer.Influences.LastDecayRound < -1 || peer.Influences.LastDecayRound > int64(s.Turn) {
			return fmt.Errorf("future persistent decay clock")
		}
		// Current cached totals derive from the retained weighted event summary,
		// never an independently mutable serialized effective-regard cache.
		policy, err := s.Source.state(peer.DiplomacyState)
		if err != nil {
			return err
		}
		var decays [retail.RegardCategoryCount]*retail.RegardDecay
		for n := range decays {
			d := policy.Decays[n]
			decays[n] = &d
		}
		if peer.RegardBase < 0 || peer.RegardBase > 1000 {
			return fmt.Errorf("invalid source cached regard base")
		}
		_, view, err := recomputeSummarizedRegard(ctx, peer.RegardBasis, retail.DiplomaticRegardRecompute{Round: int64(s.Turn), Base: peer.RegardBase, Decays: decays})
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(view, peer.Regard) {
			return fmt.Errorf("persistent regard cache differs from retained influences")
		}
		terms := map[[3]string]bool{}
		for _, last := range peer.LastNegotiations {
			key := [3]string{last.Term, last.FromPlayerID, last.ToPlayerID}
			if last.Response.Kind != "responded" || last.Term != last.Response.Term || last.Turn != last.Response.Turn || last.FromPlayerID != last.Response.FromPlayerID || last.ToPlayerID != last.Response.ToPlayerID {
				return fmt.Errorf("negotiation result/direction rebound")
			}
			if err := engine.ValidateAIDiplomaticObservationV2(last.Response, s.Identity.PlayerID, s.Turn); err != nil {
				return err
			}
			if sourceDiplomaticProposalID(last.Term) == "" && last.Term != "union" || terms[key] || last.Turn < 1 || last.Turn > s.Turn {
				return fmt.Errorf("invalid source latest negotiation slots")
			}
			terms[key] = true
		}
		for _, stop := range []*DiplomaticPromiseSummary{peer.OwnStop, peer.OtherStop} {
			if stop != nil && (stop.AdvanceID == "" || stop.Start < 1 || stop.Start > s.Turn || stop.End != nil && (*stop.End < stop.Start || *stop.End > s.Turn)) {
				return fmt.Errorf("invalid persistent stop dates")
			}
		}
	}
	seen := map[string]bool{}
	for _, proposal := range s.Pending {
		f := proposal.Fact
		if err := engine.ValidateAIDiplomaticObservationV2(f, s.Identity.PlayerID, s.Turn); err != nil {
			return err
		}
		if f.Kind != "proposed" || seen[f.ProposalID] || proposal.Birth.Sequence < 1 || proposal.Birth.ActorOrdinal < 0 || compareDiplomaticCursor(proposal.Birth, s.Cursor) > 0 {
			return fmt.Errorf("invalid pending diplomatic birth")
		}
		seen[f.ProposalID] = true
	}
	if s.LastResponse != nil {
		if expectedVersion == NativeDiplomacyVersion {
			if s.LastResponse.Kind != "native-protocol" || s.LastResponse.Native == nil || s.LastResponse.Native.Negotiation == nil || s.ResponseCount == 0 {
				return fmt.Errorf("unbound last native diplomatic response")
			}
			if err := engine.ValidateAIDiplomaticObservationV3(*s.LastResponse, s.Identity.PlayerID, s.Turn); err != nil {
				return err
			}
		} else {
			if s.LastResponse.Kind != "responded" || s.ResponseCount == 0 {
				return fmt.Errorf("unbound last diplomatic response")
			}
			if err := engine.ValidateAIDiplomaticObservationV2(*s.LastResponse, s.Identity.PlayerID, s.Turn); err != nil {
				return err
			}
		}
	} else if s.ResponseCount != 0 {
		return fmt.Errorf("missing positive last diplomatic response")
	}
	for _, motivation := range s.Motivations {
		if motivation.Priority < math.MinInt32 || motivation.Priority > math.MaxInt32 || motivation.Kind != "gold" && motivation.Kind != "make-friend" && motivation.Kind != "enlist-friend" {
			return fmt.Errorf("invalid source motivation")
		}
	}
	return nil
}

func persistentConstructorFromSummary(s PersistentDiplomaticState) PersistentDiplomacy {
	return PersistentDiplomacy{state: PersistentDiplomaticState{NativeIdentityHash: s.NativeIdentityHash, Participants: append([]string{}, s.Participants...), Version: PersistentDiplomacyVersion, RegardPolicy: ObserverDiplomaticRegardPolicy, Identity: s.Identity, Source: s.Source, PersonalityID: s.PersonalityID, Turn: 1, Cursor: DiplomaticHistoryCursor{ActorOrdinal: -1}, FriendCountKnown: true, EnemyCountKnown: true, AttributesPending: true, InitialStrategy: s.InitialStrategy, Strategy: s.InitialStrategy}}
}
func finishRecord(b *DiplomaticStrategyBoundary) *diplomaticFinishRecord {
	if b == nil {
		return nil
	}
	return &diplomaticFinishRecord{Identity: b.identity, Turn: b.turn, Version: b.version, Sequence: b.sequence, Hash: b.hash, Retained: b.retained, Policy: b.motivationPolicy}
}
func (r *diplomaticFinishRecord) boundary() *DiplomaticStrategyBoundary {
	if r == nil {
		return nil
	}
	return &DiplomaticStrategyBoundary{identity: r.Identity, turn: r.Turn, version: r.Version, sequence: r.Sequence, hash: r.Hash, retained: r.Retained, motivationPolicy: r.Policy}
}
func replayPersistentCheckpoint(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram, record persistentDiplomaticCheckpoint) (PersistentDiplomacy, error) {
	return replayPersistentCheckpointMode(ctx, in, p, record, false)
}
func replayPersistentCheckpointMode(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram, record persistentDiplomaticCheckpoint, fresh bool) (PersistentDiplomacy, error) {
	if record.ReadTurn < 1 || record.ReadTurn > in.Projection.Turn || record.ReadRevision < 0 || record.ReadRevision > in.Projection.Revision || record.ReadSequence < 0 || record.ReadSequence > in.EventSequence || len(record.Transitions) > 16 || record.WorkSequence == 0 && record.WorkHash != "" || record.WorkSequence > 0 && !controllerHashValid(record.WorkHash) {
		return PersistentDiplomacy{}, fmt.Errorf("invalid persistent checkpoint read/CAS frame")
	}
	frame := in
	frame.Projection.Turn = record.ReadTurn
	frame.Projection.Revision = record.ReadRevision
	frame.EventSequence = record.ReadSequence
	// Original work CAS is a binding inside the proof, not mutable work authority.
	// The outer root was already validated; replay has no IO/body/RNG capability.
	frame.Work = nil
	if record.WorkSequence > 0 {
		frame.Work = &engine.AIPlayerWork{PlayerID: in.Identity().PlayerID, Turn: record.ReadTurn, Sequence: record.WorkSequence, ContentHash: record.WorkHash}
	}
	m := persistentConstructorFromSummary(record.State)
	if record.Base != nil {
		m.state = *record.Base
		if err := validatePersistentDiplomaticStructure(ctx, frame, m.state); err != nil {
			return PersistentDiplomacy{}, err
		}
	}
	for _, step := range record.Transitions {
		count := 0
		if step.Page != nil {
			count++
		}
		if step.Finish != nil {
			count++
		}
		if step.Attributes != nil {
			count++
		}
		if count != 1 {
			return PersistentDiplomacy{}, fmt.Errorf("ambiguous persistent diplomacy transition")
		}
		var err error
		// Structural replay uses the immutable compiled source snapshot. Public
		// pinned-program validation is performed separately before preparing/loading.
		if step.Page != nil {
			m, err = replayPersistentDiplomacy(ctx, frame, nil, m, *step.Page)
		} else if step.Attributes != nil {
			if fresh {
				if err := validateFreshDiplomaticAttributeQuote(ctx, frame, m.state, *step.Attributes); err != nil {
					return PersistentDiplomacy{}, err
				}
			}
			m, err = advancePersistentDiplomaticAttributes(ctx, frame, nil, m, step.Attributes.boundary())
		} else {
			m, err = finishDiplomaticTurn(ctx, frame, nil, m, step.Finish.boundary())
		}
		if err != nil {
			return PersistentDiplomacy{}, err
		}
	}
	if !reflect.DeepEqual(m.state, record.State) {
		return PersistentDiplomacy{}, fmt.Errorf("persistent state does not follow source delta replay")
	}
	if err := validatePersistentDiplomaticStructure(ctx, in, record.State); err != nil {
		return PersistentDiplomacy{}, err
	}
	return PersistentDiplomacy{state: record.State}, nil
}
func persistentDiplomaticRecordFromRoot(ctx context.Context, in ControllerInput, root map[string]json.RawMessage) (*persistentDiplomaticCheckpoint, error) {
	raw, present := root[persistentDiplomaticWorkKey]
	if !present {
		return nil, nil
	}
	record, err := preparedPersistentDiplomaticRecord(ctx, raw, maxPersistentDiplomaticCheckpointBytes)
	if err != nil {
		return nil, err
	}
	if _, err := replayPersistentCheckpoint(ctx, in, nil, record); err != nil {
		return nil, err
	}
	if err := validateControllerComponentTurn(in, record.State.Turn); err != nil {
		return nil, err
	}
	return &record, nil
}
func PersistentDiplomacyFromWork(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram) (*PersistentDiplomacy, error) {
	if p == nil {
		return nil, fmt.Errorf("persistent planner requires pinned program")
	}
	if err := validatePersistentDiplomaticInput(ctx, in, p); err != nil {
		return nil, err
	}
	root, err := controllerWorkRoot(ctx, in)
	if err != nil {
		return nil, err
	}
	record, err := persistentDiplomaticRecordFromRoot(ctx, in, root)
	if err != nil || record == nil {
		return nil, err
	}
	expected, err := compileDiplomaticSourceSnapshot(ctx, p, record.State.PersonalityID)
	if err != nil {
		return nil, err
	}
	if !reflect.DeepEqual(expected, record.State.Source) {
		return nil, fmt.Errorf("saved source diplomacy policy changed")
	}
	if err := validatePersistentSourceBindings(ctx, in, p, *record); err != nil {
		return nil, err
	}
	return &PersistentDiplomacy{state: record.State}, nil
}
func PreparePersistentDiplomacyCheckpoint(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram, m PersistentDiplomacy) (*engine.AIWorkTransition, error) {
	if p == nil {
		return nil, fmt.Errorf("persistent checkpoint requires pinned program")
	}
	if err := validatePersistentDiplomaticInput(ctx, in, p); err != nil {
		return nil, err
	}
	source, err := compileDiplomaticSourceSnapshot(ctx, p, m.state.PersonalityID)
	if err != nil {
		return nil, err
	}
	if !reflect.DeepEqual(source, m.state.Source) {
		return nil, fmt.Errorf("persistent source policy/pin rebound")
	}
	root, err := controllerWorkRoot(ctx, in)
	if err != nil {
		return nil, err
	}
	old, err := persistentDiplomaticRecordFromRoot(ctx, in, root)
	if err != nil {
		return nil, err
	}
	record := persistentDiplomaticCheckpoint{State: m.Snapshot(), ReadTurn: in.Projection.Turn, ReadRevision: in.Projection.Revision, ReadSequence: in.EventSequence}
	if in.Work != nil {
		record.WorkSequence = in.Work.Sequence
		record.WorkHash = in.Work.ContentHash
	}
	if old == nil {
		if in.EventSequence != 0 || in.Projection.Revision != 0 || m.state.Identity != in.Identity() {
			return nil, fmt.Errorf("persistent birth cannot reconstruct missing history")
		}
	} else {
		if !reflect.DeepEqual(old.State.Participants, m.state.Participants) || old.State.NativeIdentityHash != m.state.NativeIdentityHash || old.State.PersonalityID != m.state.PersonalityID || old.State.Identity != m.state.Identity || !reflect.DeepEqual(old.State.Source, m.state.Source) || !reflect.DeepEqual(old.State.InitialStrategy, m.state.InitialStrategy) {
			return nil, fmt.Errorf("persistent identity/personality/source constructor rebound")
		}
		base := old.State
		record.Base = &base
	}
	for _, step := range m.draft {
		record.Transitions = append(record.Transitions, diplomaticDeltaRecord{Page: step.Page, Finish: finishRecord(step.Boundary), Attributes: attributeRecord(step.Attributes)})
	}
	if err := validatePersistentSourceBindings(ctx, in, p, record); err != nil {
		return nil, err
	}
	if _, err := replayPersistentCheckpointMode(ctx, in, nil, record, true); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(record)
	if err != nil {
		return nil, err
	}
	if len(raw) > maxPersistentDiplomaticCheckpointBytes {
		return nil, fmt.Errorf("persistent diplomatic checkpoint exceeds bound")
	}
	sum := sha256.Sum256(raw)
	return prepareControllerComponentWork(in, root, persistentDiplomaticWorkKey, raw, hex.EncodeToString(sum[:]))
}
