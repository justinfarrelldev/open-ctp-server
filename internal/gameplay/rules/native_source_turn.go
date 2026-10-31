package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// This selects canonical ordinary source-frame chronology, not a completed AI
// controller. Nil legacy profiles retain their original policy clock/replays.
const NativeTurnLifecycleVersion = "ctp2-source-turn-lifecycle-v1"

func validateNativeTurnLifecycleJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		return fmt.Errorf("native turn profile requires object")
	}
	seen := false
	for d.More() {
		token, err := d.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		key := token.(string)
		if !strings.EqualFold(key, "native_turn_lifecycle_version") {
			continue
		}
		var version string
		if seen || key != "native_turn_lifecycle_version" || json.Unmarshal(value, &version) != nil || version != NativeTurnLifecycleVersion {
			return fmt.Errorf("unsupported/ambiguous native turn lifecycle profile")
		}
		seen = true
	}
	return nil
}
func validateNativeTurnLifecycle(runtime RuntimeRules) error {
	if runtime.NativeTurnLifecycleVersion == "" {
		return nil
	}
	if runtime.NativeTurnLifecycleVersion != NativeTurnLifecycleVersion || runtime.NativeController == nil || runtime.NativeController.Version != NativeParticipantLifecycleVersion || runtime.NativePhysicalOrderVersion != NativePhysicalOrderVersion {
		return fmt.Errorf("native turn lifecycle requires actual source participant/physical profiles")
	}
	return nil
}
