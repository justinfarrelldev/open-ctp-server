package rules

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

const NativeUnitBeginVersion = "ctp2-source-unit-begin-v1"

// Source UnitRecord flags read by UnitData::BeginTurn. Nil is unknown, not a
// known false declaration. This static binding carries no callback authority.
type RuntimeNativeUnitBegin struct {
	Version         string `json:"version"`
	UnitID          string `json:"unit_id"`
	SourceSHA256    string `json:"source_sha256"`
	SourceIndex     int    `json:"source_index"`
	HearGossip      bool   `json:"hear_gossip"`
	NoFuelThenCrash bool   `json:"no_fuel_then_crash"`
}

func (p *RuntimeNativeUnitBegin) UnmarshalJSON(raw []byte) error {
	var next RuntimeNativeUnitBegin
	if err := decodeRequiredRuntimeObject(raw, map[string]any{"version": &next.Version, "unit_id": &next.UnitID, "source_sha256": &next.SourceSHA256, "source_index": &next.SourceIndex, "hear_gossip": &next.HearGossip, "no_fuel_then_crash": &next.NoFuelThenCrash}, "native unit BeginTurn"); err != nil {
		return err
	}
	if err := ValidateNativeUnitBegin(&next, next.UnitID); err != nil {
		return err
	}
	*p = next
	return nil
}
func ValidateNativeUnitBegin(p *RuntimeNativeUnitBegin, id string) error {
	if p == nil {
		return nil
	}
	if p.Version != NativeUnitBeginVersion || p.UnitID == "" || p.UnitID != id || !validOriginalAIHash(p.SourceSHA256) || p.SourceIndex < 0 || p.SourceIndex >= 1<<20 {
		return fmt.Errorf("invalid source unit BeginTurn profile")
	}
	return nil
}
func CompileNativeUnitBegin(raw []byte) ([]RuntimeNativeUnitBegin, error) {
	if len(raw) == 0 || len(raw) > maxNativeUnitActionSourceBytes {
		return nil, fmt.Errorf("source unit BeginTurn byte bound")
	}
	// The generic raw tree does not distinguish a valueless flag from an
	// empty block; retain that lexer-level distinction before using the tree.
	tokens, err := lexRetailCTP2(string(raw), "Units.txt")
	if err != nil {
		return nil, err
	}
	if len(tokens) > 1<<20 {
		return nil, fmt.Errorf("source unit BeginTurn token bound")
	}
	depth := 0
	for i, t := range tokens {
		if depth == 1 && (t.value == "HearGossip" || t.value == "NoFuelThenCrash") && i+1 < len(tokens) && tokens[i+1].value == "{" {
			return nil, fmt.Errorf("source unit BeginTurn flag is a block")
		}
		if t.value == "{" {
			depth++
		}
		if t.value == "}" {
			depth--
		}
	}
	records, err := ParseRetailRawRecords("Units.txt", raw, RetailCatalog{Kind: "unit", Prefixes: []string{"UNIT_"}})
	if err != nil {
		return nil, err
	}
	if len(records) == 0 || len(records) >= 1<<20 {
		return nil, fmt.Errorf("source unit BeginTurn record bound")
	}
	digest := sha256.Sum256(raw)
	hash := hex.EncodeToString(digest[:])
	out := make([]RuntimeNativeUnitBegin, 0, len(records))
	seen := map[string]bool{}
	for index, record := range records {
		if seen[record.ID] {
			return nil, fmt.Errorf("duplicate source unit BeginTurn identity")
		}
		seen[record.ID] = true
		row := RuntimeNativeUnitBegin{Version: NativeUnitBeginVersion, UnitID: record.ID, SourceIndex: index, SourceSHA256: hash}
		for _, flag := range []struct {
			name   string
			target *bool
		}{{"HearGossip", &row.HearGossip}, {"NoFuelThenCrash", &row.NoFuelThenCrash}} {
			fields := record.FieldsByKey(flag.name)
			if len(fields) > 1 {
				return nil, fmt.Errorf("duplicate source unit BeginTurn flag")
			}
			if len(fields) == 1 {
				if len(fields[0].Values) != 0 || fields[0].Fields != nil {
					return nil, fmt.Errorf("source unit BeginTurn flag is not valueless")
				}
				*flag.target = true
			}
		}
		out = append(out, row)
	}
	return out, nil
}
