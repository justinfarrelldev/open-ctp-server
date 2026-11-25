package engine

import (
	"fmt"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const nativeDiplomaticPolicyCandidatesVersion = "ctp2-source-diplomatic-policy-candidates-v1"

// Source AiState scalars plus explicitly separate observer-confidence metadata.
// Source -1 sentinels are literal data, not guessed row0 or a selected policy.
// Strategic and joined default-diplomatic candidates are written by real source
// selection events. Neither list nor its confidence grants policy/body authority.
type NativeDiplomaticAIState struct {
	// Observer-safe deviation from privileged foreign-strength reads (AI-001).
	// A chosen estimated policy is not an unresolved candidate or body grant.
	Estimated      bool  `json:"estimated,omitempty"`
	Priority       int32 `json:"priority"`
	DBIndex        int32 `json:"db_index"`
	SpyStringID    int32 `json:"spy_string_id"`
	AdviceStringID int32 `json:"advice_string_id"`
	NewsStringID   int32 `json:"news_string_id"`
}
type NativeDiplomaticPolicyCandidates struct {
	LastDiplomaticDeferral  *NativeSourceCallbackReference `json:"last_diplomatic_deferral,omitempty"`
	LastDiplomaticSelection *NativeSourceCallbackReference `json:"last_diplomatic_selection,omitempty"`
	DiplomaticIncomplete    bool                           `json:"diplomatic_incomplete,omitempty"`
	LastStrategicSelection  *NativeSourceCallbackReference `json:"last_strategic_selection,omitempty"`
	StrategicIncomplete     bool                           `json:"strategic_incomplete,omitempty"`
	Version                 string                         `json:"version"`
	Strategic               []NativeDiplomaticAIState      `json:"strategic"`
	Diplomatic              *NativeDiplomaticAIState       `json:"diplomatic,omitempty"`
	LastStrategicReset      *NativeSourceCallbackReference `json:"last_strategic_reset,omitempty"`
	LastDiplomaticSchedule  *NativeSourceCallbackReference `json:"last_diplomatic_schedule,omitempty"`
}

func badNativeDiplomaticAIState() *NativeDiplomaticAIState {
	return &NativeDiplomaticAIState{Priority: -1, DBIndex: -1, SpyStringID: -1, AdviceStringID: -1, NewsStringID: -1}
}
func newNativeDiplomaticPolicyCandidates() *NativeDiplomaticPolicyCandidates {
	return &NativeDiplomaticPolicyCandidates{Version: nativeDiplomaticPolicyCandidatesVersion, Strategic: []NativeDiplomaticAIState{}, Diplomatic: badNativeDiplomaticAIState()}
}
func (p *NativeDiplomaticPolicyCandidates) UnmarshalJSON(raw []byte) error {
	type plain NativeDiplomaticPolicyCandidates
	var value plain
	if len(raw) > 64<<10 {
		return fmt.Errorf("source policy candidates exceed bound")
	}
	if err := decodeNativeGenesisObject(raw, &value); err != nil {
		return err
	}
	*p = NativeDiplomaticPolicyCandidates(value)
	return nil
}
func (p *NativeDiplomaticAIState) UnmarshalJSON(raw []byte) error {
	type plain NativeDiplomaticAIState
	var value plain
	if err := decodeNativeGenesisObject(raw, &value); err != nil {
		return err
	}
	*p = NativeDiplomaticAIState(value)
	return nil
}
func cloneNativeDiplomaticPolicyCandidates(p *NativeDiplomaticPolicyCandidates) *NativeDiplomaticPolicyCandidates {
	if p == nil {
		return nil
	}
	out := *p
	if p.Strategic != nil {
		out.Strategic = append([]NativeDiplomaticAIState{}, p.Strategic...)
	}
	out.LastDiplomaticDeferral = copyMapValue(p.LastDiplomaticDeferral)
	out.LastDiplomaticSelection = copyMapValue(p.LastDiplomaticSelection)
	out.Diplomatic = copyMapValue(p.Diplomatic)
	out.LastStrategicSelection = copyMapValue(p.LastStrategicSelection)
	out.LastStrategicReset = copyMapValue(p.LastStrategicReset)
	out.LastDiplomaticSchedule = copyMapValue(p.LastDiplomaticSchedule)
	return &out
}
func validateNativeDiplomaticPolicyCandidates(state State, row NativeDiplomaticParticipant, admitted ...*rules.RuntimeRules) error {
	p := row.PolicyCandidates
	if p == nil {
		return nil
	}
	if p.Version != nativeDiplomaticPolicyCandidatesVersion || (p.LastStrategicSelection == nil && (len(p.Strategic) != 0 || p.StrategicIncomplete)) || p.LastDiplomaticSelection == nil && (p.DiplomaticIncomplete || p.Diplomatic != nil && !reflect.DeepEqual(p.Diplomatic, badNativeDiplomaticAIState())) {
		return fmt.Errorf("unsupported source policy candidate mutation")
	}
	runtime, err := nativeValidationRuntime(state, admitted)
	if err != nil {
		return err
	}
	cursor, err := nativeParticipantCursorFor(state, row.PlayerID, runtime)
	if err != nil {
		return err
	}
	if runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || cursor == nil || cursor.SourceRound == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if err := validateNativeDiplomaticSelection(state, row, runtime, cursor); err != nil {
		return err
	}
	if err := validateNativeStrategicSelection(state, row, runtime, cursor); err != nil {
		return err
	}
	if p.LastStrategicReset != nil && p.Strategic == nil {
		return fmt.Errorf("completed strategic reset lost known empty list")
	}
	for _, entry := range []struct {
		ref  *NativeSourceCallbackReference
		kind NativeSourceCallbackKind
	}{
		{p.LastStrategicReset, NativeSourceCallbackNextStrategic},
		{p.LastDiplomaticSchedule, NativeSourceCallbackNextDiplomatic},
	} {
		ref := entry.ref
		if ref == nil {
			continue
		}
		if err := validateNativeSourcePolicyScheduleReference(state, row, cursor, *ref, entry.kind); err != nil {
			return err
		}
	}
	return nil
}
