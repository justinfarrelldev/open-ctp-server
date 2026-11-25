package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
)

const NativeEconomicInfectionVersion = "ctp2-source-infection-v1"

type NativeEconomicInfection struct {
	Version                    string  `json:"version"`
	BioTurns                   int     `json:"bio_turns"`
	NanoTurns                  int     `json:"nano_turns"`
	BioUnhappiness             int     `json:"bio_unhappiness"`
	BioSpreadChance            float64 `json:"bio_spread_chance"`
	NanoSpreadChance           float64 `json:"nano_spread_chance"`
	NanoBuildingKillPercentage float64 `json:"nano_building_kill_percentage"`
	PlagueKillPercentage       float64 `json:"plague_kill_percentage"`
}

func (p *NativeEconomicInfection) UnmarshalJSON(raw []byte) error {
	type plain NativeEconomicInfection
	var next plain
	if err := nativeJSONShape(raw, reflect.TypeOf(next)); err != nil {
		return err
	}
	if err := json.Unmarshal(raw, &next); err != nil {
		return err
	}
	value := NativeEconomicInfection(next)
	if err := validateNativeEconomicInfection(&value); err != nil {
		return err
	}
	*p = value
	return nil
}

func importNativeEconomicInfection(directory string) (*NativeEconomicInfection, error) {
	raw, err := os.ReadFile(filepath.Join(directory, "Const.txt"))
	if err != nil {
		return nil, err
	}
	tokens, err := lexOriginalAI("Const.txt", raw)
	if err != nil {
		return nil, err
	}
	p := &NativeEconomicInfection{Version: NativeEconomicInfectionVersion}
	integers := map[string]*int{"BIO_INFECTION_TURNS": &p.BioTurns, "NANO_INFECTION_TURNS": &p.NanoTurns, "BIO_INFECTION_UNHAPPINESS": &p.BioUnhappiness}
	reals := map[string]*float64{"BIO_INFECTION_SPREAD_CHANCE": &p.BioSpreadChance, "NANO_INFECTION_SPREAD_CHANCE": &p.NanoSpreadChance, "NANO_BUILDING_KILL_PERCENTAGE": &p.NanoBuildingKillPercentage, "PLAGUE_KILL_PERCENTAGE": &p.PlagueKillPercentage}
	seen := map[string]bool{}
	for n, token := range tokens {
		integer, real := integers[token.value], reals[token.value]
		if integer == nil && real == nil {
			continue
		}
		if seen[token.value] || n+1 >= len(tokens) || tokens[n+1].line != token.line {
			return nil, fmt.Errorf("missing/duplicate infection constant")
		}
		seen[token.value] = true
		if integer != nil {
			v, e := strconv.ParseInt(tokens[n+1].value, 10, 32)
			if e != nil {
				return nil, e
			}
			*integer = int(v)
		} else {
			v, e := strconv.ParseFloat(tokens[n+1].value, 64)
			if e != nil {
				return nil, e
			}
			*real = v
		}
	}
	if len(seen) != len(integers)+len(reals) {
		return nil, fmt.Errorf("incomplete source infection constants")
	}
	if err := validateNativeEconomicInfection(p); err != nil {
		return nil, err
	}
	return p, nil
}
func validateNativeEconomicInfection(p *NativeEconomicInfection) error {
	if p == nil {
		return nil
	}
	if p.Version != NativeEconomicInfectionVersion {
		return fmt.Errorf("unsupported source infection profile")
	}
	for _, v := range []int{p.BioTurns, p.NanoTurns, p.BioUnhappiness} {
		if int64(v) < math.MinInt32 || int64(v) > math.MaxInt32 {
			return fmt.Errorf("infection coefficient exceeds source sint32")
		}
	}
	for _, v := range []float64{p.BioSpreadChance, p.NanoSpreadChance, p.NanoBuildingKillPercentage, p.PlagueKillPercentage} {
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 1 {
			return fmt.Errorf("invalid source infection probability")
		}
	}
	return nil
}

// New infection/player-happiness metadata cannot be erased by a later legacy
// economy envelope. One shared scan preserves legacy semantics without either
// extension, and does not add another full-root request pass.
func validateNativeEconomicInfectionJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil {
		return err
	}
	if token != json.Delim('{') {
		return nil
	}
	envelopes := 0
	aliased := false
	present := false
	records := false
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		name := key.(string)
		if name == "records" {
			records = true
		}
		if !strings.EqualFold(name, "native_economy") {
			continue
		}
		envelopes++
		aliased = aliased || name != "native_economy"
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			continue
		}
		nested := json.NewDecoder(bytes.NewReader(value))
		first, err := nested.Token()
		if err != nil || first != json.Delim('{') {
			continue
		}
		seen := map[string]bool{}
		for nested.More() {
			child, err := nested.Token()
			if err != nil {
				return err
			}
			var entry json.RawMessage
			if err := nested.Decode(&entry); err != nil {
				return err
			}
			name := strings.ToLower(child.(string))
			if name != "infection" && name != "player_happiness" {
				continue
			}
			present = true
			if seen[name] || child != name || bytes.Equal(bytes.TrimSpace(entry), []byte("null")) {
				return fmt.Errorf("duplicate/null/aliased native economic extension")
			}
			seen[name] = true
		}
	}
	if present && (envelopes != 1 || aliased || records) {
		return fmt.Errorf("ambiguous native economic extension envelope")
	}
	return nil
}
