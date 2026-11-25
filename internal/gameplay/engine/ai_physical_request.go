package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// PhysicalCommandSubjects identifies actual command subjects, not ownership,
// eligibility, queue permission, or success. Foreign targets are never actors.
type PhysicalCommandSubjects struct{ UnitIDs, ArmyIDs []string }

// NormalizePhysicalCommandRequest retains only the CLOSED typed semantic body.
// Ignored sort metadata, private work and caller extensions cannot enter history.
// Decoding mirrors ordinary handlers; this is not another mechanical preflight.
func NormalizePhysicalCommandRequest(kind string, raw json.RawMessage) (json.RawMessage, PhysicalCommandSubjects, error) {
	subjects := PhysicalCommandSubjects{}
	var value any
	switch kind {
	case CommandMoveUnit:
		payload, err := decodeMovePayload(raw)
		if err != nil {
			return nil, subjects, err
		}
		value = payload
		subjects.UnitIDs = []string{payload.UnitID}
	case CommandFortify, CommandSleep, CommandWake, CommandDisband:
		var p unitPayload
		if err := decodePayload(raw, &p); err != nil {
			return nil, subjects, err
		}
		value = p
		subjects.UnitIDs = []string{p.UnitID}
	case CommandUpgradeUnit:
		var p upgradeUnitPayload
		if err := decodePayload(raw, &p); err != nil {
			return nil, subjects, err
		}
		value = p
		subjects.UnitIDs = []string{p.UnitID}
	case CommandEmbark:
		if hasExactBoardingFields(raw) {
			request, err := decodeBoardingRequest(raw)
			if err != nil {
				return nil, subjects, err
			}
			value = request
			subjects.UnitIDs = append(append([]string(nil), request.PassengerIDs...), request.TransportIDs...)
			if request.ArmyID != "" {
				subjects.ArmyIDs = []string{request.ArmyID}
			}
		} else {
			var p embarkPayload
			if err := decodePayload(raw, &p); err != nil {
				return nil, subjects, err
			}
			value = p
			subjects.UnitIDs = []string{p.UnitID, p.TransportID}
		}
	case CommandDisembark:
		var p disembarkPayload
		if err := decodePayload(raw, &p); err != nil {
			return nil, subjects, err
		}
		value = p
		subjects.UnitIDs = []string{p.UnitID}
	case CommandGiftUnit:
		var p giftUnitPayload
		if err := decodePayload(raw, &p); err != nil {
			return nil, subjects, err
		}
		value = p
		subjects.UnitIDs = []string{p.UnitID}
	case CommandPirateTrade:
		var p pirateTradePayload
		if err := decodePayload(raw, &p); err != nil {
			return nil, subjects, err
		}
		value = p
		subjects.UnitIDs = []string{p.UnitID}
	case CommandSpaceLaunch:
		var p spaceLaunchPayload
		if err := decodePayload(raw, &p); err != nil {
			return nil, subjects, err
		}
		value = p
		subjects.UnitIDs = []string{p.UnitID}
	case CommandNuclearAttack:
		var p nuclearAttackPayload
		if err := decodePayload(raw, &p); err != nil {
			return nil, subjects, err
		}
		value = p
		subjects.UnitIDs = []string{p.UnitID}
	case CommandArmyCreate:
		var p armyCreatePayload
		if err := decodePayload(raw, &p); err != nil {
			return nil, subjects, err
		}
		value = p
		subjects.UnitIDs = append([]string(nil), p.UnitIDs...)
		subjects.ArmyIDs = []string{p.ArmyID}
	case CommandArmyJoin, CommandArmyLeave:
		var p armyUnitPayload
		if err := decodePayload(raw, &p); err != nil {
			return nil, subjects, err
		}
		value = p
		subjects.UnitIDs = []string{p.UnitID}
		subjects.ArmyIDs = []string{p.ArmyID}
	case CommandCombat:
		var p combatPayload
		if err := decodePayload(raw, &p); err != nil {
			return nil, subjects, err
		}
		value = p
		if p.AttackerArmyID != "" {
			subjects.ArmyIDs = []string{p.AttackerArmyID}
		}
		if p.AttackerUnitID != "" {
			subjects.UnitIDs = []string{p.AttackerUnitID}
		}
	case CommandBombard:
		var p bombardPayload
		if err := decodePayload(raw, &p); err != nil {
			return nil, subjects, err
		}
		value = p
		subjects.UnitIDs = []string{p.UnitID}
	case CommandFoundCity:
		var p FoundCityPayload
		if err := decodePayload(raw, &p); err != nil {
			return nil, subjects, err
		}
		value = p
		subjects.UnitIDs = []string{p.UnitID}
	case CommandEstablishEmbassy, CommandSoothsaying, CommandCauseUnhappiness, CommandAdvertise, CommandInciteRevolution, CommandIndulgenceSales, CommandSlaveUprising, CommandStealTechnology, CommandConvertCity, CommandBioTerror, CommandNanoTerror, CommandPlague, CommandSlaveRaid, CommandSettlerSlaveRaid, CommandCreateFranchise, CommandInvestigateCity, CommandPlantNuke, CommandThrowParty, CommandAssassinateRuler, CommandInjoin, CommandReform, CommandUndergroundRailway, CommandSue:
		var p SpecialActionPayload
		if err := decodePayload(raw, &p); err != nil {
			return nil, subjects, err
		}
		// Shared wire shape does not make ignored cross-family fields semantic.
		if kind != CommandStealTechnology {
			p.AdvanceID = ""
		}
		if kind != CommandSue {
			p.TargetUnitID = ""
		} else if p.TargetUnitID != "" {
			p.CityID = ""
		}
		value = p
		subjects.UnitIDs = []string{p.UnitID}
	case CommandCreatePark:
		var p CreateParkPayload
		if err := decodePayload(raw, &p); err != nil {
			return nil, subjects, err
		}
		value = p
		subjects.UnitIDs = []string{p.UnitID}
	case CommandExpel:
		var p ExpelPayload
		if err := decodePayload(raw, &p); err != nil {
			return nil, subjects, err
		}
		value = p
		subjects.UnitIDs = []string{p.UnitID}
	case CommandPillage:
		var p PillagePayload
		if err := decodePayload(raw, &p); err != nil {
			return nil, subjects, err
		}
		value = p
		subjects.UnitIDs = []string{p.UnitID}
	case CommandTerraform:
		var p TerraformPayload
		if err := decodePayload(raw, &p); err != nil {
			return nil, subjects, err
		}
		value = p
		subjects.UnitIDs = []string{p.UnitID}
	case CommandBuildImprovement:
		var p BuildImprovementPayload
		if err := decodePayload(raw, &p); err != nil {
			return nil, subjects, err
		}
		value = p
		subjects.UnitIDs = []string{p.UnitID}
	default:
		return nil, subjects, fmt.Errorf("unsupported physical body request family")
	}
	if len(subjects.UnitIDs)+len(subjects.ArmyIDs) == 0 {
		return nil, subjects, fmt.Errorf("missing physical body subject")
	}
	for _, ids := range [][]string{subjects.UnitIDs, subjects.ArmyIDs} {
		seen := map[string]bool{}
		for _, id := range ids {
			if id == "" || len(id) > 4096 || seen[id] {
				return nil, subjects, fmt.Errorf("missing/duplicate physical body subject")
			}
			seen[id] = true
		}
	}
	encoded, err := json.Marshal(value)
	return encoded, subjects, err
}

func physicalJSONEqual(left, right json.RawMessage) bool {
	a, err := rules.CanonicalDefinitions(left)
	if err != nil {
		return false
	}
	b, err := rules.CanonicalDefinitions(right)
	return err == nil && bytes.Equal(a, b)
}

// NormalizePhysicalCommandExecution closes versioned semantic request changes
// without retaining ignored new fields in earlier ordinary/metadata profiles.
func NormalizePhysicalCommandExecution(kind string, raw json.RawMessage, version string) (json.RawMessage, PhysicalCommandSubjects, error) {
	if version == "" {
		return NormalizePhysicalCommandRequest(kind, raw)
	}
	if version != rules.NativeNuclearAttackVersion || kind != CommandNuclearAttack {
		return nil, PhysicalCommandSubjects{}, fmt.Errorf("unsupported physical command execution version")
	}
	var request NativeNuclearAttackRequest
	if err := decodePayload(raw, &request); err != nil {
		return nil, PhysicalCommandSubjects{}, err
	}
	if !physicalBodyToken(request.UnitID) || !physicalBodyToken(request.TargetCityID) || !physicalBodyToken(request.TargetTileID) {
		return nil, PhysicalCommandSubjects{}, fmt.Errorf("invalid exact native nuclear intent")
	}
	encoded, err := json.Marshal(request)
	return encoded, PhysicalCommandSubjects{UnitIDs: []string{request.UnitID}}, err
}
