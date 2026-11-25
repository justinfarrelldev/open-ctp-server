package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

const NativeAdvanceKnowledgeVersion = "ctp2-source-advance-knowledge-v1"

func validateNativeAdvanceKnowledge(runtime RuntimeRules) error {
	if runtime.NativeAdvanceKnowledgeVersion == "" {
		return nil
	}
	if runtime.NativeAdvanceKnowledgeVersion != NativeAdvanceKnowledgeVersion || runtime.NativeSourceEventsVersion != NativeSourceEventsVersion || runtime.NativeController == nil || runtime.NativeController.Version != NativeParticipantLifecycleVersion || runtime.NativeEconomy == nil || runtime.NativeEconomy.Version != NativeEconomyVersionV2 {
		return fmt.Errorf("native advance knowledge requires actual source participant/economy history")
	}
	return nil
}

func validateNativeAdvanceKnowledgeJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil {
		return err
	}
	if token != json.Delim('{') {
		return fmt.Errorf("native advance knowledge profile requires object")
	}
	seen := false
	for d.More() {
		token, err = d.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		key := token.(string)
		if !strings.EqualFold(key, "native_advance_knowledge_version") {
			continue
		}
		var version string
		if seen || key != "native_advance_knowledge_version" || json.Unmarshal(value, &version) != nil || version != NativeAdvanceKnowledgeVersion {
			return fmt.Errorf("ambiguous/unsupported native advance knowledge profile")
		}
		seen = true
	}
	return nil
}
