package rules

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
)

const NativeUnitSettlementVersion = "ctp2-source-unit-settlement-v1"

// Exact UnitRecord::GetSettle{Land,Water,Mountain,Space} bits. The CanSettle
// order predicate deliberately unions Land/Water and cannot recover these bits.
// Nil legacy metadata is unknown; a present all-false complete record is known.
// This is static source data, not founding permission or callback authority.
type RuntimeNativeUnitSettlement struct {
	Version      string `json:"version"`
	UnitID       string `json:"unit_id"`
	SourceSHA256 string `json:"source_sha256"`
	SourceIndex  int    `json:"source_index"`
	Land         bool   `json:"land"`
	Water        bool   `json:"water"`
	Mountain     bool   `json:"mountain"`
	Space        bool   `json:"space"`
}

func (p *RuntimeNativeUnitSettlement) UnmarshalJSON(raw []byte) error {
	var next RuntimeNativeUnitSettlement
	if err := decodeRequiredRuntimeObject(raw, map[string]any{"version": &next.Version, "unit_id": &next.UnitID, "source_sha256": &next.SourceSHA256, "source_index": &next.SourceIndex, "land": &next.Land, "water": &next.Water, "mountain": &next.Mountain, "space": &next.Space}, "native unit settlement"); err != nil {
		return err
	}
	if err := ValidateNativeUnitSettlement(&next, next.UnitID); err != nil {
		return err
	}
	*p = next
	return nil
}
func ValidateNativeUnitSettlement(p *RuntimeNativeUnitSettlement, id string) error {
	if p == nil {
		return nil
	}
	if p.Version != NativeUnitSettlementVersion || p.UnitID == "" || p.UnitID != id || !validOriginalAIHash(p.SourceSHA256) || p.SourceIndex < 0 || p.SourceIndex >= 1<<20 {
		return fmt.Errorf("invalid/unbound native settlement traits")
	}
	return nil
}

// CompileNativeUnitSettlement reads the actual complete source unit file. It
// preserves record order and generated zero bits without interpreting domains,
// category labels or CanSettle as proof of water ability. Unknown bit extensions
// and ambiguous declarations reject the import, never become known false.
func CompileNativeUnitSettlement(raw []byte) ([]RuntimeNativeUnitSettlement, error) {
	if len(raw) == 0 || len(raw) > maxNativeUnitActionSourceBytes {
		return nil, fmt.Errorf("native unit settlement source exceeds bound")
	}
	tokens, err := lexRetailCTP2(string(raw), "Units.txt")
	if err != nil {
		return nil, err
	}
	if len(tokens) > 1<<20 {
		return nil, fmt.Errorf("native unit settlement token bound")
	}
	digest := sha256.Sum256(raw)
	hash := hex.EncodeToString(digest[:])
	ids := map[string]bool{}
	out := []RuntimeNativeUnitSettlement{}
	for at := 0; at < len(tokens); {
		if at+1 >= len(tokens) || tokens[at+1].value != "{" {
			at++
			continue
		}
		id := tokens[at].value
		if !strings.HasPrefix(id, "UNIT_") || ids[id] {
			return nil, fmt.Errorf("invalid/duplicate native settlement unit identity")
		}
		ids[id] = true
		end, known := nativeActionClosing(tokens, at+1)
		if !known {
			return nil, fmt.Errorf("unclosed native settlement record")
		}
		row := RuntimeNativeUnitSettlement{Version: NativeUnitSettlementVersion, UnitID: id, SourceSHA256: hash, SourceIndex: len(out)}
		seen := map[string]bool{}
		for n := at + 2; n < end; n++ {
			key := tokens[n].value
			if key == "{" {
				close, known := nativeActionClosing(tokens, n)
				if !known || close > end {
					return nil, fmt.Errorf("unclosed native settlement child")
				}
				n = close
				continue
			}
			if key == "SettleLand" || key == "SettleWater" || key == "SettleMountain" || key == "SettleSpace" {
				return nil, fmt.Errorf("native settlement requires original Settle bit syntax")
			}
			if key != "Settle" {
				continue
			}
			if n+2 >= end || tokens[n+1].value != ":" {
				return nil, fmt.Errorf("malformed native settlement bit")
			}
			n += 2
			bit := tokens[n].value
			if seen[bit] {
				return nil, fmt.Errorf("duplicate native settlement bit")
			}
			seen[bit] = true
			switch bit {
			case "Land":
				row.Land = true
			case "Water":
				row.Water = true
			case "Mountain":
				row.Mountain = true
			case "Space":
				row.Space = true
			default:
				return nil, fmt.Errorf("unknown native settlement bit %q", bit)
			}
			if n+1 < end {
				value := tokens[n+1].value
				if value == "{" || value == ":" {
					return nil, fmt.Errorf("ambiguous native settlement bit")
				}
				if _, err := strconv.ParseFloat(value, 64); err == nil {
					return nil, fmt.Errorf("numeric native settlement flag")
				}
				if _, err := strconv.ParseBool(value); err == nil {
					return nil, fmt.Errorf("valued native settlement flag")
				}
			}
		}
		out = append(out, row)
		at = end + 1
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("missing native settlement unit records")
	}
	return out, nil
}
