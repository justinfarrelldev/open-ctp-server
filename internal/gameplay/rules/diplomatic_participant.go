package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

const NativeDiplomaticParticipantVersion = "ctp2-source-allparticipant-diplomat-v1"

func validateNativeDiplomaticParticipant(runtime RuntimeRules) error {
	if runtime.NativeDiplomaticParticipantVersion == "" {
		return nil
	}
	if runtime.NativeDiplomaticParticipantVersion != NativeDiplomaticParticipantVersion || runtime.DiplomaticCommandsVersion != OriginalDiplomaticCommandsVersion || runtime.NativeTurnLifecycleVersion != NativeTurnLifecycleVersion || runtime.NativeController == nil || runtime.NativeController.Version != NativeParticipantLifecycleVersion {
		return fmt.Errorf("all-participant diplomacy requires actual native participant/protocol/source turn")
	}
	p, err := runtime.NativeController.Program()
	if err != nil {
		return err
	}
	for _, id := range []string{"DIPLOMACY_DEFAULT", "DIPLOMACY_MAKE_FRIEND", "DIPLOMACY_PROVOKE_WAR"} {
		if _, err := p.Diplomacy(id); err != nil {
			return err
		}
	}
	return nil
}
func validateNativeDiplomaticParticipantJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return fmt.Errorf("all-participant diplomacy profile requires object")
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
		if !strings.EqualFold(name, "native_diplomatic_participant_version") {
			continue
		}
		var version string
		if seen || name != "native_diplomatic_participant_version" || json.Unmarshal(value, &version) != nil || version != NativeDiplomaticParticipantVersion {
			return fmt.Errorf("unsupported/ambiguous all-participant diplomacy profile")
		}
		seen = true
	}
	return nil
}
