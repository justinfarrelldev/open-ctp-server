package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

const AIDiplomaticObservationVersion2 = "ctp2-ai-own-diplomatic-events-v2"

// V2 excludes counterpart-private regard-result coefficients and global trust
// broadcasts to uninformed observers. Local own-policy effects remain tracked.
type DiplomaticEventEvidence struct {
	War   bool `json:"war"`
	Peace bool `json:"peace"`
	Trade bool `json:"trade"`
}

func InitializeDiplomaticHistoryV2(s State) (State, error) {
	if s.AIControl == nil || s.AIControl.DiplomaticHistoryVersion != "" {
		return State{}, fmt.Errorf("diplomatic V2 requires new explicit constructor, not migration")
	}
	next, err := InitializeDiplomaticHistory(s)
	if err != nil {
		return State{}, err
	}
	next.AIControl.DiplomaticHistoryVersion = AIDiplomaticObservationVersion2
	return next, nil
}
func diplomaticHistoryVersion(version string) bool {
	return version == AIDiplomaticObservationVersion || version == AIDiplomaticObservationVersion2 || version == AIDiplomaticObservationVersion3
}
func cloneDiplomaticObservations(in []AIDiplomaticObservation) []AIDiplomaticObservation {
	if in == nil {
		return nil
	}
	out := append([]AIDiplomaticObservation{}, in...)
	for n := range out {
		if out[n].Evidence != nil {
			e := *out[n].Evidence
			out[n].Evidence = &e
		}
		if in[n].Native != nil {
			raw, _ := json.Marshal(in[n].Native)
			var v AIDiplomaticProtocolObservation
			_ = json.Unmarshal(raw, &v)
			out[n].Native = &v
		}
	}
	return out
}
func diplomaticV2(s *State) bool {
	return s != nil && s.AIControl != nil && s.AIControl.DiplomaticHistoryVersion == AIDiplomaticObservationVersion2
}
func diplomaticPairEvidence(s State, a, b string) *DiplomaticEventEvidence {
	e := &DiplomaticEventEvidence{War: playersAtWar(s, a, b)}
	if s.DiplomaticProtocol != nil {
		e.Peace = NativeDiplomaticPactActive(s, a, b, "peace")
		e.Trade = NativeDiplomaticPactActive(s, a, b, "trade")
		return e
	}
	if r := relationForPlayers(s, a, b); r != nil {
		e.Peace = r.Treaty == "peace"
		e.Trade = r.Trade || r.Treaty == "trade"
	}
	return e
}
func recordDiplomaticHotAttack(s *State, attacker, victim string) {
	if isBarbarianPlayer(*s, attacker) || isBarbarianPlayer(*s, victim) {
		return
	}
	observeNativeHotwarAttack(s, victim, attacker)
	if !detailedDiplomaticHistory(s) {
		return
	}
	recordAIDiplomaticObservation(s, AIDiplomaticObservation{Kind: "hot-attack", FromPlayerID: attacker, ToPlayerID: victim, Evidence: diplomaticPairEvidence(*s, attacker, victim)})
}
func recordDiplomaticTurnStart(s *State) {
	if !detailedDiplomaticHistory(s) {
		return
	}
	for _, p := range s.Players {
		if !observesAIOwner(s, p.ID) || p.Lifecycle != PlayerActive || isBarbarianPlayer(*s, p.ID) {
			continue
		}
		if s.AIObservationTrace == nil {
			s.AIObservationTrace = &aiObservationTrace{}
		}
		s.AIObservationTrace.diplomacy = append(s.AIObservationTrace.diplomacy, AIDiplomaticObservation{Ordinal: len(s.AIObservationTrace.diplomacy), PlayerID: p.ID, Turn: s.Phase.Turn, Kind: "turn-start", FromPlayerID: p.ID, ToPlayerID: p.ID})
	}
}
func recordDiplomaticEmbassy(s *State, actor, target string) {
	if detailedDiplomaticHistory(s) {
		recordAIDiplomaticObservation(s, AIDiplomaticObservation{Kind: "embassy", FromPlayerID: actor, ToPlayerID: target})
	}
}
func recordDiplomaticStopEnd(s *State, stop ResearchStopAgreement) {
	if detailedDiplomaticHistory(s) {
		recordAIDiplomaticObservation(s, AIDiplomaticObservation{Kind: "stop-ended", FromPlayerID: stop.ResearcherID, ToPlayerID: stop.PartnerID, Term: "offer-stop-research", AdvanceID: stop.AdvanceID, CreatedTurn: stop.StartedTurn})
	}
}

// Actual movement only. The territorial owner receives the fact only when the
// entrant is detected by ordinary observer visibility; foreign cargo is unread.
func recordDiplomaticTerritorialEntry(s *State, mover Unit, path []string) {
	if !detailedDiplomaticHistory(s) || isBarbarianPlayer(*s, mover.OwnerID) {
		return
	}
	seen := map[string]bool{}
	for _, tileID := range path {
		tile, ok := tileByID(*s, tileID)
		if !ok || tile.OwnerID == "" || tile.OwnerID == mover.OwnerID || seen[tile.OwnerID] || isBarbarianPlayer(*s, tile.OwnerID) {
			continue
		}
		// Only the observed territorial entry is evidence. Do not inspect foreign
		// private attack/cargo traits to certify the source threat predicate.

		observed := mover
		observed.TileID = tileID
		if !MovementUnitVisible(*s, tile.OwnerID, MovementSight(*s, tile.OwnerID, false), observed) {
			continue
		}
		seen[tile.OwnerID] = true
		recordAIDiplomaticObservation(s, AIDiplomaticObservation{Kind: "territorial-entry", FromPlayerID: mover.OwnerID, ToPlayerID: tile.OwnerID})
	}
}
func ValidateAIDiplomaticObservationV2(f AIDiplomaticObservation, actor string, turn int) error {
	if f.Native != nil {
		return fmt.Errorf("native V3 payload on closed V2 history")
	}
	if err := validateDiplomaticFactReferences(f); err != nil {
		return err
	}
	if f.Kind == "local-regard-unsupported" {
		if f.PlayerID != actor || f.FromPlayerID != actor || f.ToPlayerID != actor || actor == "" || f.Turn < 1 || f.Turn > turn || f.Reason != "city-loss" || f.Evidence != nil || f.ProposalID != "" || f.Term != "" || f.AdvanceID != "" || f.CreatedTurn != 0 || f.Accept {
			return fmt.Errorf("invalid own unsupported callback marker")
		}
		return nil
	}
	if f.Reason != "" {
		return fmt.Errorf("unexpected unsupported callback reason")
	}

	if f.Kind == "turn-start" {
		if f.PlayerID != actor || f.FromPlayerID != actor || f.ToPlayerID != actor || f.Turn < 2 || f.Turn > turn || f.ProposalID != "" || f.Term != "" || f.AdvanceID != "" || f.CreatedTurn != 0 || f.Accept || f.Evidence != nil {
			return fmt.Errorf("invalid own turn boundary")
		}
		return nil
	}
	if f.Kind == "hot-attack" {
		if f.Evidence == nil {
			return fmt.Errorf("missing pre-attack evidence")
		}
		copy := f
		copy.Kind = "contact"
		copy.Evidence = nil
		return ValidateAIDiplomaticObservation(copy, actor, turn)
	}
	if f.Kind == "responded" {
		if f.Evidence == nil {
			return fmt.Errorf("missing actual post-response pair evidence")
		}
		copy := f
		copy.Evidence = nil
		return ValidateAIDiplomaticObservation(copy, actor, turn)
	}
	if f.Evidence != nil {
		return fmt.Errorf("unexpected diplomatic evidence")
	}
	switch f.Kind {
	case "embassy", "territorial-entry":
		copy := f
		copy.Kind = "contact"
		return ValidateAIDiplomaticObservation(copy, actor, turn)
	case "stop-ended":
		if f.ProposalID != "" || f.Term != "offer-stop-research" || f.AdvanceID == "" || f.CreatedTurn < 1 || f.CreatedTurn > f.Turn || f.Accept {
			return fmt.Errorf("invalid ended stop evidence")
		}
		copy := f
		copy.Kind = "proposed"
		copy.ProposalID = "validated-stop-boundary"
		return ValidateAIDiplomaticObservation(copy, actor, turn)
	}
	return ValidateAIDiplomaticObservation(f, actor, turn)
}

func (e *DiplomaticEventEvidence) UnmarshalJSON(raw []byte) error {
	// encoding/json emits exactly one of these eight encodings for this fixed
	// three-boolean model. Keep the actual codec, but avoid token/map work for
	// its canonical typed-copy input. Every other byte sequence retains the
	// unchanged strict decoder below, including errors and partial-state rules.
	switch string(raw) {
	case `{"war":false,"peace":false,"trade":false}`:
		*e = DiplomaticEventEvidence{}
		return nil
	case `{"war":false,"peace":false,"trade":true}`:
		*e = DiplomaticEventEvidence{Trade: true}
		return nil
	case `{"war":false,"peace":true,"trade":false}`:
		*e = DiplomaticEventEvidence{Peace: true}
		return nil
	case `{"war":false,"peace":true,"trade":true}`:
		*e = DiplomaticEventEvidence{Peace: true, Trade: true}
		return nil
	case `{"war":true,"peace":false,"trade":false}`:
		*e = DiplomaticEventEvidence{War: true}
		return nil
	case `{"war":true,"peace":false,"trade":true}`:
		*e = DiplomaticEventEvidence{War: true, Trade: true}
		return nil
	case `{"war":true,"peace":true,"trade":false}`:
		*e = DiplomaticEventEvidence{War: true, Peace: true}
		return nil
	case `{"war":true,"peace":true,"trade":true}`:
		*e = DiplomaticEventEvidence{War: true, Peace: true, Trade: true}
		return nil
	}
	return decodeStrictDiplomaticEventEvidence(e, raw)
}

// Keep arbitrary raw-input admission separate from exact canonical recognition.
func decodeStrictDiplomaticEventEvidence(e *DiplomaticEventEvidence, raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return fmt.Errorf("diplomatic pair evidence must be object")
	}
	values := map[string]bool{}
	seen := map[string]bool{}
	for d.More() {
		token, err := d.Token()
		if err != nil {
			return err
		}
		key, ok := token.(string)
		if !ok || seen[key] || key != "war" && key != "peace" && key != "trade" {
			return fmt.Errorf("duplicate/unsupported diplomatic pair evidence")
		}
		seen[key] = true
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("null diplomatic pair evidence")
		}
		var flag bool
		if err := json.Unmarshal(value, &flag); err != nil {
			return err
		}
		values[key] = flag
	}
	if _, err := d.Token(); err != nil {
		return err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("trailing diplomatic pair evidence")
	}
	if len(seen) != 3 {
		return fmt.Errorf("incomplete diplomatic pair evidence")
	}
	*e = DiplomaticEventEvidence{War: values["war"], Peace: values["peace"], Trade: values["trade"]}
	return nil
}

func recordDiplomaticWarBoundaryV2(s *State, initiator, target string, before, after bool) {
	if !diplomaticV2(s) || before == after || isBarbarianPlayer(*s, initiator) || isBarbarianPlayer(*s, target) {
		return
	}
	kind := "peace"
	if after {
		kind = "war"
	}
	recordAIDiplomaticObservation(s, AIDiplomaticObservation{Kind: kind, FromPlayerID: initiator, ToPlayerID: target})
}

func recordDiplomaticResponseObservation(s *State, f AIDiplomaticObservation) {
	if diplomaticV2(s) {
		f.Evidence = diplomaticPairEvidence(*s, f.FromPlayerID, f.ToPlayerID)
	}
	recordAIDiplomaticObservation(s, f)
}

func recordDiplomaticOwnCityLossUnsupported(s *State, owner string) {
	if !detailedDiplomaticHistory(s) || !observesAIOwner(s, owner) {
		return
	}
	if s.AIObservationTrace == nil {
		s.AIObservationTrace = &aiObservationTrace{}
	}
	s.AIObservationTrace.diplomacy = append(s.AIObservationTrace.diplomacy, AIDiplomaticObservation{Ordinal: len(s.AIObservationTrace.diplomacy), PlayerID: owner, Turn: s.Phase.Turn, Kind: "local-regard-unsupported", Reason: "city-loss", FromPlayerID: owner, ToPlayerID: owner})
}
