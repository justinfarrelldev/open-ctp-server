package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

const NativeMapSharingVersion = "ctp2-source-map-standard-intelligence-v1"

func validateNativeMapSharing(runtime RuntimeRules) error {
	if runtime.NativeMapSharingVersion == "" {
		return nil
	}
	if runtime.NativeMapSharingVersion != NativeMapSharingVersion || runtime.DiplomaticCommandsVersion != OriginalDiplomaticCommandsVersion || runtime.NativeTurnLifecycleVersion != NativeTurnLifecycleVersion || runtime.NativePhysicalOrderVersion != NativePhysicalOrderVersion {
		return fmt.Errorf("native map sharing requires actual source diplomatic/turn/physical profiles")
	}
	for _, u := range runtime.Units {
		if u.OriginalClass == nil || u.OriginalClass.Version != OriginalUnitClassVersion {
			return fmt.Errorf("native map sharing requires actual Standard classification")
		}
	}
	return nil
}
func validateNativeMapSharingJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return fmt.Errorf("native map profile requires object")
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
		if !strings.EqualFold(name, "native_map_sharing_version") {
			continue
		}
		var version string
		if seen || name != "native_map_sharing_version" || json.Unmarshal(value, &version) != nil || version != NativeMapSharingVersion {
			return fmt.Errorf("unsupported/ambiguous native map sharing profile")
		}
		seen = true
	}
	return nil
}
