package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Never serialized: a source hash alone cannot authenticate a partial source
// closure or a personality assignment supplied in raw work JSON.
type diplomaticSourceAdmission struct {
	nativeCallbacks    *NativeDiplomaticCallbackSource
	genesis            *engine.OwnNativeDiplomaticGenesisObservation
	identity           ControllerIdentity
	nativeIdentityHash string
	historyVersion     string
	version            string
	turn               int
	revision, sequence int64
	workSequence       uint64
	workHash           string
	participants       []string
	source             DiplomaticSourceSnapshot
	constructor        RetainedOriginalStrategicPolicy
}

// AdmitOriginalDiplomaticSource is a TRUSTED control-flow boundary, not a
// cryptographic personality-assignment oracle. The authoritative constructor /
// locked-submit adapter must obtain constructor from this owner's actual fresh
// canonical policy assignment, NEVER from caller work, palette or a default.
// That production adapter is not supplied by this component. The immutable
// owned closure lets first-birth batch validation remain program-free.
// Admit before the first diplomatic birth append, against its exact work CAS.
func AdmitOriginalDiplomaticSource(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram, constructor RetainedOriginalStrategicPolicy) (ControllerInput, error) {
	return admitDiplomaticSourceForHistory(ctx, in, p, constructor, engine.AIDiplomaticObservationVersion2)
}
func AdmitNativeDiplomaticSource(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram) (ControllerInput, error) {
	if err := validateNativeDiplomaticInput(ctx, in, p); err != nil {
		return ControllerInput{}, err
	}
	admitted, err := AdmitNativeDiplomaticSourceGenesis(ctx, in, p)
	if err != nil {
		return ControllerInput{}, err
	}
	callbacks, err := compileNativeDiplomaticCallbacks(ctx, p)
	if err != nil {
		return ControllerInput{}, err
	}
	admitted.diplomaticAdmission.nativeCallbacks = &callbacks
	return admitted, nil
}
func admitDiplomaticSourceForHistory(ctx context.Context, in ControllerInput, p *rules.OriginalAIProgram, constructor RetainedOriginalStrategicPolicy, historyVersion string) (ControllerInput, error) {
	if p == nil {
		return ControllerInput{}, fmt.Errorf("source admission requires actual pinned program")
	}
	if err := validateDiplomaticCoreInput(ctx, in, p, historyVersion); err != nil {
		return ControllerInput{}, err
	}
	if in.EventSequence != 0 || in.Projection.Revision != 0 || in.Projection.Turn != 1 {
		return ControllerInput{}, fmt.Errorf("diplomatic source admission requires fresh actual constructor snapshot")
	}
	identityHash, err := actualDiplomaticIdentityHash(in, constructor.PersonalityID)
	if err != nil {
		return ControllerInput{}, err
	}
	expected, _, err := InitializeOriginalStrategicPolicy(ctx, p, constructor.PersonalityID)
	if err != nil {
		return ControllerInput{}, err
	}
	if !reflect.DeepEqual(expected, constructor) {
		return ControllerInput{}, fmt.Errorf("source admission constructor differs from actual native initial strategy")
	}
	participants, err := initialDiplomaticParticipants(in)
	if err != nil {
		return ControllerInput{}, err
	}
	source, err := compileDiplomaticSourceSnapshot(ctx, p, constructor.PersonalityID)
	if err != nil {
		return ControllerInput{}, err
	}
	raw, err := json.Marshal(source)
	if err != nil {
		return ControllerInput{}, err
	}
	var owned DiplomaticSourceSnapshot
	if err := json.Unmarshal(raw, &owned); err != nil {
		return ControllerInput{}, err
	}
	expected.Composition.Overlays = append([]string{}, expected.Composition.Overlays...)
	a := &diplomaticSourceAdmission{historyVersion: historyVersion, identity: in.Identity(), nativeIdentityHash: identityHash, version: in.Version, turn: in.Projection.Turn, revision: in.Projection.Revision, sequence: in.EventSequence, participants: participants, source: owned, constructor: expected}
	if in.Work != nil {
		a.workSequence = in.Work.Sequence
		a.workHash = in.Work.ContentHash
	}
	in.diplomaticAdmission = a
	return in, nil
}
func validateDiplomaticSourceBirth(in ControllerInput, state PersistentDiplomaticState) error {
	a := in.diplomaticAdmission
	sequence := uint64(0)
	hash := ""
	if in.Work != nil {
		sequence = in.Work.Sequence
		hash = in.Work.ContentHash
	}
	identityHash, err := actualDiplomaticIdentityHash(in, state.PersonalityID)
	if err != nil {
		return err
	}
	if a == nil || in.Projection.Diplomacy == nil || a.historyVersion != in.Projection.Diplomacy.DiplomaticHistoryVersion || a.nativeIdentityHash != identityHash || state.NativeIdentityHash != identityHash || a.identity != in.Identity() || a.version != in.Version || a.turn != in.Projection.Turn || a.revision != in.Projection.Revision || a.sequence != in.EventSequence || a.workSequence != sequence || a.workHash != hash {
		return fmt.Errorf("missing/stale diplomatic constructor source admission")
	}
	if !reflect.DeepEqual(state.Participants, a.participants) || state.PersonalityID != a.constructor.PersonalityID || !reflect.DeepEqual(state.InitialStrategy, a.constructor) || !reflect.DeepEqual(state.Source, a.source) {
		return fmt.Errorf("raw diplomatic birth changed admitted personality/constructor/source coefficients")
	}
	return nil
}

func initialDiplomaticParticipants(in ControllerInput) ([]string, error) {
	result := []string{}
	seen := map[string]bool{}
	for _, player := range in.Projection.Players {
		if player.IsBarbarian {
			continue
		}
		if player.ID == "" || seen[player.ID] {
			return nil, fmt.Errorf("invalid native constructor participant identities")
		}
		seen[player.ID] = true
		result = append(result, player.ID)
	}
	if len(result) == 0 || len(result) > 32 || !seen[in.Identity().PlayerID] {
		return nil, fmt.Errorf("native constructor requires actual initial participant identities")
	}
	sort.Strings(result)
	return result, nil
}

func actualDiplomaticIdentityHash(in ControllerInput, personality string) (string, error) {
	identity := in.Projection.OwnNativeIdentity
	if identity == nil {
		return "", nil
	}
	if identity.PlayerID != in.Identity().PlayerID || identity.GameID != in.GameID || identity.RulesHash != in.RulesHash || identity.CatalogHash != in.CatalogHash || identity.PersonalityID != personality || identity.CreatedTurn != 1 {
		return "", fmt.Errorf("actual owned identity/personality/constructor scope mismatch")
	}
	for _, player := range in.Projection.Players {
		if player.ID != identity.PlayerID {
			continue
		}
		if player.NationID != "" && player.NationID != identity.NationID || player.NativeIndex != nil && *player.NativeIndex != identity.NativeIndex || player.CivilizationID != "" && player.CivilizationID != identity.CivilizationID {
			return "", fmt.Errorf("actual owned native identity rebound from public participant")
		}
	}
	return engine.NativePlayerIdentityHash(*identity)
}
