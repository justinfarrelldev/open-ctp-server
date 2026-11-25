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
	"reflect"
	"strconv"
	"strings"
)

const NativeReadinessVersion = "ctp2-source-readiness-v1"

// Explicit corrected event boundary; old immutable v1 pins keep their declared
// PlayerBegin compatibility. Import/default activation is deliberately separate.
const NativeReadinessAllCitiesVersion = "ctp2-source-readiness-all-cities-v2"

type NativeReadinessGovernment struct {
	ID                  string  `json:"id"`
	SourceIndex         int     `json:"source_index"`
	PeaceHP             float64 `json:"peace_hp"`
	AlertHP             float64 `json:"alert_hp"`
	WarHP               float64 `json:"war_hp"`
	TurnsToNewReadiness int     `json:"turns_to_new_readiness"`
	PeaceHPDeclared     bool    `json:"peace_hp_declared"`
	AlertHPDeclared     bool    `json:"alert_hp_declared"`
	WarHPDeclared       bool    `json:"war_hp_declared"`
	TurnsDeclared       bool    `json:"turns_declared"`
}

type RuntimeNativeReadiness struct {
	Material             *RuntimeNativeReadinessMaterial `json:"material,omitempty"`
	Version              string                          `json:"version"`
	GovernmentSourceHash string                          `json:"government_source_hash"`
	Governments          []NativeReadinessGovernment     `json:"governments"`
}

func (p *RuntimeNativeReadiness) UnmarshalJSON(raw []byte) error {
	type plain RuntimeNativeReadiness
	var next plain
	if err := nativeJSONShape(raw, reflect.TypeOf(next)); err != nil {
		return err
	}
	if err := json.Unmarshal(raw, &next); err != nil {
		return err
	}
	*p = RuntimeNativeReadiness(next)
	return nil
}
func (p *NativeReadinessGovernment) UnmarshalJSON(raw []byte) error {
	var next NativeReadinessGovernment
	if err := decodeRequiredRuntimeObject(raw, map[string]any{"id": &next.ID, "source_index": &next.SourceIndex, "peace_hp": &next.PeaceHP, "alert_hp": &next.AlertHP, "war_hp": &next.WarHP, "turns_to_new_readiness": &next.TurnsToNewReadiness, "peace_hp_declared": &next.PeaceHPDeclared, "alert_hp_declared": &next.AlertHPDeclared, "war_hp_declared": &next.WarHPDeclared, "turns_declared": &next.TurnsDeclared}, "native readiness government"); err != nil {
		return err
	}
	*p = next
	return nil
}

// Generated GovernmentRecord.cpp55–61 initializes omitted getters to EXACT0.
// Presence is retained separately; neither omission nor zero means default1.
func ImportNativeReadiness(directory string, runtime RuntimeRules) (*RuntimeNativeReadiness, error) {
	raw, err := os.ReadFile(filepath.Join(directory, "govern.txt"))
	if err != nil {
		return nil, err
	}
	records, err := ParseRetailRawRecords("govern.txt", raw, RetailCatalog{Kind: "government", Prefixes: []string{"GOVERNMENT_"}})
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	p := &RuntimeNativeReadiness{Version: NativeReadinessVersion, GovernmentSourceHash: hex.EncodeToString(sum[:]), Governments: []NativeReadinessGovernment{}}
	for index, record := range records {
		row := NativeReadinessGovernment{ID: record.ID, SourceIndex: index}
		for _, entry := range []struct {
			name     string
			value    *float64
			declared *bool
		}{{"ReadyPeaceHP", &row.PeaceHP, &row.PeaceHPDeclared}, {"ReadyAlertHP", &row.AlertHP, &row.AlertHPDeclared}, {"ReadyWarHP", &row.WarHP, &row.WarHPDeclared}} {
			rawValue, declared, err := nativeSourceScalar(record, entry.name)
			if err != nil {
				return nil, err
			}
			if !declared {
				continue
			}
			value, err := strconv.ParseFloat(rawValue, 64)
			if err != nil {
				return nil, err
			}
			*entry.value = value
			*entry.declared = true
		}
		rawValue, declared, err := nativeSourceScalar(record, "TurnsToNewReadiness")
		if err != nil {
			return nil, err
		}
		if declared {
			value, err := strconv.ParseInt(rawValue, 10, 32)
			if err != nil {
				return nil, err
			}
			row.TurnsToNewReadiness = int(value)
			row.TurnsDeclared = true
		}
		p.Governments = append(p.Governments, row)
	}
	runtime.NativeReadiness = p
	if err := ValidateNativeReadiness(runtime); err != nil {
		return nil, err
	}
	return p, nil
}

func ValidateNativeReadiness(runtime RuntimeRules) error {
	p := runtime.NativeReadiness
	if p == nil {
		return nil
	}
	if p.Material != nil {
		if runtime.NativeUnitHealthVersion != NativeUnitHealthVersion || runtime.NativeArmyRosterVersion != NativeArmyRosterVersion || runtime.NativeTransitVersion != NativeTransitVersion || runtime.NativePhysicalQueueVersion != NativePhysicalQueueVersion || runtime.NativeEconomy == nil || runtime.NativeEconomy.PipelineVersion != NativeEconomicPipelineV1 || runtime.NativeEconomy.WorldEcology == nil || p.Material.GovernmentSourceHash != p.GovernmentSourceHash {
			return fmt.Errorf("native material requires actual raw HP/army/transit/queue/world pipeline")
		}
		for _, unit := range runtime.Units {
			if unit.NativeHealth == nil || unit.NativeHealth.SourceSHA256 != p.Material.UnitSourceHash {
				return fmt.Errorf("native material and unit traits source cohorts differ")
			}
		}
	}
	if err := validateNativeReadinessMaterial(p.Material, runtime); err != nil {
		return err
	}
	switch p.Version {
	case NativeReadinessVersion:
	case NativeReadinessAllCitiesVersion:
		if runtime.NativeSourceEventsVersion != NativeSourceEventsVersion {
			return fmt.Errorf("corrected readiness requires source event boundary")
		}
	default:
		return fmt.Errorf("invalid native readiness profile/source closure")
	}
	hash, err := hex.DecodeString(p.GovernmentSourceHash)
	if err != nil || len(hash) != 32 || p.GovernmentSourceHash != strings.ToLower(p.GovernmentSourceHash) || p.Governments == nil || len(p.Governments) == 0 || len(p.Governments) > 16384 || len(p.Governments) != len(runtime.Governments) {
		return fmt.Errorf("invalid native readiness profile/source closure")
	}
	actual := map[string]bool{}
	for _, government := range runtime.Governments {
		if government.ID == "" || actual[government.ID] {
			return fmt.Errorf("invalid readiness runtime government")
		}
		actual[government.ID] = true
	}
	seen := map[string]bool{}
	for index, row := range p.Governments {
		if row.SourceIndex != index || !actual[row.ID] || seen[row.ID] || int64(row.TurnsToNewReadiness) < math.MinInt32 || int64(row.TurnsToNewReadiness) > math.MaxInt32 || !row.TurnsDeclared && row.TurnsToNewReadiness != 0 {
			return fmt.Errorf("invalid readiness government order/reference/default")
		}
		seen[row.ID] = true
		for _, entry := range []struct {
			value    float64
			declared bool
		}{{row.PeaceHP, row.PeaceHPDeclared}, {row.AlertHP, row.AlertHPDeclared}, {row.WarHP, row.WarHPDeclared}} {
			if math.IsNaN(entry.value) || math.IsInf(entry.value, 0) || !entry.declared && entry.value != 0 {
				return fmt.Errorf("invalid raw readiness HP/default")
			}
		}
	}
	return nil
}
func (p *RuntimeNativeReadiness) Government(id string) (NativeReadinessGovernment, bool) {
	if p == nil {
		return NativeReadinessGovernment{}, false
	}
	for _, row := range p.Governments {
		if row.ID == id {
			return row, true
		}
	}
	return NativeReadinessGovernment{}, false
}

func validateNativeReadinessJSON(raw []byte) error {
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
		if strings.EqualFold(key.(string), "native_readiness") {
			if seen || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
				return fmt.Errorf("duplicate/null native readiness profile")
			}
			seen = true
		}
	}
	return nil
}
