package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// This fresh explicit profile exposes current independent physical cohorts
// while other actor-owned orders are queued. It grants no engine permission,
// future movement/capacity, result inference, or AI-specific resources.
const OriginalPhysicalQueueAdvertisementVersion = "ctp2-source-independent-physical-queue-v1"

func validatePhysicalQueueAdvertisementJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil {
		return err
	}
	if token != json.Delim('{') {
		return nil
	}
	seen := false
	records := false
	version := ""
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
		if !strings.EqualFold(key.(string), "physical_queue_advertisement_version") {
			continue
		}
		if seen || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("duplicate/null physical queue advertisement version")
		}
		seen = true
		if err := json.Unmarshal(value, &version); err != nil {
			return err
		}
		if version != "" && version != OriginalPhysicalQueueAdvertisementVersion {
			return fmt.Errorf("unsupported physical queue advertisement version")
		}
	}
	if _, err := d.Token(); err != nil {
		return err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("trailing physical queue advertisement rules")
	}
	if records && seen {
		return fmt.Errorf("physical queue advertisement requires explicit runtime projection")
	}
	return nil
}
