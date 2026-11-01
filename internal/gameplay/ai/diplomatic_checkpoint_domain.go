package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"reflect"
)

func validateDiplomaticV1Structure(ctx context.Context, input ControllerInput, m DiplomaticRuntime) error {
	if _, err := controllerWorkRoot(ctx, input); err != nil {
		return err
	}
	s := m.state
	if s.Version != DiplomaticRuntimeVersion ||
		s.Identity != input.Identity() ||
		s.Turn != 1 ||
		s.Turn > input.Projection.Turn ||
		s.Revision < 0 ||
		s.Revision > input.Projection.Revision ||
		s.Cursor.Sequence < 0 ||
		s.Cursor.Sequence > input.EventSequence ||
		s.Cursor.ActorOrdinal < -1 ||
		s.Frontier < s.Cursor.Sequence ||
		s.Frontier > input.EventSequence ||
		s.Draining != (s.Cursor.Sequence != s.Frontier ||
			s.Cursor.ActorOrdinal != -1) ||
		len(s.Facts) > maxDiplomaticRuntimeFacts {
		return fmt.Errorf("invalid diplomatic runtime checkpoint bounds")
	}
	derived := DiplomaticRuntimeState{Identity: s.Identity, Turn: s.Turn}
	cursor := DiplomaticHistoryCursor{ActorOrdinal: -1}
	revision := int64(0)
	for _, entry := range s.Facts {
		if err := ctx.Err(); err != nil {
			return err
		}
		next := DiplomaticHistoryCursor{Sequence: entry.Sequence, ActorOrdinal: entry.Observation.Ordinal}
		if entry.Sequence < 1 ||
			entry.Revision < 1 ||
			cursor.Sequence == entry.Sequence && entry.Revision != revision ||
			entry.Revision < revision ||
			entry.Revision > s.Revision ||
			entry.Observation.Ordinal < 0 ||
			compareDiplomaticCursor(next, cursor) <= 0 ||
			compareDiplomaticCursor(next, s.Cursor) > 0 ||
			cursor.Sequence != next.Sequence && next.ActorOrdinal != 0 ||
			cursor.Sequence == next.Sequence && next.ActorOrdinal != cursor.ActorOrdinal+1 {
			return fmt.Errorf("invalid diplomatic checkpoint event chronology")
		}
		if err := applyDiplomaticFact(&derived, entry); err != nil {
			return err
		}
		cursor = next
		revision = entry.Revision
	}
	if !reflect.DeepEqual(s.Peers, derived.Peers) || !reflect.DeepEqual(s.Pending, derived.Pending) || !reflect.DeepEqual(s.Results, derived.Results) {
		return fmt.Errorf("diplomatic checkpoint state differs from actual retained evidence")
	}
	return nil
}
func diplomaticV1DomainMemory(ctx context.Context, in ControllerInput, root map[string]json.RawMessage) (*DiplomaticRuntime, error) {
	raw, present := root[diplomaticRuntimeWorkKey]
	if !present {
		return nil, nil
	}
	var s DiplomaticRuntimeState
	if err := decodeCanonicalControllerEnvelope(ctx, raw, engine.MaxAIWorkBytes/2, &s); err != nil {
		return nil, err
	}
	m := DiplomaticRuntime{state: s}
	if err := validateDiplomaticV1Structure(ctx, in, m); err != nil {
		return nil, err
	}
	if err := validateControllerComponentTurn(in, s.Turn); err != nil {
		return nil, err
	}
	return &m, nil
}

// Parent batch admission calls this without compiling an unrelated catalog.
// Public planners still validate the exact pinned source program/personality.
func validateDiplomaticControllerRoot(ctx context.Context, in ControllerInput, root map[string]json.RawMessage) error {
	if _, err := diplomaticV1DomainMemory(ctx, in, root); err != nil {
		return err
	}
	if _, err := persistentDiplomaticRecordFromRoot(ctx, in, root); err != nil {
		return err
	}
	_, err := nativeDiplomaticRecordFromRoot(ctx, in, root)
	return err
}
func validateDiplomaticControllerDraft(ctx context.Context, previous ControllerInput, before map[string]json.RawMessage, next ControllerInput, after map[string]json.RawMessage) error {
	if err := validateNativeDiplomaticDraft(ctx, previous, before, next, after); err != nil {
		return err
	}
	if err := validatePersistentDiplomaticDraft(ctx, previous, before, next, after); err != nil {
		return err
	}
	if bytes.Equal(before[diplomaticRuntimeWorkKey], after[diplomaticRuntimeWorkKey]) {
		return nil
	}
	old, err := diplomaticV1DomainMemory(ctx, previous, before)
	if err != nil {
		return err
	}
	m, err := diplomaticV1DomainMemory(ctx, next, after)
	if err != nil {
		return err
	}
	if m == nil {
		return fmt.Errorf("diplomatic work cannot discard its history/tombstones")
	}
	if old == nil {
		if previous.EventSequence != 0 || previous.Projection.Revision != 0 || len(m.state.Facts) != 0 || m.state.Cursor != (DiplomaticHistoryCursor{ActorOrdinal: -1}) {
			return fmt.Errorf("raw diplomatic birth lacks genuine constructor")
		}
		return nil
	}
	if old.state.PersonalityID != m.state.PersonalityID || m.state.Turn != old.state.Turn || m.state.Revision < old.state.Revision || compareDiplomaticCursor(m.state.Cursor, old.state.Cursor) < 0 || len(m.state.Facts) < len(old.state.Facts) {
		return fmt.Errorf("raw diplomatic work rebound/rewound")
	}
	for n, f := range old.state.Facts {
		if !reflect.DeepEqual(f, m.state.Facts[n]) {
			return fmt.Errorf("raw diplomatic work rewrote retained evidence")
		}
	}
	return nil
}

func validatePersistentDiplomaticDraft(ctx context.Context, previous ControllerInput, before map[string]json.RawMessage, next ControllerInput, after map[string]json.RawMessage) error {
	if bytes.Equal(before[persistentDiplomaticWorkKey], after[persistentDiplomaticWorkKey]) {
		return nil
	}
	old, err := persistentDiplomaticRecordFromRoot(ctx, previous, before)
	if err != nil {
		return err
	}
	record, err := persistentDiplomaticRecordFromRoot(ctx, next, after)
	if err != nil {
		return err
	}
	if record == nil {
		return fmt.Errorf("persistent diplomatic history cannot be discarded")
	}
	sequence := uint64(0)
	hash := ""
	if previous.Work != nil {
		sequence = previous.Work.Sequence
		hash = previous.Work.ContentHash
	}
	if record.WorkSequence != sequence || record.WorkHash != hash || record.ReadSequence != previous.EventSequence || record.ReadRevision != previous.Projection.Revision || record.ReadTurn != previous.Projection.Turn {
		return fmt.Errorf("persistent delta rebound original CAS/read snapshot")
	}
	if old == nil {
		if err := validateDiplomaticSourceBirth(previous, record.State); err != nil {
			return err
		}
		if previous.EventSequence != 0 || previous.Projection.Revision != 0 || record.Base != nil {
			return fmt.Errorf("persistent delta invented nonfresh birth")
		}
	} else {
		if record.Base == nil || !reflect.DeepEqual(old.State, *record.Base) || !reflect.DeepEqual(old.State.Participants, record.State.Participants) || old.State.NativeIdentityHash != record.State.NativeIdentityHash || old.State.Identity != record.State.Identity || old.State.PersonalityID != record.State.PersonalityID || !reflect.DeepEqual(old.State.Source, record.State.Source) || !reflect.DeepEqual(old.State.InitialStrategy, record.State.InitialStrategy) {
			return fmt.Errorf("persistent delta rewrote its accepted base/source/personality")
		}
	}
	_, err = replayPersistentCheckpointMode(ctx, previous, nil, *record, true)
	return err
}
