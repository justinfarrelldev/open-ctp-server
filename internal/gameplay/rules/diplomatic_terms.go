package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

const NativeDiplomaticTermsVersion = "ctp2-source-diplomatic-terms-v1"

type NativeDiplomaticTermDefinition struct{ Kind, RecordID, Argument string }

// Execute_Proposal + released dipproposal Arg1. This is static shape/source
// closure, never agreement provenance or permission to run a physical body.
func NativeDiplomaticTermDefinitions() []NativeDiplomaticTermDefinition {
	rows := []NativeDiplomaticTermDefinition{}
	for _, pair := range []struct{ name, argOffer, argRequest string }{
		{"GIVE_CITY", "OwnCity", "HisCity"}, {"WITHDRAW_TROOPS", "", ""}, {"STOP_PIRACY", "", ""}, {"BREAK_AGREEMENT", "ThirdParty", "ThirdParty"}, {"STOP_RESEARCH", "OwnStopResearch", "HisStopResearch"}, {"REDUCE_NUCLEAR_WEAPONS", "Percent", "Percent"}, {"REDUCE_BIO_WEAPONS", "Percent", "Percent"}, {"REDUCE_NANO_WEAPONS", "Percent", "Percent"}, {"GIVE_ADVANCE", "OwnAdvance", "HisAdvance"}, {"GIVE_GOLD", "OwnGold", "HisGold"}, {"REDUCE_POLLUTION", "OwnPollution", "HisPollution"}, {"MAP", "", ""}, {"HONOR_MILITARY_AGREEMENT", "ThirdParty", "ThirdParty"}, {"HONOR_POLLUTION_AGREEMENT", "OwnPollution", "HisPollution"}, {"END_EMBARGO", "", ""},
	} {
		for n, prefix := range []string{"OFFER", "REQUEST"} {
			arg := pair.argOffer
			if n == 1 {
				arg = pair.argRequest
			}
			rows = append(rows, NativeDiplomaticTermDefinition{Kind: strings.ToLower(prefix) + "-" + strings.ReplaceAll(strings.ToLower(pair.name), "_", "-"), RecordID: "PROPOSAL_" + prefix + "_" + pair.name, Argument: arg})
		}
	}
	for _, pact := range []struct{ source, kind, arg string }{{"DECLARE_WAR", "declare-war", "ThirdParty"}, {"CEASEFIRE", "ceasefire", ""}, {"PEACE", "peace", ""}, {"TRADE_PACT", "trade", ""}, {"RESEARCH_PACT", "research-pact", ""}, {"MILITARY_PACT", "military-pact", ""}, {"POLLUTION_PACT", "pollution-pact", "OwnPollution"}, {"ALLIANCE", "alliance", ""}} {
		rows = append(rows, NativeDiplomaticTermDefinition{Kind: pact.kind, RecordID: "PROPOSAL_TREATY_" + pact.source, Argument: pact.arg})
	}
	return rows
}
func validateNativeDiplomaticTerms(runtime RuntimeRules) error {
	if runtime.NativeDiplomaticTermsVersion == "" {
		return nil
	}
	if runtime.NativeDiplomaticTermsVersion != NativeDiplomaticTermsVersion || runtime.DiplomaticCommandsVersion != OriginalDiplomaticCommandsVersion || runtime.NativeController == nil {
		return fmt.Errorf("full diplomatic terms require actual native source program/profile")
	}
	program, err := runtime.NativeController.Program()
	if err != nil {
		return err
	}
	for _, d := range NativeDiplomaticTermDefinitions() {
		row, ok := program.Record("DiplomacyProposal", d.RecordID)
		if !ok || row.Record.FirstValue("Type") != strings.TrimPrefix(d.RecordID, "PROPOSAL_") {
			return fmt.Errorf("native term source record missing/mismatched: %s", d.RecordID)
		}
		fields := row.Record.FieldsByKey("Arg1")
		if d.Argument == "" {
			if len(fields) != 0 {
				return fmt.Errorf("unexpected native term argument")
			}
		} else if len(fields) != 1 || len(fields[0].Values) != 1 || fields[0].Values[0] != d.Argument {
			return fmt.Errorf("native term source argument missing/mismatched: %s", d.RecordID)
		}
	}
	return nil
}
func validateNativeDiplomaticTermsJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return fmt.Errorf("diplomatic terms profile requires object")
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
		if !strings.EqualFold(name, "native_diplomatic_terms_version") {
			continue
		}
		var version string
		if seen || name != "native_diplomatic_terms_version" || json.Unmarshal(value, &version) != nil || version != NativeDiplomaticTermsVersion {
			return fmt.Errorf("unsupported/ambiguous full diplomatic terms profile")
		}
		seen = true
	}
	return nil
}
