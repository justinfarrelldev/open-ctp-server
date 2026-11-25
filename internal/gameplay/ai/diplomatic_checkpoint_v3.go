package ai

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const nativeDiplomaticWorkKey = "diplomatic_runtime_v3"

type nativeDiplomaticCheckpoint struct {
	State        NativeDiplomaticState   `json:"state"`
	Base         *NativeDiplomaticState  `json:"base"`
	Transitions  []nativeDiplomaticDelta `json:"transitions"`
	ReadTurn     int                     `json:"read_turn"`
	ReadRevision int64                   `json:"read_revision"`
	ReadSequence int64                   `json:"read_sequence"`
	WorkSequence uint64                  `json:"work_sequence"`
	WorkHash     string                  `json:"work_hash"`
}

func validateNativeDiplomaticStructure(ctx context.Context, in ControllerInput, s NativeDiplomaticState) error {
	if err := validateDiplomaticCoreStructureFromBirth(ctx, in, s.Core, NativeDiplomacyVersion, s.Genesis.BirthTurn); err != nil {
		return err
	}
	if in.Projection.OwnDiplomaticGenesis == nil || !reflect.DeepEqual(s.Genesis, *in.Projection.OwnDiplomaticGenesis) {
		return fmt.Errorf("native source birth changed/unavailable")
	}
	if s.Core.NativeIdentityHash == "" || len(s.Core.Pending) != 0 || s.Directions == nil || s.Pacts == nil || s.FollowThrough == nil || len(s.FollowThrough) > 31 || len(s.Directions) > 62 || len(s.Pacts) > 217 {
		return fmt.Errorf("native summary missing actual identity/closed bounded direction/pact shape")
	}
	if err := validateNativePactFacts(s); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, d := range s.Directions {
		if _, err := d.Latest.Proposal.EffectiveOrderedTerms(); err != nil {
			return err
		}
		if d.Latest.Proposal.InitialSecond != nil && in.Projection.Rules.NativeInitialCompoundVersion != rules.NativeInitialCompoundVersion {
			return fmt.Errorf("compound checkpoint lacks pinned capability")
		}
		key := d.FromPlayerID + "\x00" + d.ToPlayerID
		if d.FromPlayerID == d.ToPlayerID || d.FromPlayerID != s.Core.Identity.PlayerID && d.ToPlayerID != s.Core.Identity.PlayerID || seen[key] || d.Generation == 0 || d.Latest.Proposal.ProtocolGeneration != d.Generation || d.Latest.Proposal.FromPlayerID != d.FromPlayerID || d.Latest.Proposal.ToPlayerID != d.ToPlayerID || d.Latest.Proposal.CreatedTurn < 1 || d.Latest.Proposal.CreatedTurn > s.Core.Turn || d.Birth.Sequence < 1 || d.Birth.Sequence > s.Core.Cursor.Sequence || d.Birth.ActorOrdinal < 0 {
			return fmt.Errorf("invalid native direction highwater/birth")
		}
		seen[key] = true
	}
	return nil
}
func nativeConstructorFromSummary(s NativeDiplomaticState) NativeDiplomacy {
	core := persistentConstructorFromSummary(s.Core)
	core.state.Version = NativeDiplomacyVersion
	core.state.Turn = s.Genesis.BirthTurn
	core.state.Revision = s.Genesis.BirthRevision
	core.state.Cursor = DiplomaticHistoryCursor{Sequence: s.Genesis.BirthSequence, ActorOrdinal: -1}
	core.state.ParentRevision = s.Genesis.BirthRevision
	core.state.Frontier = s.Genesis.BirthSequence
	return NativeDiplomacy{state: NativeDiplomaticState{Callbacks: s.Callbacks, Genesis: s.Genesis, Core: core.state, Directions: []NativeDiplomaticDirectionMemory{}, Pacts: []engine.DiplomaticPact{}, FollowThrough: []NativeDiplomaticFollowThroughMemory{}}}
}
func replayNativeCheckpoint(ctx context.Context, in ControllerInput, record nativeDiplomaticCheckpoint, fresh bool) (NativeDiplomacy, error) {
	if record.ReadTurn < 1 || record.ReadTurn > in.Projection.Turn || record.ReadRevision < 0 || record.ReadRevision > in.Projection.Revision || record.ReadSequence < 0 || record.ReadSequence > in.EventSequence || len(record.Transitions) > 16 || record.WorkSequence == 0 && record.WorkHash != "" || record.WorkSequence > 0 && !controllerHashValid(record.WorkHash) {
		return NativeDiplomacy{}, fmt.Errorf("invalid native checkpoint read/CAS frame")
	}
	frame := in
	frame.Projection.Turn = record.ReadTurn
	frame.Projection.Revision = record.ReadRevision
	frame.EventSequence = record.ReadSequence
	frame.Work = nil
	if record.WorkSequence > 0 {
		frame.Work = &engine.AIPlayerWork{PlayerID: in.Identity().PlayerID, Turn: record.ReadTurn, Sequence: record.WorkSequence, ContentHash: record.WorkHash}
	}
	m := nativeConstructorFromSummary(record.State)
	if record.Base != nil {
		m.state = *record.Base
		if err := validateNativeDiplomaticStructure(ctx, frame, m.state); err != nil {
			return NativeDiplomacy{}, err
		}
	}
	for _, step := range record.Transitions {
		count := 0
		if step.Page != nil {
			count++
		}
		if step.Attributes != nil {
			count++
		}
		if step.Finish != nil {
			count++
		}
		if count != 1 {
			return NativeDiplomacy{}, fmt.Errorf("ambiguous native delta")
		}
		var err error
		switch {
		case step.Page != nil:
			m, err = replayNativeDiplomacy(ctx, frame, nil, m, *step.Page)
		case step.Attributes != nil:
			if fresh {
				if e := validateFreshDiplomaticAttributeQuote(ctx, frame, m.state.Core, *step.Attributes); e != nil {
					return NativeDiplomacy{}, e
				}
			}
			m, err = advanceNativeDiplomaticAttributes(ctx, frame, nil, m, step.Attributes.boundary())
		default:
			m, err = finishNativeDiplomaticTurn(ctx, frame, nil, m, step.Finish.boundary())
		}
		if err != nil {
			return NativeDiplomacy{}, err
		}
	}
	if !reflect.DeepEqual(m.state, record.State) {
		return NativeDiplomacy{}, fmt.Errorf("native summary does not follow actual closed source delta replay")
	}
	if err := validateNativeDiplomaticStructure(ctx, in, record.State); err != nil {
		return NativeDiplomacy{}, err
	}
	return NativeDiplomacy{state: record.State}, nil
}
func nativeDiplomaticRecordFromRoot(ctx context.Context, in ControllerInput, root map[string]json.RawMessage) (*nativeDiplomaticCheckpoint, error) {
	raw, exists := root[nativeDiplomaticWorkKey]
	if !exists {
		return nil, nil
	}
	if err := validateNativeDiplomaticInput(ctx, in, nil); err != nil {
		return nil, err
	}
	if _, exists := root[persistentDiplomaticWorkKey]; exists {
		return nil, fmt.Errorf("mixed native/V2 diplomacy checkpoint")
	}
	var record nativeDiplomaticCheckpoint
	if err := decodeCanonicalControllerEnvelope(ctx, raw, maxPersistentDiplomaticCheckpointBytes, &record); err != nil {
		return nil, err
	}
	if _, err := replayNativeCheckpoint(ctx, in, record, false); err != nil {
		return nil, err
	}
	if err := validateControllerComponentTurn(in, record.State.Core.Turn); err != nil {
		return nil, err
	}
	return &record, nil
}
func validateNativeSourceBindings(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram, r nativeDiplomaticCheckpoint) error {
	callbacks, err := compileNativeDiplomaticCallbacks(ctx, p)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(callbacks, r.State.Callbacks) || r.Base != nil && !reflect.DeepEqual(callbacks, r.Base.Callbacks) {
		return fmt.Errorf("native own callback policy changed pinned source")
	}
	expected, err := compileDiplomaticSourceSnapshot(ctx, p, r.State.Core.PersonalityID)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(expected, r.State.Core.Source) {
		return fmt.Errorf("native source policy/catalog rebound")
	}
	common := persistentDiplomaticCheckpoint{State: r.State.Core}
	if r.Base != nil {
		base := r.Base.Core
		common.Base = &base
	}
	for _, step := range r.Transitions {
		if step.Finish != nil {
			common.Transitions = append(common.Transitions, diplomaticDeltaRecord{Finish: step.Finish})
		}
	}
	hash, err := actualNativeDiplomaticIdentityHash(in, in.Projection.OwnNativeIdentity)
	if err != nil {
		return err
	}
	if hash != r.State.Core.NativeIdentityHash {
		return fmt.Errorf("native saved actual identity changed")
	}
	if !reflect.DeepEqual(r.State.Genesis, *in.Projection.OwnDiplomaticGenesis) {
		return fmt.Errorf("native source birth changed")
	}
	return validateDiplomaticStrategySourceBindings(ctx, in, p, common)
}
func NativeDiplomacyFromWork(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram) (*NativeDiplomacy, error) {
	if p == nil {
		return nil, fmt.Errorf("native planner requires pinned source")
	}
	if err := validateNativeDiplomaticInput(ctx, in, p); err != nil {
		return nil, err
	}
	root, err := controllerWorkRoot(ctx, in)
	if err != nil {
		return nil, err
	}
	record, err := nativeDiplomaticRecordFromRoot(ctx, in, root)
	if err != nil || record == nil {
		return nil, err
	}
	if err := validateNativeSourceBindings(ctx, in, p, *record); err != nil {
		return nil, err
	}
	return &NativeDiplomacy{state: record.State}, nil
}
func PrepareNativeDiplomacyCheckpoint(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram, m NativeDiplomacy) (*engine.AIWorkTransition, error) {
	if p == nil {
		return nil, fmt.Errorf("native checkpoint requires pinned source")
	}
	if err := validateNativeDiplomaticInput(ctx, in, p); err != nil {
		return nil, err
	}
	root, err := controllerWorkRoot(ctx, in)
	if err != nil {
		return nil, err
	}
	old, err := nativeDiplomaticRecordFromRoot(ctx, in, root)
	if err != nil {
		return nil, err
	}
	record := nativeDiplomaticCheckpoint{State: m.Snapshot(), Transitions: append([]nativeDiplomaticDelta{}, m.draft...), ReadTurn: in.Projection.Turn, ReadRevision: in.Projection.Revision, ReadSequence: in.EventSequence}
	if in.Work != nil {
		record.WorkSequence = in.Work.Sequence
		record.WorkHash = in.Work.ContentHash
	}
	if old != nil {
		a, b := old.State.Core, m.state.Core
		if !reflect.DeepEqual(old.State.Callbacks, m.state.Callbacks) || a.Identity != b.Identity || a.NativeIdentityHash != b.NativeIdentityHash || a.PersonalityID != b.PersonalityID || !reflect.DeepEqual(a.Participants, b.Participants) || !reflect.DeepEqual(a.Source, b.Source) || !reflect.DeepEqual(a.InitialStrategy, b.InitialStrategy) {
			return nil, fmt.Errorf("native accepted identity/cohort/source/constructor rebound")
		}
		base := old.State
		record.Base = &base
	} else if m.state.Core.Identity != in.Identity() {
		return nil, fmt.Errorf("native birth cannot backfill missing history")
	}
	if err := validateNativeSourceBindings(ctx, in, p, record); err != nil {
		return nil, err
	}
	if _, err := replayNativeCheckpoint(ctx, in, record, true); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(record)
	if err != nil {
		return nil, err
	}
	if len(raw) > maxPersistentDiplomaticCheckpointBytes {
		return nil, fmt.Errorf("native checkpoint exceeds bound")
	}
	sum := sha256.Sum256(raw)
	return prepareControllerComponentWork(in, root, nativeDiplomaticWorkKey, raw, hex.EncodeToString(sum[:]))
}

func validateNativeDiplomaticDraft(ctx context.Context, previous ControllerInput, before map[string]json.RawMessage, next ControllerInput, after map[string]json.RawMessage) error {
	if bytes.Equal(before[nativeDiplomaticWorkKey], after[nativeDiplomaticWorkKey]) {
		return nil
	}
	old, err := nativeDiplomaticRecordFromRoot(ctx, previous, before)
	if err != nil {
		return err
	}
	record, err := nativeDiplomaticRecordFromRoot(ctx, next, after)
	if err != nil {
		return err
	}
	if record == nil {
		return fmt.Errorf("native diplomacy cannot discard actual generation history")
	}
	if record.ReadTurn != previous.Projection.Turn || record.ReadRevision != previous.Projection.Revision || record.ReadSequence != previous.EventSequence {
		return fmt.Errorf("native raw draft rebound read frame")
	}
	workSeq := uint64(0)
	workHash := ""
	if previous.Work != nil {
		workSeq = previous.Work.Sequence
		workHash = previous.Work.ContentHash
	}
	if record.WorkSequence != workSeq || record.WorkHash != workHash {
		return fmt.Errorf("native raw draft rebound work CAS")
	}
	if old == nil {
		if record.Base != nil {
			return fmt.Errorf("native raw birth cannot backfill history")
		}
		if err := validateNativeDiplomaticSourceBirth(previous, record.State); err != nil {
			return err
		}
	} else {
		if record.Base == nil || !reflect.DeepEqual(*record.Base, old.State) {
			return fmt.Errorf("native raw delta changed accepted base")
		}
		a, b := old.State.Core, record.State.Core
		if !reflect.DeepEqual(old.State.Callbacks, record.State.Callbacks) || a.Identity != b.Identity || a.NativeIdentityHash != b.NativeIdentityHash || a.PersonalityID != b.PersonalityID || !reflect.DeepEqual(a.Participants, b.Participants) || !reflect.DeepEqual(a.Source, b.Source) || !reflect.DeepEqual(a.InitialStrategy, b.InitialStrategy) {
			return fmt.Errorf("native raw draft rebound immutable actual source/constructor")
		}
	}
	_, err = replayNativeCheckpoint(ctx, previous, *record, true)
	return err
}

func validateNativeDiplomaticSourceBirth(in ControllerInput, s NativeDiplomaticState) error {
	a := in.diplomaticAdmission
	seq := uint64(0)
	hash := ""
	if in.Work != nil {
		seq = in.Work.Sequence
		hash = in.Work.ContentHash
	}
	if a == nil || a.genesis == nil || a.nativeCallbacks == nil || !reflect.DeepEqual(*a.nativeCallbacks, s.Callbacks) || !reflect.DeepEqual(*a.genesis, s.Genesis) || a.identity != in.Identity() || a.nativeIdentityHash != s.Core.NativeIdentityHash || a.version != in.Version || a.turn != in.Projection.Turn || a.revision != in.Projection.Revision || a.sequence != in.EventSequence || a.workSequence != seq || a.workHash != hash || !reflect.DeepEqual(a.participants, s.Core.Participants) || !reflect.DeepEqual(a.source, s.Core.Source) || !reflect.DeepEqual(a.constructor, s.Core.InitialStrategy) {
		return fmt.Errorf("native first birth lacks actual canonical source admission")
	}
	return nil
}
