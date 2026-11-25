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

const NativeTurnConstantsVersion = "ctp2-source-turn-constants-v1"

// Raw source doubles used by ordinary UnitData::EndTurn. Absence is unknown;
// neither the old rounded improvement rate nor an invented default is a pin.
type RuntimeNativeTurnConstants struct {
	Version        string                     `json:"version"`
	SourceSHA256   string                     `json:"source_sha256"`
	CityHealRate   float64                    `json:"city_heal_rate"`
	NormalHealRate float64                    `json:"normal_heal_rate"`
	NewYear        *RuntimeNativeYearMessages `json:"new_year,omitempty"`
}

// Optional retained Const bounds. Missing in an older pin is UNKNOWN, not a
// license to disable year warnings or infer them from the server turn limit.
type RuntimeNativeYearMessages struct {
	EarlyWarningYear int `json:"early_warning_year"`
	EndYear          int `json:"end_year"`
}

func (p *RuntimeNativeYearMessages) UnmarshalJSON(raw []byte) error {
	var next RuntimeNativeYearMessages
	if err := decodeRequiredRuntimeObject(raw, map[string]any{"early_warning_year": &next.EarlyWarningYear, "end_year": &next.EndYear}, "source year messages"); err != nil {
		return err
	}
	if err := validateNativeYearMessages(&next); err != nil {
		return err
	}
	*p = next
	return nil
}
func validateNativeYearMessages(p *RuntimeNativeYearMessages) error {
	if p != nil && (p.EarlyWarningYear < math.MinInt32 || p.EarlyWarningYear > math.MaxInt32 || p.EndYear < math.MinInt32 || p.EndYear > math.MaxInt32 || p.EarlyWarningYear > p.EndYear) {
		return fmt.Errorf("invalid source year message bounds")
	}
	return nil
}

func (p *RuntimeNativeTurnConstants) UnmarshalJSON(raw []byte) error {
	var next RuntimeNativeTurnConstants
	if err := decodeRuntimeObject(raw, map[string]any{"version": &next.Version, "source_sha256": &next.SourceSHA256, "city_heal_rate": &next.CityHealRate, "normal_heal_rate": &next.NormalHealRate}, map[string]any{"new_year": &next.NewYear}, "native turn constants"); err != nil {
		return err
	}
	if err := ValidateNativeTurnConstants(&next); err != nil {
		return err
	}
	*p = next
	return nil
}
func ValidateNativeTurnConstants(p *RuntimeNativeTurnConstants) error {
	if p == nil {
		return nil
	}
	if p.Version != NativeTurnConstantsVersion || !validOriginalAIHash(p.SourceSHA256) {
		return fmt.Errorf("invalid native turn constants identity")
	}
	for _, rate := range []float64{p.CityHealRate, p.NormalHealRate} {
		if rate < 0 || math.IsNaN(rate) || math.IsInf(rate, 0) {
			return fmt.Errorf("invalid native source healing rate")
		}
	}
	return validateNativeYearMessages(p.NewYear)
}
func validateNativeTurnConstantsJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		return fmt.Errorf("native turn constants require rules object")
	}
	seen, records := false, false
	for d.More() {
		token, err := d.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		key := token.(string)
		records = records || key == "records"
		if !strings.EqualFold(key, "native_turn_constants") {
			continue
		}
		if seen || key != "native_turn_constants" || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("ambiguous/null native turn constants")
		}
		var p RuntimeNativeTurnConstants
		if err := json.Unmarshal(value, &p); err != nil {
			return err
		}
		seen = true
	}
	if seen && records {
		return fmt.Errorf("native turn constants require runtime definitions")
	}
	return nil
}

func CompileNativeTurnConstants(raw []byte) (*RuntimeNativeTurnConstants, error) {
	if len(raw) == 0 || len(raw) > maxNativeUnitActionSourceBytes {
		return nil, fmt.Errorf("native turn constants source exceeds bound")
	}
	tokens, err := lexRetailCTP2(string(raw), "Const.txt")
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(raw)
	p := &RuntimeNativeTurnConstants{Version: NativeTurnConstantsVersion, SourceSHA256: hex.EncodeToString(digest[:])}
	fields := map[string]*float64{"CITY_HEAL_RATE": &p.CityHealRate, "NORMAL_HEAL_RATE": &p.NormalHealRate}
	seen := map[string]bool{}
	year := RuntimeNativeYearMessages{}
	yearFields := map[string]*int{"END_OF_GAME_YEAR_EARLY_WARNING": &year.EarlyWarningYear, "END_OF_GAME_YEAR": &year.EndYear}
	yearSeen := map[string]bool{}
	for n := 0; n < len(tokens); n++ {
		name := tokens[n].value
		if target, used := yearFields[name]; used {
			if yearSeen[name] || n+1 == len(tokens) {
				return nil, fmt.Errorf("missing/duplicate native year constant %s", name)
			}
			value, err := strconv.ParseInt(tokens[n+1].value, 10, 32)
			if err != nil {
				return nil, fmt.Errorf("invalid native year constant %s", name)
			}
			*target = int(value)
			yearSeen[name] = true
			n++
			continue
		}
		target, used := fields[name]
		if !used {
			continue
		}
		if seen[name] || n+1 == len(tokens) {
			return nil, fmt.Errorf("missing/duplicate native turn constant %s", name)
		}
		value, err := strconv.ParseFloat(tokens[n+1].value, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid native turn constant %s", name)
		}
		*target = value
		seen[name] = true
		n++
	}
	if len(seen) != len(fields) {
		return nil, fmt.Errorf("native turn constants source incomplete")
	}
	if len(yearSeen) > 0 {
		if len(yearSeen) != len(yearFields) {
			return nil, fmt.Errorf("native year constants incomplete")
		}
		p.NewYear = &year
	}
	if err := ValidateNativeTurnConstants(p); err != nil {
		return nil, err
	}
	return p, nil
}
