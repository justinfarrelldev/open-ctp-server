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

const NativeActorEventsVersion = "ctp2-actor-events-v1"

func validateNativeSourceEvents(runtime RuntimeRules) error {
	if runtime.NativeActorEventsVersion != "" && (runtime.NativeActorEventsVersion != NativeActorEventsVersion || runtime.NativeSourceEventsVersion != NativeSourceEventsVersion || runtime.NativePhysicalQueueVersion != NativePhysicalQueueVersion || runtime.NativeInitialCompoundVersion != NativeInitialCompoundVersion) {
		return fmt.Errorf("native actor events require source events, physical queue and V3 diplomacy")
	}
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
	seen := map[string]bool{}
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		name, want := "native_source_events_version", NativeSourceEventsVersion
		if strings.EqualFold(key.(string), "native_actor_events_version") {
			name, want = "native_actor_events_version", NativeActorEventsVersion
		} else if !strings.EqualFold(key.(string), name) {
			continue
		}
		var version string
		if seen[name] || key.(string) != name || json.Unmarshal(value, &version) != nil || version != want {
			return fmt.Errorf("ambiguous/unsupported native source event selector")
		}
		seen[name] = true
	}
	return nil
}
