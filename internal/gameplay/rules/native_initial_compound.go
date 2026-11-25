package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

const NativeInitialCompoundVersion = "ctp2-source-initial-compound-v1"

func validateNativeInitialCompound(runtime RuntimeRules) error {
	if runtime.NativeInitialCompoundVersion == "" {
		return nil
	}
	if runtime.NativeInitialCompoundVersion != NativeInitialCompoundVersion || runtime.DiplomaticCommandsVersion != OriginalDiplomaticCommandsVersion {
		return fmt.Errorf("initial compound requires actual source diplomatic protocol")
	}
	return nil
}
func validateNativeInitialCompoundJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return fmt.Errorf("initial compound profile requires object")
	}
	seen, records := false, false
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
		records = records || strings.EqualFold(name, "records")
		if !strings.EqualFold(name, "native_initial_compound_version") {
			continue
		}
		var version string
		if seen || name != "native_initial_compound_version" || json.Unmarshal(value, &version) != nil || version != NativeInitialCompoundVersion {
			return fmt.Errorf("unsupported/ambiguous initial compound sharing profile")
		}
		seen = true
	}
	if seen && records {
		return fmt.Errorf("initial compound capability discarded by record format")
	}
	return nil
}
