package rules

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
)

const NativeUnitMovementVersion = "ctp2-source-unit-movement-v1"

// UnitRecord::MaxMovePoints is a double. Missing in an actual complete record
// means the generated constructor's zero, not a legacy movement fallback.
type RuntimeNativeUnitMovement struct {
	Version         string  `json:"version"`
	UnitID          string  `json:"unit_id"`
	SourceSHA256    string  `json:"source_sha256"`
	SourceIndex     int     `json:"source_index"`
	Maximum         float64 `json:"maximum"`
	MaximumDeclared bool    `json:"maximum_declared"`
	LossMoveNone    bool    `json:"loss_move_none"`
	LossMoveTwo     bool    `json:"loss_move_two"`
}

func (p *RuntimeNativeUnitMovement) UnmarshalJSON(raw []byte) error {
	var next RuntimeNativeUnitMovement
	if err := decodeRequiredRuntimeObject(raw, map[string]any{"version": &next.Version, "unit_id": &next.UnitID, "source_sha256": &next.SourceSHA256, "source_index": &next.SourceIndex, "maximum": &next.Maximum, "maximum_declared": &next.MaximumDeclared, "loss_move_none": &next.LossMoveNone, "loss_move_two": &next.LossMoveTwo}, "native unit movement"); err != nil {
		return err
	}
	if err := ValidateNativeUnitMovement(&next, next.UnitID); err != nil {
		return err
	}
	*p = next
	return nil
}
func ValidateNativeUnitMovement(p *RuntimeNativeUnitMovement, id string) error {
	if p == nil {
		return nil
	}
	if p.Version != NativeUnitMovementVersion || p.UnitID == "" || p.UnitID != id || !validOriginalAIHash(p.SourceSHA256) || p.SourceIndex < 0 || p.SourceIndex >= 1<<20 || p.Maximum < 0 || p.Maximum > math.MaxInt32 || math.IsNaN(p.Maximum) || math.IsInf(p.Maximum, 0) || !p.MaximumDeclared && p.Maximum != 0 {
		return fmt.Errorf("invalid native unit movement profile")
	}
	return nil
}
func CompileNativeUnitMovement(raw []byte) ([]RuntimeNativeUnitMovement, error) {
	if len(raw) == 0 || len(raw) > maxNativeUnitActionSourceBytes {
		return nil, fmt.Errorf("native unit movement source exceeds bound")
	}
	records, err := ParseRetailRawRecords("Units.txt", raw, RetailCatalog{Kind: "unit", Prefixes: []string{"UNIT_"}})
	if err != nil {
		return nil, err
	}
	if len(records) == 0 || len(records) >= 1<<20 {
		return nil, fmt.Errorf("native unit movement source unavailable")
	}
	digest := sha256.Sum256(raw)
	hash := hex.EncodeToString(digest[:])
	out := make([]RuntimeNativeUnitMovement, 0, len(records))
	for n, record := range records {
		p := RuntimeNativeUnitMovement{Version: NativeUnitMovementVersion, UnitID: record.ID, SourceSHA256: hash, SourceIndex: n}
		seen := map[string]bool{}
		for _, field := range record.Fields {
			if field.Key != "MaxMovePoints" && field.Key != "LossMoveToDmgNone" && field.Key != "LossMoveToDmgTwo" {
				continue
			}
			if seen[field.Key] || len(field.Fields) != 0 {
				return nil, fmt.Errorf("ambiguous native movement source %s", record.ID)
			}
			seen[field.Key] = true
			if field.Key == "MaxMovePoints" {
				if len(field.Values) != 1 {
					return nil, fmt.Errorf("invalid native maximum movement")
				}
				p.Maximum, err = strconv.ParseFloat(field.Values[0], 64)
				if err != nil {
					return nil, err
				}
				p.MaximumDeclared = true
			} else {
				if len(field.Values) != 0 {
					return nil, fmt.Errorf("invalid native movement flag")
				}
				if field.Key == "LossMoveToDmgNone" {
					p.LossMoveNone = true
				} else {
					p.LossMoveTwo = true
				}
			}
		}
		if err := ValidateNativeUnitMovement(&p, p.UnitID); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}
func validateNativeUnitMovementRuntime(runtime RuntimeRules) error {
	if runtime.NativeUnitMovementVersion != "" && (runtime.NativeUnitMovementVersion != NativeUnitMovementVersion || runtime.NativeUnitHealthVersion != NativeUnitHealthVersion) {
		return fmt.Errorf("native movement requires exact source HP and genuine physical birth")
	}
	for _, unit := range runtime.Units {
		if err := ValidateNativeUnitMovement(unit.NativeMovement, unit.ID); err != nil {
			return err
		}
		if runtime.NativeUnitMovementVersion == "" {
			if unit.NativeMovement != nil {
				return fmt.Errorf("unselected native movement trait")
			}
			continue
		}
		if unit.NativeMovement == nil || unit.NativeHealth == nil || unit.NativeMovement.SourceIndex != unit.NativeHealth.SourceIndex || unit.NativeMovement.SourceSHA256 != unit.NativeHealth.SourceSHA256 {
			return fmt.Errorf("native movement/HP source binding unavailable")
		}
	}
	return nil
}
