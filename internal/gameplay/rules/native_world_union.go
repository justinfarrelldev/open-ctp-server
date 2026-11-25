package rules

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

const NativeWorldUnionVersion = "ctp2-source-world-union-v1"

// Complete source-order identity table, with precisely the optional getters
// used by World Union. A nil compartment is UNKNOWN, not a missing record.
type NativeWorldUnion struct {
	GaiaTowers *NativeGaiaTowerBinding  `json:"gaia_towers,omitempty"`
	Version    string                   `json:"version"`
	SourceHash string                   `json:"source_hash"`
	Objects    []NativeWorldUnionObject `json:"objects"`
}
type NativeGaiaTowerBinding struct {
	RecordPresent bool   `json:"record_present"`
	ImprovementID string `json:"improvement_id"`
}

func (p *NativeGaiaTowerBinding) UnmarshalJSON(raw []byte) error {
	var next NativeGaiaTowerBinding
	if err := decodeRequiredRuntimeObject(raw, map[string]any{"record_present": &next.RecordPresent, "improvement_id": &next.ImprovementID}, "source Gaia tower binding"); err != nil {
		return err
	}
	*p = next
	return nil
}

type NativeWorldUnionObject struct {
	Gaia            *NativeGaiaObjectGetters `json:"gaia,omitempty"`
	ID              string                   `json:"id"`
	MinCoverage     *float64                 `json:"min_coverage"`
	TurnsToActivate *int32                   `json:"turns_to_activate"`
}

func (p *NativeWorldUnion) UnmarshalJSON(raw []byte) error {
	var next NativeWorldUnion
	if len(raw) > 256<<10 {
		return fmt.Errorf("source endgame pin exceeds bound")
	}
	if err := decodeRuntimeObject(raw, map[string]any{"version": &next.Version, "source_hash": &next.SourceHash, "objects": &next.Objects}, map[string]any{"gaia_towers": &next.GaiaTowers}, "source endgame pin"); err != nil {
		return err
	}
	if err := ValidateNativeWorldUnion(&next); err != nil {
		return err
	}
	*p = next
	return nil
}
func (p *NativeWorldUnionObject) UnmarshalJSON(raw []byte) error {
	var next NativeWorldUnionObject
	fields := map[string]any{"id": &next.ID, "min_coverage": &next.MinCoverage, "turns_to_activate": &next.TurnsToActivate, "gaia": &next.Gaia}
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return fmt.Errorf("source endgame record requires object")
	}
	for d.More() {
		token, err = d.Token()
		if err != nil {
			return err
		}
		key, ok := token.(string)
		if !ok {
			return fmt.Errorf("invalid source endgame key")
		}
		target, ok := fields[key]
		if !ok {
			return fmt.Errorf("unknown/duplicate source endgame key")
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		if (key == "id" || key == "gaia") && bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("null endgame identity")
		}
		if err := json.Unmarshal(value, target); err != nil {
			return err
		}
		delete(fields, key)
	}
	if _, err := d.Token(); err != nil {
		return err
	}
	delete(fields, "gaia") // Old pins lack the additional getter closure: unknown.
	if len(fields) != 0 {
		return fmt.Errorf("missing endgame getter presence")
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("trailing endgame record")
	}
	*p = next
	return nil
}
func ValidateNativeWorldUnion(p *NativeWorldUnion) error {
	if p == nil || p.Version != NativeWorldUnionVersion || !validOriginalAIHash(p.SourceHash) || p.Objects == nil || len(p.Objects) > 512 {
		return fmt.Errorf("invalid source endgame table")
	}
	if p.GaiaTowers != nil {
		if p.GaiaTowers.RecordPresent != strings.HasPrefix(p.GaiaTowers.ImprovementID, "TILEIMP_") || !p.GaiaTowers.RecordPresent && p.GaiaTowers.ImprovementID != "" {
			return fmt.Errorf("invalid source Gaia tower reference")
		}
	}
	seen := map[string]bool{}
	for _, o := range p.Objects {
		if !strings.HasPrefix(o.ID, "ENDGAME_") || seen[o.ID] || o.MinCoverage != nil && (math.IsNaN(*o.MinCoverage) || math.IsInf(*o.MinCoverage, 0) || *o.MinCoverage < 0 || *o.MinCoverage > 1) || o.TurnsToActivate != nil && *o.TurnsToActivate < 0 {
			return fmt.Errorf("invalid source endgame getters")
		}
		if o.Gaia != nil {
			if err := validateNativeGaiaObjectGetters(o.Gaia); err != nil {
				return err
			}
		}
		seen[o.ID] = true
	}
	if p.GaiaTowers != nil && p.GaiaTowers.RecordPresent != seen["ENDGAME_PROCESSING_TOWER"] {
		return fmt.Errorf("source Gaia binding/table identity mismatch")
	}
	return nil
}
func ValidateNativeWorldUnionRuntime(r RuntimeRules) error {
	p := r.NativeWorldUnion
	if err := ValidateNativeWorldUnion(p); err != nil {
		return err
	}
	if p == nil || p.GaiaTowers == nil || !p.GaiaTowers.RecordPresent {
		return nil
	}
	for _, record := range r.TerrainImprovements {
		if record.ID == p.GaiaTowers.ImprovementID {
			return nil
		}
	}
	return fmt.Errorf("source Gaia tower has no runtime terrain-improvement reference")
}

func CompileNativeWorldUnion(source []byte) (*NativeWorldUnion, error) {
	if len(source) == 0 || len(source) > 4<<20 {
		return nil, fmt.Errorf("source EndGameObjects size invalid")
	}
	// The original lexer handles //, # and block comments without treating
	// quoted comment markers as comments. The legacy retail lexer does not.
	lexed, err := lexOriginalAI("EndGameObjects.txt", source)
	if err != nil {
		return nil, err
	}
	tokens := make([]token, len(lexed))
	for n, t := range lexed {
		tokens[n] = token{value: t.value, line: t.line}
	}
	rows := []RetailRawRecord{}
	for index := 0; index < len(tokens); {
		if index == 0 {
			if _, err := strconv.ParseUint(tokens[index].value, 10, 32); err == nil {
				index++
				continue
			}
		}
		if index+1 >= len(tokens) || !strings.HasPrefix(tokens[index].value, "ENDGAME_") || tokens[index+1].value != "{" {
			return nil, fmt.Errorf("incomplete source endgame identity table")
		}
		fields, next, err := parseRetailFields(tokens, index+2, "EndGameObjects.txt", tokens[index].value)
		if err != nil {
			return nil, err
		}
		rows = append(rows, RetailRawRecord{Kind: "endgame", ID: tokens[index].value, Fields: fields})
		index = next
	}
	hash := sha256.Sum256(source)
	p := &NativeWorldUnion{Version: NativeWorldUnionVersion, SourceHash: hex.EncodeToString(hash[:]), Objects: []NativeWorldUnionObject{}, GaiaTowers: &NativeGaiaTowerBinding{}}
	for _, row := range rows {
		o := NativeWorldUnionObject{ID: row.ID}
		// InitializeStatics builds its building/wonder masks from ALL rows,
		// including optional bindings on non-Gaia-named endgame records.
		o.Gaia, err = compileNativeGaiaObjectGetters(row.Fields)
		if err != nil {
			return nil, err
		}
		if row.ID == "ENDGAME_PROCESSING_TOWER" {
			found := false
			for _, f := range row.Fields {
				if f.Key != "TerrainImprovement" {
					continue
				}
				if found || len(f.Values) != 1 || len(f.Fields) != 0 {
					return nil, fmt.Errorf("ambiguous source Gaia tower improvement")
				}
				found = true
				p.GaiaTowers.RecordPresent = true
				p.GaiaTowers.ImprovementID = f.Values[0]
			}
			if !found {
				return nil, fmt.Errorf("source Gaia tower has no improvement pointer")
			}
		}
		seen := map[string]bool{}
		for _, f := range row.Fields {
			if f.Key != "MinCoverage" && f.Key != "TurnsToActivate" {
				continue
			}
			if seen[f.Key] || len(f.Values) != 1 || len(f.Fields) != 0 {
				return nil, fmt.Errorf("ambiguous source endgame getter %s", f.Key)
			}
			seen[f.Key] = true
			if f.Key == "MinCoverage" {
				v, err := strconv.ParseFloat(f.Values[0], 64)
				if err != nil {
					return nil, err
				}
				o.MinCoverage = &v
			} else {
				v, err := strconv.ParseInt(f.Values[0], 10, 32)
				if err != nil {
					return nil, err
				}
				n := int32(v)
				o.TurnsToActivate = &n
			}
		}
		p.Objects = append(p.Objects, o)
	}
	return p, ValidateNativeWorldUnion(p)
}
func validateNativeWorldUnionJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return fmt.Errorf("endgame runtime pin requires object")
	}
	seen, records := false, false
	for d.More() {
		token, err = d.Token()
		if err != nil {
			return err
		}
		key := token.(string)
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		records = records || strings.EqualFold(key, "records")
		if !strings.EqualFold(key, "native_world_union") {
			continue
		}
		if seen || key != "native_world_union" || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("ambiguous source endgame runtime pin")
		}
		var p NativeWorldUnion
		if err := json.Unmarshal(value, &p); err != nil {
			return err
		}
		seen = true
	}
	if seen && records {
		return fmt.Errorf("endgame pin requires explicit runtime projection")
	}
	return nil
}
