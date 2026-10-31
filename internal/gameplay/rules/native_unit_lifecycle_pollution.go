package rules

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const NativeUnitLifecyclePollutionVersion = "ctp2-source-unit-lifecycle-pollution-v1"

type NativeUnitLifecyclePollution struct {
	ID              string `json:"id"`
	SourceIndex     int    `json:"source_index"`
	LaunchPollution int    `json:"launch_pollution"`
	DeathPollution  int    `json:"death_pollution"`
	LaunchDeclared  bool   `json:"launch_declared"`
	DeathDeclared   bool   `json:"death_declared"`
}
type RuntimeNativeUnitLifecyclePollution struct {
	Version         string                         `json:"version"`
	UnitsSourceHash string                         `json:"units_source_hash"`
	Units           []NativeUnitLifecyclePollution `json:"units"`
}

func (p *RuntimeNativeUnitLifecyclePollution) UnmarshalJSON(raw []byte) error {
	var next RuntimeNativeUnitLifecyclePollution
	if err := decodeRequiredRuntimeObject(raw, map[string]any{"version": &next.Version, "units_source_hash": &next.UnitsSourceHash, "units": &next.Units}, "native unit lifecycle pollution"); err != nil {
		return err
	}
	*p = next
	return nil
}
func (p *NativeUnitLifecyclePollution) UnmarshalJSON(raw []byte) error {
	var next NativeUnitLifecyclePollution
	if err := decodeRequiredRuntimeObject(raw, map[string]any{"id": &next.ID, "source_index": &next.SourceIndex, "launch_pollution": &next.LaunchPollution, "death_pollution": &next.DeathPollution, "launch_declared": &next.LaunchDeclared, "death_declared": &next.DeathDeclared}, "native unit lifecycle pollution record"); err != nil {
		return err
	}
	*p = next
	return nil
}

// UnitRecord.cpp130–131 initializes BOTH raw getters to0. The generated noarg
// overloads report presence, not amounts. AI086 deliberately uses raw DEATH
// on death and raw LAUNCH only for an actual Unit::Launch-equivalent callback.
func ImportNativeUnitLifecyclePollution(directory string, runtime RuntimeRules) (*RuntimeNativeUnitLifecyclePollution, error) {
	raw, err := os.ReadFile(filepath.Join(directory, "Units.txt"))
	if err != nil {
		return nil, err
	}
	if len(raw) > 4<<20 {
		return nil, fmt.Errorf("unit lifecycle pollution source too large")
	}
	records, err := ParseRetailRawRecords("Units.txt", raw, RetailCatalog{Kind: "unit", Prefixes: []string{"UNIT_"}})
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	p := &RuntimeNativeUnitLifecyclePollution{Version: NativeUnitLifecyclePollutionVersion, UnitsSourceHash: hex.EncodeToString(sum[:]), Units: []NativeUnitLifecyclePollution{}}
	for index, record := range records {
		row := NativeUnitLifecyclePollution{ID: record.ID, SourceIndex: index}
		for _, entry := range []struct {
			name     string
			value    *int
			declared *bool
		}{{"LaunchPollution", &row.LaunchPollution, &row.LaunchDeclared}, {"DeathPollution", &row.DeathPollution, &row.DeathDeclared}} {
			rawValue, declared, err := nativeSourceScalar(record, entry.name)
			if err != nil {
				return nil, err
			}
			if !declared {
				continue
			}
			value, err := strconv.ParseInt(rawValue, 10, 32)
			if err != nil {
				return nil, err
			}
			*entry.value = int(value)
			*entry.declared = true
		}
		p.Units = append(p.Units, row)
	}
	runtime.NativeUnitLifecyclePollution = p
	if err := ValidateNativeUnitLifecyclePollution(runtime); err != nil {
		return nil, err
	}
	return p, nil
}
func ValidateNativeUnitLifecyclePollution(runtime RuntimeRules) error {
	p := runtime.NativeUnitLifecyclePollution
	if p == nil {
		return nil
	}
	hash, err := hex.DecodeString(p.UnitsSourceHash)
	if p.Version != NativeUnitLifecyclePollutionVersion || err != nil || len(hash) != 32 || p.UnitsSourceHash != strings.ToLower(p.UnitsSourceHash) || p.Units == nil || len(p.Units) == 0 || len(p.Units) > 65536 || len(p.Units) != len(runtime.Units) {
		return fmt.Errorf("invalid native unit lifecycle pollution source profile/closure")
	}
	actual := map[string]bool{}
	for _, unit := range runtime.Units {
		if unit.ID == "" || actual[unit.ID] {
			return fmt.Errorf("invalid actual unit catalog")
		}
		actual[unit.ID] = true
	}
	seen := map[string]bool{}
	for index, row := range p.Units {
		if row.SourceIndex != index || !actual[row.ID] || seen[row.ID] || int64(row.LaunchPollution) < math.MinInt32 || int64(row.LaunchPollution) > math.MaxInt32 || int64(row.DeathPollution) < math.MinInt32 || int64(row.DeathPollution) > math.MaxInt32 || !row.LaunchDeclared && row.LaunchPollution != 0 || !row.DeathDeclared && row.DeathPollution != 0 {
			return fmt.Errorf("invalid unit lifecycle pollution ordinal/reference/default/signed32")
		}
		seen[row.ID] = true
	}
	return nil
}
func (p *RuntimeNativeUnitLifecyclePollution) Unit(id string) (NativeUnitLifecyclePollution, bool) {
	if p != nil {
		for _, row := range p.Units {
			if row.ID == id {
				return row, true
			}
		}
	}
	return NativeUnitLifecyclePollution{}, false
}
func validateNativeUnitLifecyclePollutionJSON(raw []byte) error {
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
		if strings.EqualFold(key.(string), "native_unit_lifecycle_pollution") {
			if seen || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
				return fmt.Errorf("duplicate/null native unit lifecycle pollution")
			}
			seen = true
		}
	}
	return nil
}
