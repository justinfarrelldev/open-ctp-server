package rules

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
	"strings"
)

const OriginalNativeUnitActionsVersion = "ctp2-2003-native-unit-action-values-v1"
const maxNativeUnitActionSourceBytes = 8 << 20

// Defaulted marks the actual generated UnitRecord.cpp constructor value, never
// an old effect helper's guessed fallback. Explicit source0 stays nondefaulted.
type NativeActionFloat struct {
	Value     float64 `json:"value"`
	Defaulted bool    `json:"defaulted,omitempty"`
}
type NativeActionInt struct {
	Value     int32 `json:"value"`
	Defaulted bool  `json:"defaulted,omitempty"`
}
type NativeActionAdmission string

const (
	nativeActionAdmitted    NativeActionAdmission = "admitted"
	nativeActionUnavailable NativeActionAdmission = "unavailable"
)

type RuntimeNativeActionBlock struct {
	Name          string                       `json:"name"`
	SourceOrdinal int                          `json:"source_ordinal"`
	Admission     NativeActionAdmission        `json:"admission"`
	Floats        map[string]NativeActionFloat `json:"floats,omitempty"`
	Ints          map[string]NativeActionInt   `json:"ints,omitempty"`
}
type RuntimeNativeUnitActions struct {
	Version      string                     `json:"version"`
	UnitID       string                     `json:"unit_id"`
	SourceIndex  int                        `json:"source_index"`
	SourceSHA256 string                     `json:"source_sha256"`
	Blocks       []RuntimeNativeActionBlock `json:"blocks"`
}
type nativeActionField struct {
	name              string
	integer, cosmetic bool
}

// These layouts/defaults are from the released generated UnitRecord.h/.cpp,
// including exact sequential order. ChanceEffect has NO DeathChance getter.
var nativeActionLayouts = map[string][]nativeActionField{
	"StealTechnology":      {{name: "RandomChance"}, {name: "SpecificChance"}, {name: "DeathChance"}, {name: "Sound", cosmetic: true}, {name: "Effect", cosmetic: true}},
	"InciteRevolution":     {{name: "Chance"}, {name: "EliteChance"}, {name: "DeathChance"}, {name: "Sound", cosmetic: true}, {name: "Effect", cosmetic: true}},
	"AssasinateRuler":      {{name: "Chance"}, {name: "EliteChance"}, {name: "DeathChance"}},
	"InvestigateReadiness": {{name: "Chance"}, {name: "EliteChance"}, {name: "DeathChance"}},
	"CreateFranchise":      {{name: "Chance"}, {name: "Sound", cosmetic: true}, {name: "Effect", cosmetic: true}},
	"CauseUnhappiness":     {{name: "Chance"}, {name: "Timer", integer: true}, {name: "Amount", integer: true}, {name: "Sound", cosmetic: true}, {name: "Effect", cosmetic: true}},
	"BioTerror":            {{name: "Chance"}, {name: "Sound", cosmetic: true}, {name: "Effect", cosmetic: true}},
	"NanoTerror":           {{name: "Chance"}, {name: "Sound", cosmetic: true}, {name: "Effect", cosmetic: true}},
	"Plague":               {{name: "Chance"}, {name: "Sound", cosmetic: true}, {name: "Effect", cosmetic: true}},
	"SlaveRaids":           {{name: "Chance"}, {name: "DeathChance"}, {name: "Timer", integer: true}, {name: "Amount", integer: true}, {name: "Sound", cosmetic: true}, {name: "Effect", cosmetic: true}},
	"UndergroundRailway":   {{name: "Chance"}, {name: "DeathChance"}, {name: "Sound", cosmetic: true}, {name: "Effect", cosmetic: true}},
	"ConvertCities":        {{name: "Chance"}, {name: "DeathChance"}, {name: "Sound", cosmetic: true}, {name: "Effect", cosmetic: true}},
	"PlantNuke":            {{name: "Chance"}, {name: "EscapeChance"}, {name: "Sound", cosmetic: true}, {name: "Effect", cosmetic: true}},
	"InvestigateCity":      {{name: "Chance"}, {name: "EliteChance"}, {name: "DeathChance"}},
}

func nativeBlockDefault(name string, ordinal int) RuntimeNativeActionBlock {
	b := RuntimeNativeActionBlock{Name: name, SourceOrdinal: ordinal, Admission: nativeActionAdmitted, Floats: map[string]NativeActionFloat{}, Ints: map[string]NativeActionInt{}}
	for _, field := range nativeActionLayouts[name] {
		if field.cosmetic {
			continue
		}
		if field.integer {
			b.Ints[field.name] = NativeActionInt{Defaulted: true}
		} else {
			b.Floats[field.name] = NativeActionFloat{Defaulted: true}
		}
	}
	return b
}
func nativeActionAssignment(b *RuntimeNativeActionBlock, key, value string) bool {
	for _, field := range nativeActionLayouts[b.Name] {
		if field.name != key {
			continue
		}
		if field.cosmetic {
			return value != "" && value != "{" && value != "}"
		}
		if field.integer {
			number, err := strconv.ParseInt(value, 10, 32)
			if err != nil {
				return false
			}
			b.Ints[key] = NativeActionInt{Value: int32(number)}
			return true
		}
		number, err := strconv.ParseFloat(value, 64)
		if err != nil || math.IsNaN(number) || math.IsInf(number, 0) || number*100 < math.MinInt32 || number*100 > math.MaxInt32 {
			return false
		}
		b.Floats[key] = NativeActionFloat{Value: number}
		return true
	}
	return false
}
func unavailableNativeBlock(name string, ordinal int) RuntimeNativeActionBlock {
	return RuntimeNativeActionBlock{Name: name, SourceOrdinal: ordinal, Admission: nativeActionUnavailable}
}
func nativeActionClosing(tokens []token, opening int) (int, bool) {
	depth := 0
	for i := opening; i < len(tokens); i++ {
		if tokens[i].value == "{" {
			depth++
		}
		if tokens[i].value == "}" {
			depth--
			if depth == 0 {
				return i, true
			}
		}
	}
	return 0, false
}

// CompileOriginalNativeUnitActions reads the actual unit file, preserving empty
// block vs absent block and source token ordinals. It does not use the legacy
// RawField projection that collapses empty braces and valueless flags together.
// Unknown/ambiguous members make ONLY that actual block unavailable.
func CompileOriginalNativeUnitActions(data []byte) ([]RuntimeNativeUnitActions, error) {
	if len(data) == 0 || len(data) > maxNativeUnitActionSourceBytes {
		return nil, fmt.Errorf("native unit action source exceeds bound")
	}
	tokens, err := lexRetailCTP2(string(data), "Units.txt")
	if err != nil {
		return nil, err
	}
	if len(tokens) > 1<<20 {
		return nil, fmt.Errorf("native unit action token work exceeds bound")
	}
	digest := sha256.Sum256(data)
	hash := hex.EncodeToString(digest[:])
	out := []RuntimeNativeUnitActions{}
	ids := map[string]bool{}
	for at := 0; at < len(tokens); {
		if at+1 >= len(tokens) || tokens[at+1].value != "{" {
			at++
			continue
		}
		name := tokens[at].value
		if !strings.HasPrefix(name, "UNIT_") || ids[name] {
			return nil, fmt.Errorf("invalid/duplicate actual native unit source identity")
		}
		ids[name] = true
		end, ok := nativeActionClosing(tokens, at+1)
		if !ok {
			return nil, fmt.Errorf("unclosed native unit record")
		}
		profile := RuntimeNativeUnitActions{Version: OriginalNativeUnitActionsVersion, UnitID: name, SourceIndex: len(out), SourceSHA256: hash, Blocks: []RuntimeNativeActionBlock{}}
		blocks := map[string]int{}
		for i := at + 2; i < end; {
			key := tokens[i].value
			layout, action := nativeActionLayouts[key]
			if !action {
				if key == "{" {
					close, known := nativeActionClosing(tokens, i)
					if !known {
						return nil, fmt.Errorf("unclosed unit source field")
					}
					i = close + 1
				} else {
					i++
				}
				continue
			}
			ordinal := i - at - 2
			block := nativeBlockDefault(key, ordinal)
			next := i + 1
			if next < end && tokens[next].value == "{" {
				close, known := nativeActionClosing(tokens, next)
				if !known || close >= end {
					return nil, fmt.Errorf("unclosed native unit action block")
				}
				seen := map[string]bool{}
				for j := next + 1; j < close; {
					field := tokens[j].value
					if seen[field] || j+1 >= close || !nativeActionAssignment(&block, field, tokens[j+1].value) {
						block = unavailableNativeBlock(key, ordinal)
						break
					}
					seen[field] = true
					j += 2
				}
				next = close + 1
			} else {
				for _, field := range layout {
					if next >= end || !nativeActionAssignment(&block, field.name, tokens[next].value) {
						block = unavailableNativeBlock(key, ordinal)
						break
					}
					next++
				}
			}
			if previous, duplicate := blocks[key]; duplicate {
				profile.Blocks[previous] = unavailableNativeBlock(key, profile.Blocks[previous].SourceOrdinal)
			} else {
				blocks[key] = len(profile.Blocks)
				profile.Blocks = append(profile.Blocks, block)
			}
			if next <= i {
				next = i + 1
			}
			i = next
		}
		if err := ValidateRuntimeNativeUnitActions(&profile, name); err != nil {
			return nil, err
		}
		out = append(out, profile)
		at = end + 1
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("native unit action file has no source unit records")
	}
	return out, nil
}
func ValidateRuntimeNativeUnitActions(profile *RuntimeNativeUnitActions, unitID string) error {
	if profile == nil {
		return nil
	}
	if profile.Version != OriginalNativeUnitActionsVersion || profile.UnitID != unitID || profile.SourceIndex < 0 || profile.SourceIndex > 1<<20 || !validOriginalOrderHash(profile.SourceSHA256) || len(profile.Blocks) > len(nativeActionLayouts) {
		return fmt.Errorf("invalid native unit action source identity/version")
	}
	seen := map[string]bool{}
	previous := -1
	for _, block := range profile.Blocks {
		layout, known := nativeActionLayouts[block.Name]
		if !known || seen[block.Name] || block.SourceOrdinal < 0 || block.SourceOrdinal <= previous || block.SourceOrdinal > 1<<20 {
			return fmt.Errorf("invalid native unit action source block order")
		}
		seen[block.Name] = true
		previous = block.SourceOrdinal
		if block.Admission == nativeActionUnavailable {
			if len(block.Floats)+len(block.Ints) != 0 {
				return fmt.Errorf("unavailable action fabricated coefficients")
			}
			continue
		}
		if block.Admission != nativeActionAdmitted {
			return fmt.Errorf("unsupported action admission state")
		}
		floats, ints := 0, 0
		for _, field := range layout {
			if field.cosmetic {
				continue
			}
			if field.integer {
				value, ok := block.Ints[field.name]
				if !ok || value.Defaulted && value.Value != 0 {
					return fmt.Errorf("missing/false native integer DB default")
				}
				ints++
			} else {
				value, ok := block.Floats[field.name]
				if !ok || math.IsNaN(value.Value) || math.IsInf(value.Value, 0) || value.Value*100 < math.MinInt32 || value.Value*100 > math.MaxInt32 || value.Defaulted && value.Value != 0 {
					return fmt.Errorf("missing/unsafe native float/default")
				}
				floats++
			}
		}
		if len(block.Floats) != floats || len(block.Ints) != ints {
			return fmt.Errorf("unknown native action execution coefficient")
		}
	}
	return nil
}
func cloneNativeActionBlock(block RuntimeNativeActionBlock) RuntimeNativeActionBlock {
	copy := block
	copy.Floats = map[string]NativeActionFloat{}
	copy.Ints = map[string]NativeActionInt{}
	for k, v := range block.Floats {
		copy.Floats[k] = v
	}
	for k, v := range block.Ints {
		copy.Ints[k] = v
	}
	return copy
}
func (profile *RuntimeNativeUnitActions) Block(name string) (*RuntimeNativeActionBlock, bool) {
	if profile == nil || ValidateRuntimeNativeUnitActions(profile, profile.UnitID) != nil {
		return nil, false
	}
	for _, block := range profile.Blocks {
		if block.Name == name {
			if block.Admission != nativeActionAdmitted {
				return nil, false
			}
			copy := cloneNativeActionBlock(block)
			return &copy, true
		}
	}
	return nil, true
}
