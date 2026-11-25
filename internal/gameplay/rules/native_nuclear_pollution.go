package rules

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

const NativeNuclearPollutionVersion = "ctp2-source-nuclear-pollution-v1"

// Exact raw getters for Pollution::AddNukePollution. Missing old metadata is
// UNKNOWN, not zero/default5/default1000000. This value is not execution authority.
type NativeNuclearPollution struct {
	Version          string `json:"version"`
	ConstSourceHash  string `json:"const_source_hash"`
	KillTileAttempts int32  `json:"kill_tile_attempts"`
	Pollution        int32  `json:"pollution"`
}

func (p *NativeNuclearPollution) UnmarshalJSON(raw []byte) error {
	var next NativeNuclearPollution
	if err := decodeRequiredRuntimeObject(raw, map[string]any{"version": &next.Version, "const_source_hash": &next.ConstSourceHash, "kill_tile_attempts": &next.KillTileAttempts, "pollution": &next.Pollution}, "native nuclear pollution"); err != nil {
		return err
	}
	if err := ValidateNativeNuclearPollution(&next); err != nil {
		return err
	}
	*p = next
	return nil
}
func ValidateNativeNuclearPollution(p *NativeNuclearPollution) error {
	if p == nil || p.Version != NativeNuclearPollutionVersion || !validOriginalAIHash(p.ConstSourceHash) || p.KillTileAttempts < 0 || p.KillTileAttempts > 1<<16-1 {
		return fmt.Errorf("invalid/unavailable source nuclear pollution constants")
	}
	return nil
}

// Only the new optional pin gets stricter envelope admission; existing games
// and legacy constant fields keep their captured behavior and identities.
func validateNativeNuclearPollutionJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return fmt.Errorf("nuclear runtime pin requires object")
	}
	seen, records := false, false
	for d.More() {
		keyToken, err := d.Token()
		if err != nil {
			return err
		}
		key := keyToken.(string)
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		records = records || strings.EqualFold(key, "records")
		if !strings.EqualFold(key, "native_nuclear_pollution") {
			continue
		}
		if seen || key != "native_nuclear_pollution" || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("ambiguous/null nuclear runtime pin")
		}
		var p NativeNuclearPollution
		if err := json.Unmarshal(value, &p); err != nil {
			return err
		}
		seen = true
	}
	if seen && records {
		return fmt.Errorf("nuclear constants require explicit runtime projection")
	}
	return nil
}

func CompileNativeNuclearPollution(source []byte) (*NativeNuclearPollution, error) {
	if len(source) == 0 || len(source) > 4<<20 {
		return nil, fmt.Errorf("source nuclear constants exceed bound")
	}
	tokens, err := lexOriginalAI("Const.txt", source)
	if err != nil {
		return nil, err
	}
	wanted := map[string]bool{"NUKE_KILL_TILES": true, "POLLUTION_CAUSED_BY_NUKE": true}
	values := map[string]int32{}
	for n, token := range tokens {
		if !wanted[token.value] {
			continue
		}
		if _, seen := values[token.value]; seen || n+1 >= len(tokens) || tokens[n+1].line != token.line {
			return nil, fmt.Errorf("duplicate/missing nuclear constant %s", token.value)
		}
		value, err := strconv.ParseInt(tokens[n+1].value, 10, 32)
		if err != nil || value < math.MinInt32 || value > math.MaxInt32 {
			return nil, fmt.Errorf("invalid source nuclear constant %s", token.value)
		}
		values[token.value] = int32(value)
	}
	if len(values) != len(wanted) {
		return nil, fmt.Errorf("incomplete source nuclear constants")
	}
	sum := sha256.Sum256(source)
	p := &NativeNuclearPollution{Version: NativeNuclearPollutionVersion, ConstSourceHash: hex.EncodeToString(sum[:]), KillTileAttempts: values["NUKE_KILL_TILES"], Pollution: values["POLLUTION_CAUSED_BY_NUKE"]}
	return p, ValidateNativeNuclearPollution(p)
}
