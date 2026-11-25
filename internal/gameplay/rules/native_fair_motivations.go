package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

const NativeFairMotivationsVersion = "ctp2-fair-diplomatic-motivations-v1"
const NativeHumanDiplomaticDeferralVersion = "ctp2-fair-human-diplomatic-deferral-v1"
const NativeRobotDiplomaticDeferralVersion = "ctp2-fair-robot-diplomatic-deferral-v1"
const NativeKnownDiplomaticStatesVersion = "ctp2-headless-diplomatic-states-v1"
const NativeColdwarHistoryVersion = "ctp2-fair-observed-coldwar-history-v1"

func validateNativeFairMotivations(r RuntimeRules) error {
	if r.NativeHumanDiplomaticDeferralVersion != "" &&
		(r.NativeHumanDiplomaticDeferralVersion != NativeHumanDiplomaticDeferralVersion || r.NativeSourceEventsVersion != NativeSourceEventsVersion || r.NativePlayerContactsVersion != NativePlayerContactsVersion) {
		return fmt.Errorf("human diplomatic deferral requires actual source events and contacts")
	}
	if r.NativeRobotDiplomaticDeferralVersion != "" &&
		(r.NativeRobotDiplomaticDeferralVersion != NativeRobotDiplomaticDeferralVersion || r.NativeSourceEventsVersion != NativeSourceEventsVersion || r.NativePlayerContactsVersion != NativePlayerContactsVersion || r.NativeDiplomaticTermsVersion != NativeDiplomaticTermsVersion) {
		return fmt.Errorf("robot diplomatic deferral requires actual source events, contacts, and protocol")
	}
	if r.NativeKnownDiplomaticStatesVersion != "" &&
		(r.NativeKnownDiplomaticStatesVersion != NativeKnownDiplomaticStatesVersion || r.NativeSourceEventsVersion != NativeSourceEventsVersion || r.NativeDiplomaticParticipantVersion != NativeDiplomaticParticipantVersion) {
		return fmt.Errorf("headless diplomatic states require actual diplomatic participant events")
	}
	if r.NativeColdwarHistoryVersion != "" &&
		(r.NativeColdwarHistoryVersion != NativeColdwarHistoryVersion || r.NativeSourceEventsVersion != NativeSourceEventsVersion || r.NativeDiplomaticParticipantVersion != NativeDiplomaticParticipantVersion) {
		return fmt.Errorf("coldwar history requires actual diplomatic participant events")
	}
	if r.NativeFairMotivationsVersion == "" {
		return nil
	}
	if r.NativeFairMotivationsVersion != NativeFairMotivationsVersion || r.NativeSourceEventsVersion != NativeSourceEventsVersion {
		return fmt.Errorf("fair motivations require actual source events")
	}
	return nil
}

func validateNativeFairMotivationsJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		return fmt.Errorf("fair motivation profile requires object")
	}
	seen := map[string]bool{}
	records := false
	for d.More() {
		token, err := d.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		name := token.(string)
		records = records || strings.EqualFold(name, "records")
		key := strings.ToLower(name)
		var wanted string
		switch key {
		case "native_fair_motivations_version":
			wanted = NativeFairMotivationsVersion
		case "native_human_diplomatic_deferral_version":
			wanted = NativeHumanDiplomaticDeferralVersion
		case "native_robot_diplomatic_deferral_version":
			wanted = NativeRobotDiplomaticDeferralVersion
		case "native_known_diplomatic_states_version":
			wanted = NativeKnownDiplomaticStatesVersion
		case "native_coldwar_history_version":
			wanted = NativeColdwarHistoryVersion
		default:
			continue
		}
		var version string
		if seen[key] || name != key || json.Unmarshal(value, &version) != nil || version != wanted {
			return fmt.Errorf("unsupported/ambiguous %s", key)
		}
		seen[key] = true
	}
	if len(seen) != 0 && records {
		return fmt.Errorf("fair motivation capability discarded by record format")
	}
	return nil
}
