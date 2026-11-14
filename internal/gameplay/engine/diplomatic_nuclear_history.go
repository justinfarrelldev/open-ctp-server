package engine

import (
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type NativeDiplomaticNuclearLaunchEvidence struct {
	Kind   string `json:"kind"`
	UnitID string `json:"unit_id"`
	CityID string `json:"city_id"`
}

func (e *NativeDiplomaticNuclearLaunchEvidence) UnmarshalJSON(raw []byte) error {
	var next NativeDiplomaticNuclearLaunchEvidence
	if err := decodeDiplomaticRequiredObject(raw, map[string]any{"kind": &next.Kind, "unit_id": &next.UnitID, "city_id": &next.CityID}); err != nil {
		return err
	}
	*e = next
	return nil
}
func recordNativeOwnNuclearObservation(s *State, from, to string, n *AIDiplomaticProtocolObservation) {
	if s.NativeSourcePreflight || !diplomaticV3(s) || !observesAIOwner(s, from) {
		return
	}
	if s.AIObservationTrace == nil {
		s.AIObservationTrace = &aiObservationTrace{}
	}
	f := AIDiplomaticObservation{PlayerID: from, Turn: s.Phase.Turn, Ordinal: len(s.AIObservationTrace.diplomacy), Kind: "native-protocol", FromPlayerID: from, ToPlayerID: to, Native: n}
	s.AIObservationTrace.diplomacy = append(s.AIObservationTrace.diplomacy, f)
}
func recordNativeNuclearOutcome(s *State, a NativeDiplomaticNuclearAttempt) {
	owned := cloneNativeNuclearAttempt(a)
	recordNativeOwnNuclearObservation(s, a.PlayerID, a.TargetPlayerID, &AIDiplomaticProtocolObservation{Version: rules.OriginalDiplomaticCommandsVersion, NuclearOutcome: &owned})
}
func recordNativeNuclearLaunchObservation(s *State, from, to, kind, unit, city string) {
	recordNativeOwnNuclearObservation(s, from, to, &AIDiplomaticProtocolObservation{Version: rules.OriginalDiplomaticCommandsVersion, NuclearLaunch: &NativeDiplomaticNuclearLaunchEvidence{Kind: kind, UnitID: unit, CityID: city}})
}
func validateNativeNuclearObservation(f AIDiplomaticObservation, actor string) error {
	if f.FromPlayerID != actor || f.PlayerID != actor || f.ProposalID != "" || f.Term != "" || f.AdvanceID != "" || f.CreatedTurn != 0 || f.Accept {
		return fmt.Errorf("foreign/invalid own nuclear journal")
	}
	if a := f.Native.NuclearOutcome; a != nil {
		if err := validateNativeNuclearAttempt(*a, f.Turn); err != nil {
			return err
		}
		if a.PlayerID != actor || a.TargetPlayerID != f.ToPlayerID || a.Intent == nil || a.EndedTurn == nil || *a.EndedTurn != f.Turn || a.Status == "pending" {
			return fmt.Errorf("nuclear outcome lacks actual owner/source end")
		}
		switch a.Status {
		case "cancelled", "rejected", "launched", "fizzle", "crashed":
			return nil
		default:
			return fmt.Errorf("nonphysical intent is not an outcome")
		}
	}
	e := f.Native.NuclearLaunch
	if e == nil || (e.Kind != "nuke-city" && e.Kind != "plant-nuke") || e.UnitID == "" || len(e.UnitID) > 512 || e.CityID == "" || len(e.CityID) > 512 {
		return fmt.Errorf("invalid actual own nuclear launch")
	}
	return nil
}
