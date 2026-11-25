package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// NativeSourceSchedulerVersion selects the single canonical source scheduler.
// It does not import the earlier observer scheduler checkpoint, activate a
// complete controller, or grant ordinary-body authority from numeric goals.
const NativeSourceSchedulerVersion = "ctp2-source-canonical-scheduler-v1"

func validateNativeSourceScheduler(r RuntimeRules) error {
	if r.NativeSourceSchedulerVersion == "" {
		return nil
	}
	if r.NativeSourceSchedulerVersion != NativeSourceSchedulerVersion || r.NativeSourceEventsVersion != NativeSourceEventsVersion || r.NativeController == nil || r.NativeController.Version != NativeParticipantLifecycleVersion {
		return fmt.Errorf("native scheduler requires actual source event/program authority")
	}
	return nil
}
func validateNativeSourceSchedulerJSON(raw []byte) error {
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
		name := key.(string)
		if !strings.EqualFold(name, "native_source_scheduler_version") {
			continue
		}
		var version string
		if seen || name != "native_source_scheduler_version" || json.Unmarshal(value, &version) != nil || version != NativeSourceSchedulerVersion {
			return fmt.Errorf("ambiguous/unsupported native source scheduler selector")
		}
		seen = true
	}
	return nil
}
