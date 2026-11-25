package engine

import (
	"encoding/json"
	"fmt"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const nativeDiplomaticBeginCachesVersion = "ctp2-source-diplomatic-begin-caches-v1"

// Missing compartment is unknown. In a present compartment a nil slot is the
// explicit source invalid/end sentinel, NOT missing intelligence: BeginTurn
// assigns s_badResponse/s_badNewProposal and motivations.end() to ALL32 slots,
// including self, source0 and not-yet-born slots. Protocol refs are cached data,
// never ordinary body/callback authority or a second negotiation state machine.
// Genuine construction/reset and source motivation evaluation write this
// compartment. Response/proposal/iterator writers remain unsupported; actual
// motivation data never grants ordinary proposal or callback authority.
type NativeDiplomaticBeginCaches struct {
	Version              string                                                 `json:"version"`
	Motivations          []diplomacy.DiplomaticMotivation                       `json:"motivations"`
	LastMotivation       [rules.OriginalMaxPlayers]*uint32                      `json:"last_motivation"`
	MyLastResponse       [rules.OriginalMaxPlayers]*diplomacy.ProtocolReference `json:"my_last_response"`
	MyLastNewProposal    [rules.OriginalMaxPlayers]*diplomacy.ProtocolReference `json:"my_last_new_proposal"`
	MotivationEvaluation *NativeMotivationEvaluation                            `json:"motivation_evaluation,omitempty"`
	LastReset            *NativeSourceCallbackReference                         `json:"last_reset,omitempty"`
}

// Evaluation is actual produced data, not an execution/body permission token.
type NativeMotivationEvaluation struct {
	PolicyVersion string                                    `json:"policy_version,omitempty"`
	Exclusions    []diplomacy.DiplomaticMotivationExclusion `json:"exclusions,omitempty"`
	Callback      NativeSourceCallbackReference             `json:"callback"`
	Unavailable   []diplomacy.DiplomaticMotivationKind      `json:"unavailable"`
}

func (p *NativeMotivationEvaluation) UnmarshalJSON(raw []byte) error {
	type plain NativeMotivationEvaluation
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	_, hasPolicy := fields["policy_version"]
	_, hasExclusions := fields["exclusions"]
	if hasPolicy != hasExclusions || hasPolicy && (next.PolicyVersion != rules.NativeFairMotivationsVersion || next.Exclusions == nil) {
		return fmt.Errorf("fair motivation evaluation requires paired policy and exclusions")
	}
	if hasPolicy {
		expected, err := diplomacy.MotivationPolicyExclusions(next.PolicyVersion)
		if err != nil || !reflect.DeepEqual(next.Exclusions, expected) {
			return fmt.Errorf("invalid fair motivation exclusions")
		}
	}
	*p = NativeMotivationEvaluation(next)
	return nil
}

func newNativeDiplomaticBeginCaches() *NativeDiplomaticBeginCaches {
	return &NativeDiplomaticBeginCaches{Version: nativeDiplomaticBeginCachesVersion, Motivations: []diplomacy.DiplomaticMotivation{}}
}
func (p *NativeDiplomaticBeginCaches) UnmarshalJSON(raw []byte) error {
	type plain NativeDiplomaticBeginCaches
	var next plain
	if len(raw) > 64<<10 {
		return fmt.Errorf("source diplomatic begin caches exceed bound")
	}
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	for _, key := range []string{"last_motivation", "my_last_response", "my_last_new_proposal"} {
		var slots []json.RawMessage
		if err := json.Unmarshal(fields[key], &slots); err != nil || len(slots) != rules.OriginalMaxPlayers {
			return fmt.Errorf("source diplomatic begin requires32 %s slots", key)
		}
	}
	*p = NativeDiplomaticBeginCaches(next)
	return nil
}
func cloneNativeDiplomaticBeginCaches(p *NativeDiplomaticBeginCaches) *NativeDiplomaticBeginCaches {
	if p == nil {
		return nil
	}
	out := *p
	out.LastReset = copyMapValue(p.LastReset)
	if p.MotivationEvaluation != nil {
		evaluation := *p.MotivationEvaluation
		if p.MotivationEvaluation.Exclusions != nil {
			evaluation.Exclusions = append([]diplomacy.DiplomaticMotivationExclusion{}, p.MotivationEvaluation.Exclusions...)
		}
		if p.MotivationEvaluation.Unavailable != nil {
			evaluation.Unavailable = append([]diplomacy.DiplomaticMotivationKind{}, p.MotivationEvaluation.Unavailable...)
		}
		out.MotivationEvaluation = &evaluation
	}
	if p.Motivations != nil {
		out.Motivations = append([]diplomacy.DiplomaticMotivation{}, p.Motivations...)
		for n := range out.Motivations {
			out.Motivations[n].Gold = copyMapValue(p.Motivations[n].Gold)
			out.Motivations[n].CityID = copyMapValue(p.Motivations[n].CityID)
		}
	}
	for n := range out.LastMotivation {
		out.LastMotivation[n] = copyMapValue(p.LastMotivation[n])
		out.MyLastResponse[n] = copyMapValue(p.MyLastResponse[n])
		out.MyLastNewProposal[n] = copyMapValue(p.MyLastNewProposal[n])
	}
	return &out
}
func validateNativeDiplomaticBeginCaches(state State, row NativeDiplomaticParticipant, admitted ...*rules.RuntimeRules) error {
	caches := row.BeginCaches
	if caches == nil {
		return nil
	}
	// Outgoing response/proposal writers remain unjoined. Participant validation
	// checks a traversal's iterator writes against its producer and queue.
	expected := newNativeDiplomaticBeginCaches()
	expected.LastReset = caches.LastReset
	if caches.MotivationEvaluation != nil {
		expected.MotivationEvaluation = caches.MotivationEvaluation
		expected.Motivations = caches.Motivations
	}
	if row.Negotiations != nil && row.Negotiations.Traversal != nil {
		expected.LastMotivation = caches.LastMotivation
	}
	if !reflect.DeepEqual(caches, expected) {
		return fmt.Errorf("unsupported source diplomatic begin cache mutation")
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
	if err := validateNativeMotivationEvaluation(state, row, runtime, cursor); err != nil {
		return err
	}
	ref := caches.LastReset
	if ref == nil {
		return nil
	}
	ordinal, known := nativeSourceCallbackOrdinal(ref.EventKind, ref.Callback)
	if ref.Version != rules.NativeSourceEventsVersion || ref.Actor != row.PlayerID || ref.EventActor != row.PlayerID ||
		ref.EventKind != NativeSourceEventBeginTurn || ref.Callback != NativeSourceCallbackDiplomatPreparePolicies ||
		!known || ordinal != ref.CallbackOrdinal || ref.NativeIdentityHash != row.NativeIdentityHash ||
		ref.RulesHash != state.Rules.ContentHash || state.NativeDiplomacy == nil || ref.ProgramHash != state.NativeDiplomacy.CatalogHash {
		return fmt.Errorf("unbound source diplomatic begin reset namespace")
	}
	if ref.FrameStage != NativeSourceStageCallback || ref.MatchCycle != 0 || ref.PlayerRound < 0 || ref.PlayerRound > *cursor.SourceRound ||
		ref.FrameTurn < row.BirthTurn || ref.FrameTurn > state.Phase.Turn || ref.ParticipantInvocation == 0 || ref.ParticipantInvocation > cursor.Invocation {
		return fmt.Errorf("unbound source diplomatic begin reset clock")
	}
	if state.NativeSourceTurn == nil || state.NativeSourceTurn.Events == nil || ref.FrameGeneration == 0 ||
		ref.FrameGeneration > state.NativeSourceTurn.Generation || ref.EventSerial == 0 || ref.EventSerial >= state.NativeSourceTurn.Events.NextSerial {
		return fmt.Errorf("unbound source diplomatic begin reset frontier")
	}
	return nil
}

// Resumes an actual BeginTurn callback after ordinary research, or runs inline
// within the same owning session. Queue insertion is handler-owned: it cannot
// synchronously drain the unfinished parent, select a policy or grant a body.
func (session *nativeSourceResolutionSession) prepareDiplomaticPolicies() error {
	if err := session.check(); err != nil {
		return err
	}
	ref, err := CurrentNativeSourceCallbackReference(*session.state, session.actor, NativeSourceCallbackDiplomatPreparePolicies)
	if err != nil {
		return err
	}
	if err := validateNativeDiplomaticParticipants(*session.state); err != nil {
		return err
	}
	candidate := *session.state
	candidate.NativeDiplomacy = cloneNativeDiplomacyState(session.state.NativeDiplomacy)
	row := nativeDiplomaticParticipantFor(&candidate, session.actor)
	if row == nil {
		return ErrNativeDiplomaticParticipantUnavailable
	}
	if row.BeginCaches != nil && row.BeginCaches.LastReset != nil && reflect.DeepEqual(*row.BeginCaches.LastReset, ref) {
		return fmt.Errorf("source diplomatic begin already reset")
	}
	if err := resetNativeDiplomaticBeginCaches(row, ref); err != nil {
		return err
	}
	handler := *session
	handler.state = &candidate
	// Current typed reference above proves this is the resumed handler itself,
	// not an outside AddEvent caller supplying a processing flag or phase token.
	handler.processing = true
	if err := handler.insert(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventComputeMotivations, Actor: session.actor}); err != nil {
		return err
	}
	if err := enterNativeSourceCallback(&candidate, NativeSourceCallbackNextStrategic); err != nil {
		return err
	}
	if err := validateNativeDiplomaticParticipants(candidate); err != nil {
		return err
	}
	if err := session.ctx.Err(); err != nil {
		return err
	}
	session.state.NativeDiplomacy, session.state.NativeSourceTurn = candidate.NativeDiplomacy, candidate.NativeSourceTurn
	return nil
}

// The owning Begin callback supplies ref after live validation. Retirement
// and cache replacement must stay together; the ref is not an authority here.
func resetNativeDiplomaticBeginCaches(row *NativeDiplomaticParticipant, ref NativeSourceCallbackReference) error {
	if previous := row.Negotiations; previous != nil && previous.Traversal != nil {
		if !previous.Traversal.Complete || previous.OutstandingProposals != 0 || previous.Callback.ParticipantInvocation >= ref.ParticipantInvocation {
			return fmt.Errorf("cannot reset current or unfinished negotiation traversal")
		}
		// A traversal is working state owned by the previous motivation list,
		// not protocol history. Retire it together with that list.
		row.Negotiations = nil
	}
	row.BeginCaches = newNativeDiplomaticBeginCaches()
	row.BeginCaches.LastReset = &ref
	return nil
}
