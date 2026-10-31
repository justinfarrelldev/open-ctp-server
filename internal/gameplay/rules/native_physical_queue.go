package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

const NativePhysicalQueueVersion = "ctp2-source-physical-queue-binding-v1"

func validateNativePhysicalQueueJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	if _, err := d.Token(); err != nil {
		return err
	}
	seen := false
	records := false
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		if key == "records" {
			records = true
		}
		if !strings.EqualFold(key.(string), "native_physical_queue_version") {
			continue
		}
		if key != "native_physical_queue_version" || seen || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("duplicate/null physical queue profile")
		}
		seen = true
		var version string
		if json.Unmarshal(value, &version) != nil || version != NativePhysicalQueueVersion {
			return fmt.Errorf("unsupported physical queue profile")
		}
	}
	if records && seen {
		return fmt.Errorf("physical queue guard requires explicit runtime projection")
	}
	return nil
}
