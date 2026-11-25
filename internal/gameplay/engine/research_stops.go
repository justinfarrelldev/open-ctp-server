package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// An OFFER binds the sender; a REQUEST binds the receiver. Reciprocal lookup
// does not turn one accepted directional promise into a mutual restriction.
type ResearchStopAgreement struct {
	SourceClock  *NativeSourceAgreementClock `json:"source_clock,omitempty"`
	Version      string                      `json:"version"`
	ResearcherID string                      `json:"researcher_id"`
	PartnerID    string                      `json:"partner_id"`
	AdvanceID    string                      `json:"advance_id"`
	StartedTurn  int                         `json:"started_turn"`
	EndedTurn    *int                        `json:"ended_turn"`
}

func (stop *ResearchStopAgreement) UnmarshalJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return fmt.Errorf("research stop agreement must be an object")
	}
	fields := map[string]json.RawMessage{}
	for d.More() {
		keyToken, err := d.Token()
		if err != nil {
			return err
		}
		key, ok := keyToken.(string)
		if !ok {
			return fmt.Errorf("invalid research stop field")
		}
		if _, seen := fields[key]; seen {
			return fmt.Errorf("duplicate research stop field")
		}
		switch key {
		case "version", "researcher_id", "partner_id", "advance_id", "started_turn", "ended_turn", "source_clock":
		default:
			return fmt.Errorf("unknown/aliased research stop field")
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		if key == "source_clock" && bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("null source research stop clock")
		}
		fields[key] = value
	}
	if _, err := d.Token(); err != nil {
		return err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("trailing research stop agreement")
	}
	for _, key := range []string{"version", "researcher_id", "partner_id", "advance_id", "started_turn", "ended_turn"} {
		value, known := fields[key]
		if !known || key != "ended_turn" && bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("missing/null research stop field")
		}
	}
	type plain ResearchStopAgreement
	var next plain
	body, _ := json.Marshal(fields)
	closed := json.NewDecoder(bytes.NewReader(body))
	closed.DisallowUnknownFields()
	if err := closed.Decode(&next); err != nil {
		return err
	}
	if next.Version != rules.OriginalResearchStopsVersion || next.ResearcherID == "" || next.PartnerID == "" || next.AdvanceID == "" || next.StartedTurn < 0 {
		return fmt.Errorf("unsupported/incomplete research stop agreement")
	}
	*stop = ResearchStopAgreement(next)
	return nil
}
func cloneResearchStops(stops []ResearchStopAgreement) []ResearchStopAgreement {
	if stops == nil {
		return nil
	}
	out := append([]ResearchStopAgreement{}, stops...)
	for i := range out {
		out[i].SourceClock = cloneNativeSourceAgreementClock(out[i].SourceClock)
		if out[i].EndedTurn != nil {
			end := *out[i].EndedTurn
			out[i].EndedTurn = &end
		}
	}
	return out
}

type OwnResearchStopsProjection struct {
	Version    string                  `json:"version"`
	PlayerID   string                  `json:"player_id"`
	Revision   int64                   `json:"revision"`
	Turn       int                     `json:"turn"`
	Complete   bool                    `json:"complete"`
	Agreements []ResearchStopAgreement `json:"agreements"`
}

func (i *Inspector) OwnResearchStops(playerID string) *OwnResearchStopsProjection {
	if i == nil || i.runtime == nil || i.runtime.ResearchStopsVersion != rules.OriginalResearchStopsVersion || i.state.ResearchStopsVersion != rules.OriginalResearchStopsVersion {
		return nil
	}
	if _, known := playerByIDValue(i.state, playerID); !known {
		return nil
	}
	out := &OwnResearchStopsProjection{Version: rules.OriginalResearchStopsVersion, PlayerID: playerID, Revision: i.state.Revision, Turn: i.state.Phase.Turn, Complete: true, Agreements: []ResearchStopAgreement{}}
	for _, relation := range i.state.Diplomacy {
		if relation.PlayerAID != playerID && relation.PlayerBID != playerID {
			continue
		}
		out.Agreements = append(out.Agreements, cloneResearchStops(relation.ResearchStops)...)
	}
	return out
}
func isResearchStopKind(kind string) bool {
	return kind == "offer-stop-research" || kind == "request-stop-research"
}
func researchStopsReady(state State) bool {
	if state.ResearchStopsVersion != rules.OriginalResearchStopsVersion {
		return false
	}
	r, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	return err == nil && r.ResearchStopsVersion == rules.OriginalResearchStopsVersion
}

// InitializeResearchStops establishes an explicit EMPTY native matrix at fresh
// new-game birth. Nil/old state never means no historical research promises.
func InitializeResearchStops(state State) (State, error) {
	r, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	if err != nil {
		return State{}, err
	}
	if r.ResearchStopsVersion == "" {
		return state, nil
	}
	if err := ValidateState(state); err != nil {
		return State{}, err
	}
	if state.ResearchStopsVersion == rules.OriginalResearchStopsVersion {
		return state, nil
	}
	if state.Revision != 0 || state.EventSequence != 0 || state.Phase.Turn != 1 || len(state.Proposals) != 0 {
		return State{}, fmt.Errorf("research stop baseline requires fresh new-game state")
	}
	for _, relation := range state.Diplomacy {
		if len(relation.ResearchStops) != 0 {
			return State{}, fmt.Errorf("research stop baseline cannot replace history")
		}
	}
	next, err := canonicalClone(state)
	if err != nil {
		return State{}, err
	}
	next.ResearchStopsVersion = rules.OriginalResearchStopsVersion
	if err := ValidateState(next); err != nil {
		return State{}, err
	}
	return next, nil
}
func validateResearchStops(state State) error {
	return validateResearchStopsPrepared(state, nil)
}

func validateResearchStopsPrepared(state State, prepared *stateValidationRules) error {
	present := state.ResearchStopsVersion != ""
	for _, relation := range state.Diplomacy {
		present = present || len(relation.ResearchStops) > 0
	}
	for _, proposal := range state.Proposals {
		if state.DiplomaticProtocol != nil && nativeAdvanceTerm(proposal.Kind) {
			continue
		}
		present = present || isResearchStopKind(proposal.Kind) || proposal.AdvanceID != ""
	}
	if !present {
		return nil
	}
	if state.ResearchStopsVersion != rules.OriginalResearchStopsVersion {
		return fmt.Errorf("research stops require pinned initialized native history")
	}
	compiled, err := validationRuntime(state, prepared, true)
	if err != nil {
		return err
	}
	r := *compiled
	if r.ResearchStopsVersion != rules.OriginalResearchStopsVersion {
		return fmt.Errorf("research stops require pinned initialized native history")
	}
	for _, proposal := range state.Proposals {
		if state.DiplomaticProtocol != nil && nativeAdvanceTerm(proposal.Kind) {
			continue
		}
		if isResearchStopKind(proposal.Kind) && proposal.CreatedTurn > state.Phase.Turn {
			return fmt.Errorf("research stop proposal date is future")
		}
		if err := validateResearchStopTerms(state, r, proposal.Kind, proposal.AdvanceID); err != nil {
			return err
		}
	}
	for _, relation := range state.Diplomacy {
		if len(relation.ResearchStops) > 2 {
			return fmt.Errorf("research stop matrix has duplicate directional slots")
		}
		seen := map[string]bool{}
		for _, stop := range relation.ResearchStops {
			pair := stop.ResearcherID == relation.PlayerAID && stop.PartnerID == relation.PlayerBID || stop.ResearcherID == relation.PlayerBID && stop.PartnerID == relation.PlayerAID
			if stop.Version != rules.OriginalResearchStopsVersion || !pair || seen[stop.ResearcherID] || isBarbarianPlayer(state, stop.ResearcherID) || isBarbarianPlayer(state, stop.PartnerID) || stop.StartedTurn < 0 || stop.StartedTurn > state.Phase.Turn || stop.EndedTurn != nil && (*stop.EndedTurn < stop.StartedTurn || *stop.EndedTurn > state.Phase.Turn) {
				return fmt.Errorf("invalid research stop identity/clock/directional slot")
			}
			if err := validateNativeSourceAgreementClock(state, &r, stop.SourceClock, stop.EndedTurn != nil); err != nil {
				return err
			}
			if _, known := r.Advance(stop.AdvanceID); !known {
				return fmt.Errorf("research stop advance outside pinned DB")
			}
			seen[stop.ResearcherID] = true
		}
	}
	return nil
}
func validateResearchStopTerms(state State, runtime rules.RuntimeRules, kind, advanceID string) error {
	if !isResearchStopKind(kind) {
		if advanceID != "" {
			return fmt.Errorf("unused research stop terms on unrelated proposal")
		}
		return nil
	}
	if state.ResearchStopsVersion != rules.OriginalResearchStopsVersion || runtime.ResearchStopsVersion != rules.OriginalResearchStopsVersion {
		return fmt.Errorf("native stop agreement history is unknown")
	}
	if _, known := runtime.Advance(advanceID); !known {
		return fmt.Errorf("research stop needs pinned advance")
	}
	return nil
}
func enactResearchStop(state *State, relation *DiplomaticRelation, proposal DiplomaticProposal) error {
	researcher, partner := proposal.FromPlayerID, proposal.ToPlayerID
	if proposal.Kind == "request-stop-research" {
		researcher, partner = partner, researcher
	}
	clock, err := newNativeSourceAgreementClock(*state)
	if err != nil {
		return err
	}
	stop := ResearchStopAgreement{SourceClock: clock, Version: rules.OriginalResearchStopsVersion, ResearcherID: researcher, PartnerID: partner, AdvanceID: proposal.AdvanceID, StartedTurn: state.Phase.Turn}
	for i := range relation.ResearchStops {
		if relation.ResearchStops[i].ResearcherID == researcher {
			relation.ResearchStops[i] = stop
			return nil
		}
	}
	relation.ResearchStops = append(relation.ResearchStops, stop)
	return nil
}
func cancelResearchStops(state *State, actorID, targetID string) (string, json.RawMessage, error) {
	if !researchStopsReady(*state) || !playersCanRelate(*state, actorID, targetID) {
		return "", nil, fmt.Errorf("research stop cancellation unavailable")
	}
	relation := relationForPlayers(*state, actorID, targetID)
	if relation == nil {
		return "", nil, fmt.Errorf("research stop relation unavailable")
	}
	// Native CancelAgreement visits BOTH directional OFFER slots. Do not create
	// fake rows/end dates for absent entries or rebind an already observed end.
	for i := range relation.ResearchStops {
		if relation.ResearchStops[i].EndedTurn == nil {
			clock, err := closeNativeSourceAgreementClock(*state, relation.ResearchStops[i].SourceClock)
			if err != nil {
				return "", nil, err
			}
			relation.ResearchStops[i].SourceClock = clock
			recordDiplomaticStopEnd(state, relation.ResearchStops[i])
			end := state.Phase.Turn
			relation.ResearchStops[i].EndedTurn = &end
		}
	}
	body, _ := json.Marshal(contactPayload{TargetPlayerID: targetID})
	return "diplomacy.research_stop_cancelled", body, nil
}
