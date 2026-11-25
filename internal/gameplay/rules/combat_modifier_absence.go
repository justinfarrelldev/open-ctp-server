package rules

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strings"
	"unicode/utf8"
)

const CombatModifierAbsenceVersion = "ctp2-combat-modifier-absence-v1"
const maxCombatScriptBytes = 8 << 20
const maxCombatScriptFiles = 256

// The source lexer uses literal names/quoted identifiers, not macro expansion
// or escaped identifier decoding (slic.l18–23,133–148). Conservative rejection
// includes occurrences in comments/strings: it never guesses a custom handler.
var combatScriptInclude = regexp.MustCompile(`^#include[ \t]+"([A-Za-z0-9_.]+)"[ \t]*(?://.*)?$`)
var combatScriptName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.]*\.slc$`)

type CombatModifierSourceFile struct {
	Name   string `json:"name"`
	Source string `json:"source"`
}

func (p *CombatModifierSourceFile) UnmarshalJSON(raw []byte) error {
	var next CombatModifierSourceFile
	if err := decodeRequiredRuntimeObject(raw, map[string]any{"name": &next.Name, "source": &next.Source}, "combat modifier source file"); err != nil {
		return err
	}
	*p = next
	return nil
}

// RuntimeCombatModifierAbsence witnesses ONLY missing modifier names in a
// complete declared source closure. It neither interprets other SLIC nor grants
// actor/world/original-work/factory authority or general script validity.
type RuntimeCombatModifierAbsence struct {
	Version    string                     `json:"version"`
	Root       string                     `json:"root"`
	SourceHash string                     `json:"source_hash"`
	Files      []CombatModifierSourceFile `json:"files"`
}

func (p *RuntimeCombatModifierAbsence) UnmarshalJSON(raw []byte) error {
	var next RuntimeCombatModifierAbsence
	if err := decodeRequiredRuntimeObject(raw, map[string]any{"version": &next.Version, "root": &next.Root, "source_hash": &next.SourceHash, "files": &next.Files}, "combat modifier absence"); err != nil {
		return err
	}
	if err := ValidateCombatModifierAbsence(&next); err != nil {
		return err
	}
	*p = next
	return nil
}

// CompileCombatModifierAbsence checks a bounded read-only source closure. Source
// SlicModFunc captures GetSegment(name); CallMod returns its input when absent.
// Custom handlers require their real interpreter/authority, never identity here.
func CompileCombatModifierAbsence(root string, load func(string) ([]byte, error)) (*RuntimeCombatModifierAbsence, error) {
	if load == nil {
		return nil, fmt.Errorf("combat modifier source loader unavailable")
	}
	p := &RuntimeCombatModifierAbsence{Version: CombatModifierAbsenceVersion, Root: root}
	seen := map[string]uint8{}
	size := 0
	var visit func(string, int) error
	visit = func(name string, depth int) error {
		if len(name) > 255 || !combatScriptName.MatchString(name) || strings.Contains(name, "..") {
			return fmt.Errorf("unsupported combat script source name")
		}
		if depth > 64 || seen[name] == 1 {
			return fmt.Errorf("cyclic/deep combat script include")
		}
		if seen[name] == 2 {
			return nil
		}
		if len(p.Files) >= maxCombatScriptFiles {
			return fmt.Errorf("combat script file bound exceeded")
		}
		raw, err := load(name)
		if err != nil {
			return err
		}
		if len(raw) > maxCombatScriptBytes-size {
			return fmt.Errorf("combat script byte bound exceeded")
		}
		size += len(raw)
		if !utf8.Valid(raw) || strings.ContainsRune(string(raw), 0) || strings.HasPrefix(string(raw), "\ufeff") {
			return fmt.Errorf("unsupported combat script encoding")
		}
		source := string(raw)
		lower := strings.ToLower(source)
		for _, mod := range []string{"mod_unitattack", "mod_unitrangedattack", "mod_unitdefense"} {
			if strings.Contains(lower, mod) {
				return fmt.Errorf("combat modifier source contains unsupported handler name %s", mod)
			}
		}
		seen[name] = 1
		p.Files = append(p.Files, CombatModifierSourceFile{Name: name, Source: source})
		for _, line := range strings.Split(source, "\n") {
			line = strings.TrimSuffix(line, "\r")
			trimmed := strings.TrimLeft(line, " \t")
			if !strings.HasPrefix(trimmed, "#") {
				continue
			}
			if strings.HasPrefix(line, "#warnings") {
				continue
			}
			match := combatScriptInclude.FindStringSubmatch(line)
			if len(match) != 2 {
				return fmt.Errorf("unsupported combat script directive/include")
			}
			if err := visit(match[1], depth+1); err != nil {
				return err
			}
		}
		seen[name] = 2
		return nil
	}
	if err := visit(root, 0); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(struct {
		Root  string                     `json:"root"`
		Files []CombatModifierSourceFile `json:"files"`
	}{p.Root, p.Files})
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	p.SourceHash = hex.EncodeToString(sum[:])
	return p, nil
}

func ValidateCombatModifierAbsence(p *RuntimeCombatModifierAbsence) error {
	if p == nil {
		return nil
	}
	if p.Version != CombatModifierAbsenceVersion || len(p.Files) == 0 || len(p.Files) > maxCombatScriptFiles {
		return fmt.Errorf("unsupported combat modifier absence profile")
	}
	files := make(map[string]string, len(p.Files))
	size := 0
	for _, f := range p.Files {
		if _, duplicate := files[f.Name]; duplicate {
			return fmt.Errorf("duplicate combat modifier source")
		}
		size += len(f.Source)
		if size > maxCombatScriptBytes {
			return fmt.Errorf("combat script byte bound exceeded")
		}
		files[f.Name] = f.Source
	}
	expected, err := CompileCombatModifierAbsence(p.Root, func(name string) ([]byte, error) {
		source, known := files[name]
		if !known {
			return nil, fmt.Errorf("combat script include unavailable")
		}
		return []byte(source), nil
	})
	if err != nil {
		return err
	}
	if expected.SourceHash != p.SourceHash || len(expected.Files) != len(p.Files) {
		return fmt.Errorf("combat modifier source closure/hash mismatch")
	}
	for n := range p.Files {
		if expected.Files[n] != p.Files[n] {
			return fmt.Errorf("combat modifier source order/unreachable file mismatch")
		}
	}
	return nil
}

// SourceCombatModifierResult matches UnitData::GetOffense/GetDefense: a returned
// integer equal to the cast input preserves its fractional double. Guard the
// source's undefined cast/negative-stat cases instead of propagating them.
func SourceCombatModifierResult(value float64, replacement int32) (float64, error) {
	if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 || value > math.MaxInt32 || replacement < 0 {
		return 0, fmt.Errorf("invalid source combat modifier statistic")
	}
	if int32(value) == replacement {
		return value, nil
	}
	return float64(replacement), nil
}
