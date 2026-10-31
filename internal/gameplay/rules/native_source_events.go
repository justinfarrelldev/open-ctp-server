package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// Selects genuine source event/actor-clock authority, not a complete or default
// controller. Old three-stage frame profiles do not acquire callback authority.
const NativeSourceEventsVersion = "ctp2-source-event-frontier-v1"

func validateNativeSourceEvents(runtime RuntimeRules) error {
	if runtime.NativeSourceEventsVersion == "" {
		return nil
	}
	if runtime.NativeSourceEventsVersion != NativeSourceEventsVersion || runtime.NativeTurnLifecycleVersion != NativeTurnLifecycleVersion || runtime.NativeController == nil || runtime.NativeController.Version != NativeParticipantLifecycleVersion || runtime.NativePhysicalOrderVersion != NativePhysicalOrderVersion {
		return fmt.Errorf("native event frontier requires actual participant/turn/physical authority")
	}
	return nil
}
func validateNativeSourceEventsJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil {
		return err
	}
	if token != json.Delim('{') {
		return nil
	}
	seen := false
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		if !strings.EqualFold(key.(string), "native_source_events_version") {
			continue
		}
		var version string
		if seen || key.(string) != "native_source_events_version" || json.Unmarshal(value, &version) != nil || version != NativeSourceEventsVersion {
			return fmt.Errorf("ambiguous/unsupported native source event selector")
		}
		seen = true
	}
	return nil
}
