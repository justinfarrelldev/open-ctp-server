package rules

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
)

const NativeRevoltConstantsVersion = "ctp2-source-revolt-constants-v1"

type NativeRevoltConstants struct {
	Version           string `json:"version"`
	SourceSHA256      string `json:"source_sha256"`
	RevolutionLevel   int32  `json:"revolution_level"`
	InfluenceDistance int32  `json:"influence_distance"`
}

func (p *NativeRevoltConstants) UnmarshalJSON(raw []byte) error {
	type plain NativeRevoltConstants
	var next plain
	if err := decodeRequiredRuntimeObject(raw, map[string]any{"version": &next.Version, "source_sha256": &next.SourceSHA256, "revolution_level": &next.RevolutionLevel, "influence_distance": &next.InfluenceDistance}, "native revolt constants"); err != nil {
		return err
	}
	if err := validateNativeRevoltConstants((*NativeRevoltConstants)(&next)); err != nil {
		return err
	}
	*p = NativeRevoltConstants(next)
	return nil
}
func validateNativeRevoltConstants(p *NativeRevoltConstants) error {
	if p != nil && (p.Version != NativeRevoltConstantsVersion || !validOriginalAIHash(p.SourceSHA256) || p.InfluenceDistance < 0) {
		return fmt.Errorf("invalid native revolt source constants")
	}
	return nil
}
func CompileNativeRevoltConstants(raw []byte) (*NativeRevoltConstants, error) {
	if len(raw) == 0 || len(raw) > maxNativeUnitActionSourceBytes {
		return nil, fmt.Errorf("native revolt constants source bound")
	}
	tokens, err := lexRetailCTP2(string(raw), "Const.txt")
	if err != nil {
		return nil, err
	}
	hash := sha256.Sum256(raw)
	p := &NativeRevoltConstants{Version: NativeRevoltConstantsVersion, SourceSHA256: hex.EncodeToString(hash[:])}
	seen := map[string]bool{}
	for i, t := range tokens {
		var dst *int32
		switch t.value {
		case "REVOLUTION_LEVEL":
			dst = &p.RevolutionLevel
		case "REVOLT_INFLUENCE_DISTANCE":
			dst = &p.InfluenceDistance
		default:
			continue
		}
		if seen[t.value] || i+1 >= len(tokens) {
			return nil, fmt.Errorf("ambiguous native revolt constant")
		}
		n, err := strconv.ParseInt(tokens[i+1].value, 10, 64)
		if err != nil || n < math.MinInt32 || n > math.MaxInt32 {
			return nil, fmt.Errorf("invalid native revolt integer")
		}
		*dst = int32(n)
		seen[t.value] = true
	}
	if len(seen) != 2 {
		return nil, fmt.Errorf("missing native revolt constants")
	}
	if err = validateNativeRevoltConstants(p); err != nil {
		return nil, err
	}
	return p, nil
}
