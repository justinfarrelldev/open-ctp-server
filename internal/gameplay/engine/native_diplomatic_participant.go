package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

var ErrNativeDiplomaticParticipantUnavailable = errors.New("actual all-participant diplomatic callback unavailable")

type NativeDiplomaticParticipant struct {
	Greetings           *NativeDiplomaticGreetings        `json:"greetings,omitempty"`
	Hotwar              *NativeDiplomaticHotwarHistory    `json:"hotwar,omitempty"`
	Coldwar             *NativeDiplomaticColdwarHistory   `json:"coldwar,omitempty"`
	Nuclear             *NativeSourceNuclearState         `json:"nuclear,omitempty"`
	Negotiations        *NativeSourceNegotiations         `json:"negotiations,omitempty"`
	EndEmbargoOutcome   *NativeSourceCallbackReference    `json:"end_embargo_outcome,omitempty"`
	SourceOfferHistory  []nativeSourceOfferReceipt        `json:"source_offer_history,omitempty"`
	WorldUnion          *NativeDiplomaticWorldUnion       `json:"world_union,omitempty"`
	LastAgreementCheck  *NativeSourceCallbackReference    `json:"last_agreement_check,omitempty"`
	Self                *NativeDiplomaticSelf             `json:"self,omitempty"`
	Incursion           *NativeDiplomaticIncursion        `json:"incursion,omitempty"`
	PolicyCandidates    *NativeDiplomaticPolicyCandidates `json:"policy_candidates,omitempty"`
	BeginCaches         *NativeDiplomaticBeginCaches      `json:"begin_caches,omitempty"`
	LastWonderInfluence *NativeSourceCallbackReference    `json:"last_wonder_influence,omitempty"`
	Piracy              *NativeDiplomaticPiracyHistory    `json:"piracy,omitempty"`
	Attributes          *NativeDiplomaticAttributeSummary `json:"attributes,omitempty"`
	PlayerRequests      *NativeDiplomaticPlayerRequests   `json:"player_requests,omitempty"`
	LastCallback        *NativeSourceCallbackReference    `json:"last_callback,omitempty"`
	PlayerID            string                            `json:"player_id"`
	NationID            string                            `json:"nation_id"`
	NativeIdentityHash  string                            `json:"native_identity_hash"`
	BirthTurn           int                               `json:"birth_turn"`
	BirthRevision       int64                             `json:"birth_revision"`
	BirthSequence       int64                             `json:"birth_sequence"`
	Turn                int                               `json:"turn"`
	Invocation          uint64                            `json:"invocation"`
	Core                diplomacy.ParticipantCore         `json:"core"`
}
type NativeDiplomacyState struct {
	GreetingBirth *NativeDiplomaticGreetingBirth `json:"greeting_birth,omitempty"`
	Wars          *NativeDiplomaticWarHistory    `json:"wars,omitempty"`
	Version       string                         `json:"version"`
	GameID        int64                          `json:"game_id"`
	RulesHash     string                         `json:"rules_hash"`
	CatalogHash   string                         `json:"catalog_hash"`
	Actors        []NativeDiplomaticParticipant  `json:"actors"`
}

func (p *NativeDiplomaticParticipant) UnmarshalJSON(raw []byte) error {
	type plain NativeDiplomaticParticipant
	var v plain
	if err := decodeNativeGenesisObject(raw, &v); err != nil {
		return err
	}
	*p = NativeDiplomaticParticipant(v)
	return nil
}

const maxNativeDiplomacyBytes = 32 << 20

func (p *NativeDiplomacyState) UnmarshalJSON(raw []byte) error {
	type plain NativeDiplomacyState
	var v plain
	if len(raw) > maxNativeDiplomacyBytes {
		return fmt.Errorf("all-participant diplomacy cache exceeds bound")
	}
	if err := decodeNativeGenesisObject(raw, &v); err != nil {
		return err
	}
	*p = NativeDiplomacyState(v)
	return nil
}
func cloneNativeDiplomacyState(p *NativeDiplomacyState) *NativeDiplomacyState {
	if p == nil {
		return nil
	}
	next := *p
	next.GreetingBirth = cloneNativeDiplomaticGreetingBirth(p.GreetingBirth)
	next.Wars = cloneNativeDiplomaticWars(p.Wars)
	next.Actors = append([]NativeDiplomaticParticipant{}, p.Actors...)
	for n := range next.Actors {
		next.Actors[n] = cloneNativeDiplomaticParticipant(next.Actors[n])
	}
	return &next
}
func cloneNativeDiplomaticParticipant(row NativeDiplomaticParticipant) NativeDiplomaticParticipant {
	row.Greetings = cloneNativeDiplomaticGreetings(row.Greetings)
	row.Hotwar = cloneNativeDiplomaticHotwarHistory(row.Hotwar)
	row.Coldwar = copyMapValue(row.Coldwar)
	if row.Nuclear != nil {
		v := *row.Nuclear
		v.LastConsideration = copyMapValue(row.Nuclear.LastConsideration)
		row.Nuclear = &v
	}
	row.WorldUnion = cloneNativeDiplomaticWorldUnion(row.WorldUnion)
	row.LastAgreementCheck = copyMapValue(row.LastAgreementCheck)
	row.Self = cloneNativeDiplomaticSelf(row.Self)
	row.Incursion = copyMapValue(row.Incursion)
	row.Piracy = cloneNativeDiplomaticPiracy(row.Piracy)
	row.Negotiations = cloneNativeNegotiations(row.Negotiations)
	row.EndEmbargoOutcome = copyMapValue(row.EndEmbargoOutcome)
	row.SourceOfferHistory = append([]nativeSourceOfferReceipt(nil), row.SourceOfferHistory...)
	row.BeginCaches = cloneNativeDiplomaticBeginCaches(row.BeginCaches)
	row.PolicyCandidates = cloneNativeDiplomaticPolicyCandidates(row.PolicyCandidates)
	row.Attributes = cloneNativeDiplomaticAttributeSummary(row.Attributes)
	row.Core = diplomacy.CloneParticipantCore(row.Core)
	row.LastCallback = copyMapValue(row.LastCallback)
	row.LastWonderInfluence = copyMapValue(row.LastWonderInfluence)
	row.PlayerRequests = cloneNativeDiplomaticPlayerRequests(row.PlayerRequests)
	return row
}
func nativeDiplomaticParticipantSelected(r *rules.RuntimeRules) bool {
	return r != nil && r.NativeDiplomaticParticipantVersion == rules.NativeDiplomaticParticipantVersion
}
func nativeDiplomaticParticipantFor(s *State, actor string) *NativeDiplomaticParticipant {
	if s.NativeDiplomacy == nil {
		return nil
	}
	for n := range s.NativeDiplomacy.Actors {
		if s.NativeDiplomacy.Actors[n].PlayerID == actor {
			return &s.NativeDiplomacy.Actors[n]
		}
	}
	return nil
}

// Only genuine pre-event source construction. Every actor already needs the
// actual canonical country constructor/birth, not a manufactured cursor or an
// old current snapshot. The parent startup owns that constructor integration.
func InitializeNativeDiplomaticParticipants(ctx context.Context, s *State, p *rules.OriginalAIProgram) error {
	if ctx == nil || s == nil {
		return ErrNativeDiplomaticParticipantUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.NativeDiplomacy != nil || s.Revision != 0 || s.EventSequence != 0 || s.Phase.Turn != 1 || len(s.Units) != 0 || len(s.Cities) != 0 || s.NativeSourcePreflight || s.AIObservationTrace != nil {
		return ErrNativeDiplomaticParticipantUnavailable
	}
	runtime, err := runtimeRulesForState(*s)
	if err != nil {
		return err
	}
	if !nativeDiplomaticParticipantSelected(runtime) || p == nil || s.DiplomaticProtocol == nil || s.NativeSourceTurn == nil || p.ContentHash() != s.DiplomaticProtocol.CatalogHash {
		return ErrNativeDiplomaticParticipantUnavailable
	}
	actual, err := runtime.NativeController.Program()
	if err != nil || actual.ContentHash() != p.ContentHash() {
		return ErrNativeDiplomaticParticipantUnavailable
	}
	if err := validateDiplomaticProtocol(*s); err != nil {
		return err
	}
	cohort, err := nativeDiplomaticParticipantCohort(*s)
	if err != nil {
		return err
	}
	next := &NativeDiplomacyState{Version: rules.NativeDiplomaticParticipantVersion, GameID: s.DiplomaticProtocol.GameID, RulesHash: s.Rules.ContentHash, CatalogHash: p.ContentHash(), Actors: []NativeDiplomaticParticipant{}}
	next.Wars, err = constructNativeDiplomaticWars(*s, runtime)
	if err != nil {
		return err
	}
	for _, player := range cohort {
		if err := ctx.Err(); err != nil {
			return err
		}
		cursor, err := nativeParticipantCursorFor(*s, player.ID, runtime)
		if err != nil || cursor == nil || cursor.Genesis.Turn != s.Phase.Turn || cursor.Genesis.Revision != s.Revision || cursor.Genesis.Sequence != s.EventSequence || cursor.Phase != NativeParticipantPhaseBegin || cursor.Pending != nil {
			return ErrNativeDiplomaticParticipantUnavailable
		}
		peers := []string{}
		for _, other := range cohort {
			if other.ID != player.ID {
				peers = append(peers, other.ID)
			}
		}
		row, err := newNativeDiplomaticParticipant(player, cursor, peers, runtime)
		if err != nil {
			return err
		}
		next.Actors = append(next.Actors, row)
	}
	candidate := *s
	candidate.NativeDiplomacy = next
	next.GreetingBirth = constructNativeDiplomaticGreetingBirth(candidate, runtime)
	if err := validateNativeDiplomaticParticipants(candidate); err != nil {
		return err
	}
	s.NativeDiplomacy = next
	return nil
}

// Internal nested validators may reuse the SAME already-admitted owned static
// runtime. Standalone entry still compiles the exact actual pin; no shared
// cache graph, validation result, state history or authority is retained.
func nativeValidationRuntime(s State, admitted []*rules.RuntimeRules) (*rules.RuntimeRules, error) {
	if len(admitted) > 0 && admitted[0] != nil {
		return admitted[0], nil
	}
	return readOnlyRuntimeForState(s)
}

// Local to one read-only validation call. Resolve at the first consumer so
// missing or malformed history is reported in the original check order.
// Borrowed cursors do not escape the scan, including for foreign emitters.
type diplomaticCursorScan struct {
	state   *State
	runtime *rules.RuntimeRules
	actors  map[string]*NativeParticipantCursor
}

func (v *diplomaticCursorScan) cursor(actor string) (*NativeParticipantCursor, error) {
	if c := v.actors[actor]; c != nil {
		return c, nil
	}
	c, err := validatedParticipantCursor(*v.state, actor, v.runtime)
	if err == nil && c != nil {
		if v.actors == nil {
			v.actors = make(map[string]*NativeParticipantCursor)
		}
		v.actors[actor] = c
	}
	return c, err
}

func validateNativeDiplomaticParticipants(s State, admitted ...*rules.RuntimeRules) error {
	scan := participantScan(&s, admitted)
	return scan.validateDiplomaticParticipants()
}

func participantScan(s *State, admitted []*rules.RuntimeRules) diplomaticCursorScan {
	scan := diplomaticCursorScan{state: s}
	if len(admitted) != 0 {
		scan.runtime = admitted[0]
	}
	return scan
}

func (scan *diplomaticCursorScan) loadRuntime() error {
	if scan.runtime != nil {
		return nil
	}
	r, err := readOnlyRuntimeForState(*scan.state)
	scan.runtime = r
	return err
}

func (scan *diplomaticCursorScan) validateDiplomaticParticipants() error {
	s := *scan.state
	p := s.NativeDiplomacy
	if p == nil {
		return nil
	}
	if err := scan.loadRuntime(); err != nil {
		return err
	}
	runtime := scan.runtime
	if !nativeDiplomaticParticipantSelected(runtime) || p.Version != rules.NativeDiplomaticParticipantVersion || p.RulesHash != s.Rules.ContentHash || s.DiplomaticProtocol == nil || p.GameID != s.DiplomaticProtocol.GameID || p.CatalogHash != s.DiplomaticProtocol.CatalogHash || p.Actors == nil || len(p.Actors) != len(s.Players) || len(p.Actors) > rules.OriginalMaxPlayers {
		return fmt.Errorf("unbound all-participant diplomatic cache")
	}
	if err := validateNativeGreetingBirth(s, runtime); err != nil {
		return err
	}
	if err := validateNativeDiplomaticWars(s, runtime); err != nil {
		return err
	}
	cohort, err := nativeDiplomaticParticipantCohort(s, runtime)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for index, row := range p.Actors {
		if row.PlayerID != cohort[index].ID || len(row.Core.Peers) != len(cohort)-1 {
			return fmt.Errorf("diplomatic constructor cohort/order rebound")
		}
		peerIndex := 0
		for _, other := range cohort {
			if other.ID == row.PlayerID {
				continue
			}
			if row.Core.Peers[peerIndex].PlayerID != other.ID {
				return fmt.Errorf("diplomatic constructor peer cohort/order rebound")
			}
			peerIndex++
		}
		player, ok := playerByIDValue(s, row.PlayerID)
		if !ok || seen[row.PlayerID] || player.NationID != row.NationID {
			return fmt.Errorf("invalid diplomatic participant namespace")
		}
		seen[row.PlayerID] = true
		if err := validateNativeDiplomaticGreetingShape(s, row); err != nil {
			return err
		}
		if err := validateNativeDiplomaticWorldUnion(s, row, runtime); err != nil {
			return err
		}
		if err := validateNativeSourceAgreementCheck(s, row, runtime); err != nil {
			return err
		}
		if err := scan.validateSelf(row); err != nil {
			return err
		}
		if err := validateNativeDiplomaticIncursion(s, row, runtime); err != nil {
			return err
		}
		if err := scan.validatePolicyCandidates(row); err != nil {
			return err
		}
		if row.Negotiations != nil {
			if err := validateNativeSourceNegotiations(s, row, runtime); err != nil {
				return err
			}
		}
		if row.Hotwar != nil && runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion {
			return fmt.Errorf("unbound source hotwar history")
		}
		if err := validateNativeDiplomaticHotwarValues(row.Hotwar); err != nil {
			return err
		}
		if (row.Coldwar != nil) != (runtime.NativeColdwarHistoryVersion == rules.NativeColdwarHistoryVersion) {
			return fmt.Errorf("coldwar observation history differs from the participant pin")
		}
		if err := validateNativeDiplomaticColdwarValues(row.Coldwar); err != nil {
			return err
		}
		if err := validateNativeSourceNuclearState(s, row, runtime); err != nil {
			return err
		}
		if err := scan.validateBeginCaches(row); err != nil {
			return err
		}
		if err := scan.validatePlayerRequests(row); err != nil {
			return err
		}
		cursor, err := scan.cursor(row.PlayerID)
		if err != nil || cursor == nil || row.NativeIdentityHash != cursor.NativeIdentityHash || row.BirthTurn != cursor.Genesis.Turn || row.BirthRevision != cursor.Genesis.Revision || row.BirthSequence != cursor.Genesis.Sequence || row.Turn < row.BirthTurn || row.Turn > cursor.Turn || row.Invocation == 0 || row.Invocation > cursor.Invocation {
			return ErrNativeDiplomaticParticipantUnavailable
		}
		if err := validateNativeSourceOfferHistory(s, row, cursor, runtime); err != nil {
			return err
		}
		if err := validateNativeEndEmbargoOutcome(s, row, cursor, runtime); err != nil {
			return err
		}
		if err := validateNativeDiplomaticPiracy(s, row); err != nil {
			return err
		}
		if err := validateNativeDiplomaticAttributeSummary(s, row, cursor); err != nil {
			return err
		}
		if err := scan.validateWonderInfluenceReference(row, row.LastWonderInfluence, false); err != nil {
			return err
		}
		if row.LastCallback == nil {
			if err := validateNativeDiplomaticUnbegunCore(row); err != nil {
				return err
			}
		} else {
			ref := row.LastCallback
			if ref.Callback != NativeSourceCallbackDiplomatAttributes && ref.Callback != NativeSourceCallbackDiplomatPiracy && ref.Callback != NativeSourceCallbackDiplomatRegard {
				return fmt.Errorf("retained diplomatic callback is not an implemented cache writer")
			}
			if s.NativeSourceTurn == nil || s.NativeSourceTurn.Events == nil || ref.EventSerial >= s.NativeSourceTurn.Events.NextSerial || ref.ParticipantInvocation == 0 || ref.FrameTurn < row.BirthTurn || ref.EventKind != NativeSourceEventBeginTurn || ref.EventActor != row.PlayerID || ref.MatchCycle != 0 {
				return fmt.Errorf("impossible retained diplomatic callback frontier")
			}
			ordinal, callbackKnown := nativeSourceCallbackOrdinal(ref.EventKind, ref.Callback)
			if runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || cursor.SourceRound == nil || !callbackKnown || ordinal != ref.CallbackOrdinal || ref.PlayerRound > *cursor.SourceRound || ref.FrameGeneration == 0 || s.NativeSourceTurn == nil || ref.FrameGeneration > s.NativeSourceTurn.Generation || ref.FrameStage != NativeSourceStageCallback || ref.Version != rules.NativeSourceEventsVersion || ref.EventSerial == 0 {
				return fmt.Errorf("invalid retained source diplomatic callback shape")
			}
			if ref.Actor != row.PlayerID || ref.NativeIdentityHash != row.NativeIdentityHash || ref.RulesHash != p.RulesHash || ref.ProgramHash != p.CatalogHash || ref.FrameTurn > s.Phase.Turn || ref.PlayerRound < 0 || ref.ParticipantInvocation > cursor.Invocation || row.Core.Phase != string(ref.Callback) {
				return fmt.Errorf("unbound retained diplomatic callback")
			}
			if err := diplomacy.ValidateParticipantCore(context.Background(), row.Core, int64(ref.PlayerRound)); err != nil {
				return err
			}
		}
	}
	return nil
}
func nativeDiplomaticParticipantCohort(s State, admitted ...*rules.RuntimeRules) ([]Player, error) {
	if err := validateNativePlayerIndices(s, admitted...); err != nil {
		return nil, err
	}
	cohort := append([]Player{}, s.Players...)
	for _, p := range cohort {
		if p.NativeIndex == nil {
			return nil, ErrNativeDiplomaticParticipantUnavailable
		}
	}
	sort.Slice(cohort, func(i, j int) bool { return *cohort[i].NativeIndex < *cohort[j].NativeIndex })
	return cohort, nil
}

func OwnNativeDiplomaticParticipant(s State, actor string) (*NativeDiplomaticParticipant, error) {
	runtime, err := runtimeRulesForState(s)
	if err != nil {
		return nil, err
	}
	return ownNativeDiplomaticParticipant(s, actor, runtime)
}

func ownNativeDiplomaticParticipant(s State, actor string, runtime *rules.RuntimeRules) (*NativeDiplomaticParticipant, error) {
	if !nativeDiplomaticParticipantSelected(runtime) {
		return nil, nil
	}
	if s.NativeDiplomacy == nil {
		return nil, ErrNativeDiplomaticParticipantUnavailable
	}
	if err := validateNativeDiplomaticParticipants(s, runtime); err != nil {
		return nil, err
	}
	row := nativeDiplomaticParticipantFor(&s, actor)
	if row == nil {
		return nil, ErrNativeDiplomaticParticipantUnavailable
	}
	next := cloneNativeDiplomaticParticipant(*row)
	return &next, nil
}
func (i *Inspector) OwnNativeDiplomaticParticipant(actor string) (*NativeDiplomaticParticipant, error) {
	if i == nil {
		return nil, nil
	}
	return ownNativeDiplomaticParticipant(i.state, actor, i.runtime)
}

// Root scanning prevents encoding/json's last-field/case-fold behavior from
// silently selecting a different canonical authority envelope.
func validateNativeDiplomaticParticipantJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return fmt.Errorf("native diplomacy state requires object")
	}
	seen := false
	for d.More() {
		token, err = d.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err = d.Decode(&value); err != nil {
			return err
		}
		name := token.(string)
		if !strings.EqualFold(name, "native_diplomacy") {
			continue
		}
		if seen || name != "native_diplomacy" || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("ambiguous/null native diplomatic participants")
		}
		seen = true
	}
	return nil
}
