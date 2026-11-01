package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// Selects genuine Cell::m_objects and raw environment category history. Static
// DB IDs resolve through NativePublicWorks.Records in ORIGINAL source row order;
// its SourceHash and the immutable rules pin bind that table, not object history.
const NativeCellObjectsVersion = "ctp2-source-cell-objects-v1"

func validateNativeCellObjectsRuntime(runtime RuntimeRules) error {
	if runtime.NativeCellObjectsVersion == "" {
		return nil
	}
	if runtime.NativeCellObjectsVersion != NativeCellObjectsVersion || runtime.NativePublicWorks == nil || runtime.NativeConnectivity == nil {
		return fmt.Errorf("native cell objects require source public works/connectivity")
	}
	return nil
}

func validateNativeCellObjectsJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil {
		return err
	}
	if token != json.Delim('{') {
		return nil
	}
	seen, records := false, false
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		if strings.EqualFold(key.(string), "records") {
			records = true
		}
		if !strings.EqualFold(key.(string), "native_cell_objects_version") {
			continue
		}
		var version string
		if seen || key != "native_cell_objects_version" || json.Unmarshal(value, &version) != nil || version != NativeCellObjectsVersion {
			return fmt.Errorf("ambiguous/unsupported native cell objects profile")
		}
		seen = true
	}
	if records && seen {
		return fmt.Errorf("native cell objects require explicit runtime projection")
	}
	return nil
}
