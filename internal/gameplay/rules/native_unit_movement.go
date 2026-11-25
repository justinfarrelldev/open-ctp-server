package rules

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
	"strings"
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
	tokens, err := lexRetailCTP2(string(raw), "Units.txt")
	if err != nil {
		return nil, err
	}
	if len(tokens) > 1<<20 {
		return nil, fmt.Errorf("native movement source token bound")
	}
	digest := sha256.Sum256(raw)
	hash := hex.EncodeToString(digest[:])
	out := []RuntimeNativeUnitMovement{}
	ids := map[string]bool{}
	for at := 0; at < len(tokens); {
		if at+1 >= len(tokens) || tokens[at+1].value != "{" {
			at++
			continue
		}
		id := tokens[at].value
		if !strings.HasPrefix(id, "UNIT_") || ids[id] {
			return nil, fmt.Errorf("invalid/duplicate native movement source identity")
		}
		ids[id] = true
		end, known := nativeActionClosing(tokens, at+1)
		if !known {
			return nil, fmt.Errorf("unclosed native movement record")
		}
		p := RuntimeNativeUnitMovement{Version: NativeUnitMovementVersion, UnitID: id, SourceSHA256: hash, SourceIndex: len(out)}
		seen := map[string]bool{}
		for n := at + 2; n < end; n++ {
			key := tokens[n].value
			if key == "{" {
				close, known := nativeActionClosing(tokens, n)
				if !known || close > end {
					return nil, fmt.Errorf("unclosed native movement nested record")
				}
				n = close
				continue
			}
			if key != "MaxMovePoints" && key != "LossMoveToDmgNone" && key != "LossMoveToDmgTwo" {
				continue
			}
			if seen[key] || n+1 < end && (tokens[n+1].value == "{" || tokens[n+1].value == ":") {
				return nil, fmt.Errorf("ambiguous native movement source %s", id)
			}
			seen[key] = true
			if key == "MaxMovePoints" {
				if n+1 >= end {
					return nil, fmt.Errorf("missing native maximum movement")
				}
				n++
				p.Maximum, err = strconv.ParseFloat(tokens[n].value, 64)
				if err != nil {
					return nil, err
				}
				if n+1 < end && tokens[n+1].value == "{" {
					return nil, fmt.Errorf("native maximum movement is not a block")
				}
				p.MaximumDeclared = true
			} else {
				if n+1 < end {
					if _, err := strconv.ParseFloat(tokens[n+1].value, 64); err == nil {
						return nil, fmt.Errorf("numeric native movement flag")
					}
				}
				if key == "LossMoveToDmgNone" {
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
		if len(out) >= 1<<20 {
			return nil, fmt.Errorf("native movement source record bound")
		}
		at = end + 1
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("native unit movement source unavailable")
	}
	return out, nil
}
func validateNativeUnitMovementRuntime(runtime RuntimeRules) error {
	if err := ValidateNativeUnitVision(runtime.NativeUnitVision); err != nil {
		return err
	}
	if runtime.NativeUnitMovementVersion != "" && (runtime.NativeUnitMovementVersion != NativeUnitMovementVersion || runtime.NativeUnitHealthVersion != NativeUnitHealthVersion) {
		return fmt.Errorf("native movement requires exact source HP and genuine physical birth")
	}
	for _, unit := range runtime.Units {
		if err := ValidateNativeUnitBegin(unit.NativeBegin, unit.ID); err != nil {
			return err
		}
		if p := unit.NativeBegin; p != nil {
			m := unit.NativeMovement
			if runtime.NativeSourceEventsVersion != NativeSourceEventsVersion || runtime.NativeUnitResetVersion != NativeUnitResetVersion || runtime.UnitActionStateVersion != OriginalUnitActionStateVersion || m == nil || m.SourceSHA256 != p.SourceSHA256 || m.SourceIndex != p.SourceIndex {
				return fmt.Errorf("unit BeginTurn profile detached from source movement/reset identity")
			}
		}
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
