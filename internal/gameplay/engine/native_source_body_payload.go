package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// Shape/canonicalization only, not factory/body/source authority. Keep new
// source-family payloads separate from the legacy early-scalar evidence schema.
func NormalizeNativeSourceBodyPayload(kind string, raw json.RawMessage) (json.RawMessage, error) {
	switch kind {
	case CommandSetWar:
		var id string
		var atWar bool
		if err := decodeDiplomaticRequiredObject(raw, map[string]any{"target_player_id": &id, "at_war": &atWar}); err != nil {
			return nil, err
		}
		if id == "" || !atWar {
			return nil, fmt.Errorf("invalid source declaration")
		}
		return sortedSourceBody(map[string]any{"target_player_id": id, "at_war": true})
	case CommandProposeAgreement:
		var p proposeAgreementPayload
		if err := decodeDiplomaticObject(raw, map[string]any{"proposal_id": &p.ProposalID, "target_player_id": &p.TargetPlayerID, "kind": &p.Kind}, map[string]any{"advance_id": &p.AdvanceID, "argument": &p.Argument, "initial_second": &p.InitialSecond}); err != nil {
			return nil, err
		}
		if p.ProposalID == "" || p.TargetPlayerID == "" {
			return nil, fmt.Errorf("invalid source proposal identity")
		}
		proposal := DiplomaticProposal{Kind: p.Kind, AdvanceID: p.AdvanceID, Argument: p.Argument, InitialSecond: p.InitialSecond}
		terms, err := proposal.EffectiveOrderedTerms()
		if err != nil {
			return nil, err
		}
		for _, term := range terms {
			if err := ValidateNativeDiplomaticTermShape(term); err != nil {
				return nil, err
			}
		}
		body := map[string]any{"proposal_id": p.ProposalID, "target_player_id": p.TargetPlayerID, "kind": p.Kind}
		if p.AdvanceID != "" {
			body["advance_id"] = p.AdvanceID
		}
		if p.Argument != nil {
			body["argument"] = p.Argument
		}
		if p.InitialSecond != nil {
			body["initial_second"] = p.InitialSecond
		}
		return sortedSourceBody(body)
	case CommandCounterAgreement:
		var id string
		var second DiplomaticTerm
		if err := decodeDiplomaticRequiredObject(raw, map[string]any{"proposal_id": &id, "second": &second}); err != nil {
			return nil, err
		}
		if id == "" || ValidateNativeDiplomaticTermShape(second) != nil {
			return nil, fmt.Errorf("invalid counter body")
		}
		return sortedSourceBody(map[string]any{"proposal_id": id, "second": second})
	case CommandThreatenAgreement:
		var id string
		var threat DiplomaticThreatDetail
		if err := decodeDiplomaticRequiredObject(raw, map[string]any{"proposal_id": &id, "threat": &threat}); err != nil {
			return nil, err
		}
		if id == "" || !validDiplomaticThreatKind(threat.Kind) || (threat.Kind == "destroy-city") != (threat.CityID != "") {
			return nil, fmt.Errorf("invalid threat body")
		}
		return sortedSourceBody(map[string]any{"proposal_id": id, "threat": threat})
	case CommandRespondThreat, CommandRespondAgreement:
		var p respondAgreementPayload
		if err := decodeDiplomaticRequiredObject(raw, map[string]any{"proposal_id": &p.ProposalID, "accept": &p.Accept}); err != nil {
			return nil, err
		}
		if p.ProposalID == "" {
			return nil, fmt.Errorf("invalid source response identity")
		}
		return json.Marshal(map[string]any{"proposal_id": p.ProposalID, "accept": p.Accept})
	case CommandEmbark:
		p, err := decodeBoardingRequest(raw)
		if err != nil || p.UnitID == "" || len(p.PassengerIDs) != 1 || p.PassengerIDs[0] != p.UnitID || len(p.TransportIDs) != 1 || !physicalBodyToken(p.UnitID) || !physicalBodyToken(p.TransportIDs[0]) {
			return nil, fmt.Errorf("invalid opportunity boarding request")
		}
		return sortedSourceBody(p)
	case CommandDisembark, CommandInjoin, CommandSpaceLaunch:
		key := map[string]string{CommandDisembark: "tile_id", CommandInjoin: "city_id", CommandSpaceLaunch: "target_tile_id"}[kind]
		var unit, target string
		if err := decodePhysicalOrderObject(raw, map[string]any{"unit_id": &unit, key: &target}); err != nil {
			return nil, err
		}
		if !physicalBodyToken(unit) || !physicalBodyToken(target) {
			return nil, fmt.Errorf("invalid strategic opportunity body")
		}
		return json.Marshal(map[string]string{"unit_id": unit, key: target})
	case CommandCombat:
		var p combatPayload
		if err := decodePhysicalOrderObject(raw, map[string]any{"attacker_army_id": &p.AttackerArmyID, "target_tile_id": &p.TargetTileID, "combat_version": &p.Version}); err != nil {
			return nil, err
		}
		if p.Version != CellCombatVersion || !physicalBodyToken(p.AttackerArmyID) || !physicalBodyToken(p.TargetTileID) {
			return nil, fmt.Errorf("invalid source field combat body")
		}
		return sortedSourceBody(p)
	case CommandBombard:
		p, err := decodeNativeSourceBombardBody(raw)
		if err != nil {
			return nil, err
		}
		return json.Marshal(map[string]string{"unit_id": p.UnitID, "target_tile_id": p.TargetTileID})
	case CommandMoveUnit:
		var p moveUnitPayload
		if err := decodePhysicalOrderObject(raw, map[string]any{"unit_id": &p.UnitID, "path": &p.Path}); err != nil {
			return nil, err
		}
		if !physicalBodyToken(p.UnitID) || len(p.Path) != 1 || !physicalBodyToken(p.Path[0]) {
			return nil, fmt.Errorf("invalid source movement body shape")
		}
		return json.Marshal(map[string]any{"unit_id": p.UnitID, "path": p.Path})
	case CommandFoundCity:
		var p FoundCityPayload
		if err := decodeNativeGenesisObject(raw, &p); err != nil {
			return nil, err
		}
		name, err := normalizedCityName(p.Name)
		if err != nil || name != p.Name || !physicalBodyToken(p.UnitID) || !physicalBodyToken(p.CityID) {
			return nil, fmt.Errorf("invalid source founding body shape")
		}
		// The service canonicalizes objects by key. Produce that SAME byte
		// representation before exact locked-factory command comparison.
		return json.Marshal(map[string]string{"unit_id": p.UnitID, "city_id": p.CityID, "name": p.Name})
	case CommandPass, CommandResolveWorldUnion:
		var empty struct{}
		if err := decodeNativeGenesisObject(raw, &empty); err != nil {
			return nil, err
		}
		return json.RawMessage(`{}`), nil
	case CommandDiplomaticFollowThrough:
		var p nativeFollowThroughPayload
		if err := decodeDiplomaticRequiredObject(raw, map[string]any{"target_player_id": &p.TargetPlayerID, "phase_generation": &p.PhaseGeneration, "threats": &p.Threats}); err != nil {
			return nil, err
		}
		if p.TargetPlayerID == "" || p.PhaseGeneration == 0 || p.Threats == nil || len(p.Threats) > 3 {
			return nil, fmt.Errorf("invalid source follow-through body shape")
		}
		return sortedSourceBody(p)
	default:
		return NormalizeAIEvidencePayload(kind, raw)
	}
}

// Sort nested object keys without sending generation counters through float64.
func sortedSourceBody(body any) (json.RawMessage, error) {
	encoded, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.UseNumber()
	var canonical any
	if err := decoder.Decode(&canonical); err != nil {
		return nil, err
	}
	return json.Marshal(canonical)
}

func decodeNativeSourceBombardBody(raw json.RawMessage) (bombardPayload, error) {
	var p bombardPayload
	if err := decodePhysicalOrderObject(raw, map[string]any{"unit_id": &p.UnitID, "target_tile_id": &p.TargetTileID}); err != nil {
		return bombardPayload{}, err
	}
	if !physicalBodyToken(p.UnitID) || !physicalBodyToken(p.TargetTileID) {
		return bombardPayload{}, fmt.Errorf("invalid source bombard body shape")
	}
	return p, nil
}
