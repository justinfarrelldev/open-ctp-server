package engine

import (
	"encoding/json"
	"fmt"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const AIDiplomaticObservationVersion3 = "ctp2-ai-own-diplomatic-events-v3"

type AIDiplomaticProtocolObservation struct {
	NuclearOutcome *NativeDiplomaticNuclearAttempt        `json:"nuclear_outcome,omitempty"`
	NuclearLaunch  *NativeDiplomaticNuclearLaunchEvidence `json:"nuclear_launch,omitempty"`
	FollowThrough  *NativeDiplomaticFollowThroughEvidence `json:"follow_through,omitempty"`
	Version        string                                 `json:"version"`
	Negotiation    *NativeNegotiationEvidence             `json:"negotiation,omitempty"`
	Embargo        *NativeEmbargoEvidence                 `json:"embargo,omitempty"`
}
type NativeNegotiationEvidence struct {
	InitialSecond          *DiplomaticTerm         `json:"initial_second,omitempty"`
	InitialCompoundVersion string                  `json:"initial_compound_version,omitempty"`
	ActorPlayerID          string                  `json:"actor_player_id"`
	Generation             uint64                  `json:"generation"`
	Stage                  string                  `json:"stage"`
	First                  DiplomaticTerm          `json:"first"`
	Second                 *DiplomaticTerm         `json:"second"`
	CounterCreatedTurn     *int                    `json:"counter_created_turn"`
	Threat                 *DiplomaticThreatDetail `json:"threat"`
	ResolvedTurn           *int                    `json:"resolved_turn"`
	Enacted                []DiplomaticTerm        `json:"enacted"`
	Pacts                  []DiplomaticPact        `json:"pacts"`
	ResearchStops          []ResearchStopAgreement `json:"research_stops"`
}
type NativeEmbargoEvidence struct {
	ActorPlayerID string           `json:"actor_player_id"`
	Embargo       bool             `json:"embargo"`
	Pacts         []DiplomaticPact `json:"pacts"`
	RoutesEnded   []string         `json:"routes_ended"`
}

func (v *AIDiplomaticProtocolObservation) UnmarshalJSON(raw []byte) error {
	var value AIDiplomaticProtocolObservation
	if err := decodeDiplomaticObject(raw, map[string]any{"version": &value.Version}, map[string]any{"negotiation": &value.Negotiation, "embargo": &value.Embargo, "follow_through": &value.FollowThrough, "nuclear_outcome": &value.NuclearOutcome, "nuclear_launch": &value.NuclearLaunch}); err != nil {
		return err
	}
	*v = value
	return nil
}
func (v *NativeNegotiationEvidence) UnmarshalJSON(raw []byte) error {
	var value NativeNegotiationEvidence
	if err := decodeDiplomaticNullableObject(raw, map[string]any{"actor_player_id": &value.ActorPlayerID, "generation": &value.Generation, "stage": &value.Stage, "first": &value.First, "second": &value.Second, "counter_created_turn": &value.CounterCreatedTurn, "threat": &value.Threat, "resolved_turn": &value.ResolvedTurn, "enacted": &value.Enacted, "pacts": &value.Pacts, "research_stops": &value.ResearchStops}, map[string]any{"initial_second": &value.InitialSecond, "initial_compound_version": &value.InitialCompoundVersion}, map[string]bool{"second": true, "counter_created_turn": true, "threat": true, "resolved_turn": true}); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	_, hasSecond := fields["initial_second"]
	_, hasVersion := fields["initial_compound_version"]
	if hasSecond != hasVersion || hasVersion && (value.InitialCompoundVersion != rules.NativeInitialCompoundVersion || value.InitialSecond == nil) {
		return fmt.Errorf("initial compound requires paired SECOND and known discriminator")
	}
	*v = value
	return nil
}
func (v *NativeEmbargoEvidence) UnmarshalJSON(raw []byte) error {
	var value NativeEmbargoEvidence
	if err := decodeDiplomaticRequiredObject(raw, map[string]any{"actor_player_id": &value.ActorPlayerID, "embargo": &value.Embargo, "pacts": &value.Pacts, "routes_ended": &value.RoutesEnded}); err != nil {
		return err
	}
	*v = value
	return nil
}
func diplomaticV3(s *State) bool {
	return s != nil && s.AIControl != nil && s.AIControl.DiplomaticHistoryVersion == AIDiplomaticObservationVersion3
}
func detailedDiplomaticHistory(s *State) bool { return diplomaticV2(s) || diplomaticV3(s) }
func InitializeDiplomaticHistoryV3(s State) (State, error) {
	if s.AIControl == nil || s.AIControl.DiplomaticHistoryVersion != "" || s.DiplomaticProtocol == nil || s.DiplomaticProtocol.Version != rules.OriginalDiplomaticCommandsVersion || s.Revision != 0 || s.EventSequence != 0 || s.Phase.Turn != 1 || len(s.AIControl.Players) != 0 || len(s.Proposals) != 0 || len(s.Diplomacy) != 0 || len(s.Policy.Wars) != 0 {
		return State{}, fmt.Errorf("native V3 history requires actual fresh protocol constructor")
	}
	next, err := canonicalClone(s)
	if err != nil {
		return State{}, err
	}
	next.AIControl.DiplomaticHistoryVersion = AIDiplomaticObservationVersion3
	return next, nil
}
func nativePairPacts(s State, a, b string) []DiplomaticPact {
	result := []DiplomaticPact{}
	if s.DiplomaticProtocol == nil {
		return result
	}
	a, b = sortedPlayers(a, b)
	for _, p := range s.DiplomaticProtocol.Pacts {
		if p.A != a || p.B != b {
			continue
		}
		result = append(result, p.Clone())
	}
	return result
}
func recordNativeNegotiationObservation(s *State, c Command, n DiplomaticNegotiation) {
	if !diplomaticV3(s) {
		return
	}
	proposal := n.Proposal
	evidence := &NativeNegotiationEvidence{ActorPlayerID: c.ActorPlayerID, Generation: proposal.ProtocolGeneration, Stage: n.Stage, First: proposal.FirstTerm(), Enacted: []DiplomaticTerm{}, Pacts: nativePairPacts(*s, proposal.FromPlayerID, proposal.ToPlayerID), ResearchStops: []ResearchStopAgreement{}}
	if proposal.InitialSecond != nil {
		second := proposal.InitialSecond.Clone()
		evidence.InitialSecond = &second
		evidence.InitialCompoundVersion = rules.NativeInitialCompoundVersion
	}
	if proposal.Counter != nil {
		second := proposal.Counter.Second
		evidence.Second = &second
		round := proposal.Counter.CreatedTurn
		evidence.CounterCreatedTurn = &round
	}
	if proposal.Threat != nil {
		v := *proposal.Threat
		evidence.Threat = &v
	}
	if n.ResolvedTurn != nil {
		x := *n.ResolvedTurn
		evidence.ResolvedTurn = &x
	}
	if n.Stage == diplomaticAccepted || n.Stage == diplomaticThreatAccepted {
		if n.Stage == diplomaticAccepted {
			evidence.Enacted, _ = proposal.EffectiveOrderedTerms()
		} else {
			evidence.Enacted = append(evidence.Enacted, evidence.First)
		}
	}
	if relation := relationForPlayers(*s, proposal.FromPlayerID, proposal.ToPlayerID); relation != nil {
		evidence.ResearchStops = append(evidence.ResearchStops, cloneResearchStops(relation.ResearchStops)...)
	}
	accepted := n.ResponseAccept != nil && *n.ResponseAccept
	recordAIDiplomaticObservation(s, AIDiplomaticObservation{Kind: "native-protocol", FromPlayerID: proposal.FromPlayerID, ToPlayerID: proposal.ToPlayerID, ProposalID: proposal.ID, Term: proposal.Kind, AdvanceID: proposal.AdvanceID, CreatedTurn: proposal.CreatedTurn, Accept: accepted, Native: &AIDiplomaticProtocolObservation{Version: rules.OriginalDiplomaticCommandsVersion, Negotiation: evidence}})
}
func recordNativeEmbargoObservation(s *State, from, to string, value bool, ended []string) {
	if !diplomaticV3(s) {
		return
	}
	recordAIDiplomaticObservation(s, AIDiplomaticObservation{Kind: "native-protocol", FromPlayerID: from, ToPlayerID: to, Native: &AIDiplomaticProtocolObservation{Version: rules.OriginalDiplomaticCommandsVersion, Embargo: &NativeEmbargoEvidence{ActorPlayerID: from, Embargo: value, Pacts: nativePairPacts(*s, from, to), RoutesEnded: append([]string{}, ended...)}}})
}
func ValidateAIDiplomaticObservationV3(f AIDiplomaticObservation, actor string, turn int) error {
	if err := validateDiplomaticFactReferences(f); err != nil {
		return err
	}
	if f.Kind != "native-protocol" {
		if f.Native != nil {
			return fmt.Errorf("unexpected native protocol payload")
		}
		if f.Kind == "war" || f.Kind == "peace" {
			if f.Evidence == nil {
				return fmt.Errorf("missing actual native war/pact boundary")
			}
			copy := f
			copy.Evidence = nil
			return ValidateAIDiplomaticObservation(copy, actor, turn)
		}
		return ValidateAIDiplomaticObservationV2(f, actor, turn)
	}
	if f.PlayerID != actor || actor == "" || (actor != f.FromPlayerID && actor != f.ToPlayerID) || f.FromPlayerID == "" || f.ToPlayerID == "" || f.FromPlayerID == f.ToPlayerID || f.Turn < 1 || f.Turn > turn || f.Evidence != nil || f.Reason != "" || f.Native == nil || f.Native.Version != rules.OriginalDiplomaticCommandsVersion || nativeDiplomaticVariantCount(f.Native) != 1 {
		return fmt.Errorf("foreign/unbound native protocol observation")
	}
	if f.Native.NuclearOutcome != nil || f.Native.NuclearLaunch != nil {
		return validateNativeNuclearObservation(f, actor)
	}
	if e := f.Native.FollowThrough; e != nil {
		if actor != f.FromPlayerID || f.ProposalID != "" || f.Term != "" || f.AdvanceID != "" || f.CreatedTurn != 0 || f.Accept || e.PhaseGeneration == 0 || e.Threats == nil || len(e.Threats) < 1 || len(e.Threats) > 3 || e.Removed == nil || len(e.Removed) > 3 {
			return fmt.Errorf("foreign/invalid own follow-through effect evidence")
		}
		refs := map[string]bool{}
		kinds := map[string]string{}
		lastKind := -1
		for _, ref := range e.Threats {
			kindOrder := nativeDiplomaticThreatKindOrder(ref.Kind)
			if kindOrder <= lastKind || ref.FromPlayerID != actor || ref.ToPlayerID != f.ToPlayerID || ref.Generation == 0 || ref.ProposalID == "" || ref.ID != ref.ProposalID+":threat:"+ref.Kind || !validDiplomaticThreatKind(ref.Kind) || ref.CreatedTurn < 1 || ref.CreatedTurn > f.Turn || refs[ref.ID] {
				return fmt.Errorf("unbound own follow-through threat birth")
			}
			lastKind = kindOrder
			refs[ref.ID] = true
			kinds[ref.Kind] = ref.ID
		}
		removed := map[string]bool{}
		for _, id := range e.Removed {
			if !refs[id] || removed[id] {
				return fmt.Errorf("follow-through removed foreign/duplicate threat")
			}
			removed[id] = true
		}
		if (e.Nuclear != nil) != (kinds["destroy-city"] != "") {
			return fmt.Errorf("destroy follow-through lacks exact typed nuclear decision")
		}
		if a := e.Nuclear; a != nil {
			if err := validateNativeNuclearAttempt(*a, f.Turn); err != nil {
				return err
			}
			if a.PlayerID != actor || a.TargetPlayerID != f.ToPlayerID || a.PhaseGeneration != e.PhaseGeneration || a.CreatedTurn != f.Turn || a.Status == "cancelled" || a.Status == "rejected" || a.Status == "launched" || a.Status == "fizzle" || a.Status == "crashed" {
				return fmt.Errorf("pure nuclear intent fabricated physical outcome")
			}
			found := false
			for _, ref := range e.Threats {
				if ref.Kind == "destroy-city" {
					found = ref == a.Threat
				}
			}
			if !found {
				return fmt.Errorf("nuclear intent borrowed another actual threat")
			}
		}
		if kinds["trade-embargo"] != "" && !removed[kinds["trade-embargo"]] || kinds["destroy-city"] != "" && !removed[kinds["destroy-city"]] || e.WarDeclared && !removed[kinds["declare-war"]] || e.EmbargoSet && (!removed[kinds["trade-embargo"]] || e.WarDeclared) {
			return fmt.Errorf("follow-through credited unbound effect")
		}
		return nil
	}
	if e := f.Native.Embargo; e != nil {
		if e.ActorPlayerID != f.FromPlayerID || f.ProposalID != "" || f.Term != "" || f.AdvanceID != "" || f.CreatedTurn != 0 || f.Accept || e.Pacts == nil || e.RoutesEnded == nil {
			return fmt.Errorf("invalid actual embargo observation")
		}
		return validateNativePactEvidence(f, e.Pacts)
	}
	e := f.Native.Negotiation
	if e.Generation == 0 || f.ProposalID == "" || f.CreatedTurn < 1 || f.CreatedTurn > f.Turn || e.First.Kind != f.Term || e.First.AdvanceID != f.AdvanceID || ValidateNativeDiplomaticTermShape(e.First) != nil || e.Enacted == nil || e.Pacts == nil || e.ResearchStops == nil || len(e.Enacted) > 2 || len(e.ResearchStops) > 2 {
		return fmt.Errorf("invalid actual native negotiation birth/terms")
	}
	if (e.InitialSecond == nil) != (e.InitialCompoundVersion == "") || e.InitialSecond != nil && (e.InitialCompoundVersion != rules.NativeInitialCompoundVersion || ValidateNativeDiplomaticTermShape(*e.InitialSecond) != nil || e.Second != nil || e.CounterCreatedTurn != nil || e.Threat != nil) {
		return fmt.Errorf("invalid initial compound provenance/discriminator")
	}
	if e.Second != nil && ValidateNativeDiplomaticTermShape(*e.Second) != nil {
		return fmt.Errorf("invalid typed native second term")
	}
	if (e.Second == nil) != (e.CounterCreatedTurn == nil) || e.CounterCreatedTurn != nil && (*e.CounterCreatedTurn < f.CreatedTurn || *e.CounterCreatedTurn > f.Turn) {
		return fmt.Errorf("native counter date/birth mismatch")
	}
	if e.Threat != nil && (!validDiplomaticThreatKind(e.Threat.Kind) || e.Threat.Kind == "destroy-city" != (e.Threat.CityID != "")) {
		return fmt.Errorf("invalid typed native threat detail")
	}
	expectedActor := f.ToPlayerID
	enacted := []DiplomaticTerm{}
	switch e.Stage {
	case diplomaticAwaitReceiver:
		expectedActor = f.FromPlayerID
		if e.Second != nil || e.Threat != nil || f.Accept || e.ResolvedTurn != nil {
			return fmt.Errorf("proposed intent fabricated response")
		}
	case diplomaticAwaitSender:
		if e.Second == nil || e.Threat != nil || f.Accept || e.ResolvedTurn != nil {
			return fmt.Errorf("counter intent fabricated response")
		}
	case diplomaticReceiverRejected:
		if e.Second != nil || e.Threat != nil || f.Accept || e.ResolvedTurn != nil {
			return fmt.Errorf("receiver rejection phase mismatch")
		}
	case diplomaticSenderRejected:
		expectedActor = f.FromPlayerID
		if e.Threat != nil || f.Accept || e.ResolvedTurn == nil {
			return fmt.Errorf("sender rejection phase mismatch")
		}
	case diplomaticAccepted:
		if e.Threat != nil || !f.Accept || e.ResolvedTurn == nil {
			return fmt.Errorf("acceptance phase mismatch")
		}
		enacted = append(enacted, e.First)
		if e.InitialSecond != nil {
			enacted = append(enacted, e.InitialSecond.Clone())
		}
		if e.Second != nil {
			expectedActor = f.FromPlayerID
			enacted = append(enacted, *e.Second)
		}
	case diplomaticThreatPending:
		expectedActor = f.FromPlayerID
		if e.Second != nil || e.Threat == nil || f.Accept || e.ResolvedTurn != nil {
			return fmt.Errorf("threat intent fabricated response")
		}
	case diplomaticThreatAccepted, diplomaticThreatRejected:
		if e.Second != nil || e.Threat == nil || e.ResolvedTurn == nil || f.Accept != (e.Stage == diplomaticThreatAccepted) {
			return fmt.Errorf("actual threat response mismatch")
		}
		if f.Accept {
			enacted = append(enacted, e.First)
		}
	default:
		return fmt.Errorf("unknown native observation stage")
	}
	if expectedActor != e.ActorPlayerID || e.ResolvedTurn != nil && *e.ResolvedTurn != f.Turn || !reflect.DeepEqual(enacted, e.Enacted) {
		return fmt.Errorf("native actual actor/effect order mismatch")
	}
	if err := validateNativeResearchStopEvidence(f, e.ResearchStops); err != nil {
		return err
	}
	return validateNativePactEvidence(f, e.Pacts)
}
func validateNativeResearchStopEvidence(f AIDiplomaticObservation, stops []ResearchStopAgreement) error {
	if stops == nil || len(stops) > 2 {
		return fmt.Errorf("native research promise evidence requires closed pair slots")
	}
	seen := map[string]bool{}
	for _, stop := range stops {
		a, b := sortedPlayers(stop.ResearcherID, stop.PartnerID)
		from, to := sortedPlayers(f.FromPlayerID, f.ToPlayerID)
		if a != from || b != to || stop.Version != rules.OriginalResearchStopsVersion || stop.AdvanceID == "" || seen[stop.ResearcherID] || stop.StartedTurn < 1 || stop.StartedTurn > f.Turn || stop.EndedTurn != nil && (*stop.EndedTurn < stop.StartedTurn || *stop.EndedTurn > f.Turn) {
			return fmt.Errorf("foreign/duplicate/invalid native research promise evidence")
		}
		seen[stop.ResearcherID] = true
	}
	return nil
}
func validateNativePactEvidence(f AIDiplomaticObservation, pacts []DiplomaticPact) error {
	if len(pacts) > 7 {
		return fmt.Errorf("native pair pact evidence exceeds closed set")
	}
	seen := map[string]bool{}
	a, b := sortedPlayers(f.FromPlayerID, f.ToPlayerID)
	for _, p := range pacts {
		from, to := sortedPlayers(p.FromPlayerID, p.ToPlayerID)
		if p.A != a || p.B != b || from != a || to != b || !validNativePactKind(p.Kind) || seen[p.Kind] || p.Generation == 0 || p.StartedTurn < 1 || p.StartedTurn > f.Turn || p.EndedTurn != nil && (*p.EndedTurn < p.StartedTurn || *p.EndedTurn > f.Turn) {
			return fmt.Errorf("foreign/invalid native pact evidence")
		}
		if err := validateNativePactPollutionTarget(p, p.PollutionTarget != nil); err != nil {
			return err
		}
		seen[p.Kind] = true
	}
	return nil
}

func recordDiplomaticWarBoundaryV3(s *State, from, to string, before, after bool) {
	if !diplomaticV3(s) || before == after || isBarbarianPlayer(*s, from) || isBarbarianPlayer(*s, to) {
		return
	}
	kind := "peace"
	if after {
		kind = "war"
	}
	evidence := diplomaticPairEvidence(*s, from, to)
	evidence.War = after
	if after {
		evidence.Peace = false
		evidence.Trade = false
	}
	recordAIDiplomaticObservation(s, AIDiplomaticObservation{Kind: kind, FromPlayerID: from, ToPlayerID: to, Evidence: evidence})
}

func nativeDiplomaticVariantCount(n *AIDiplomaticProtocolObservation) int {
	count := 0
	if n.NuclearOutcome != nil {
		count++
	}
	if n.NuclearLaunch != nil {
		count++
	}
	if n.Negotiation != nil {
		count++
	}
	if n.Embargo != nil {
		count++
	}
	if n.FollowThrough != nil {
		count++
	}
	return count
}
func recordNativeFollowThroughObservation(s *State, from, to string, e NativeDiplomaticFollowThroughEvidence) {
	if !diplomaticV3(s) || !observesAIOwner(s, from) {
		return
	}
	if s.AIObservationTrace == nil {
		s.AIObservationTrace = &aiObservationTrace{}
	}
	f := AIDiplomaticObservation{PlayerID: from, Turn: s.Phase.Turn, Ordinal: len(s.AIObservationTrace.diplomacy), Kind: "native-protocol", FromPlayerID: from, ToPlayerID: to, Native: &AIDiplomaticProtocolObservation{Version: rules.OriginalDiplomaticCommandsVersion, FollowThrough: &e}}
	s.AIObservationTrace.diplomacy = append(s.AIObservationTrace.diplomacy, f)
}
