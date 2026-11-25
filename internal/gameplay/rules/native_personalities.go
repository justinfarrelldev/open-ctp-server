package rules

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
)

const NativeCivilizationPersonalitiesVersion = "ctp2-source-civilization-personalities-v1"
const NativeGenderMale = "male"
const NativeGenderFemale = "female"

// RuntimeNativePersonalities is immutable SOURCE data, not an assignment or a
// controller choice. The fresh constructor must supply actual civilization and
// explicit gender; missing old identity is never reconstructed from a name.
type RuntimeNativePersonalities struct {
	Version       string                            `json:"version"`
	CatalogHash   string                            `json:"catalog_hash"`
	SourceHash    string                            `json:"source_hash"`
	Civilizations []NativeCivilizationPersonalities `json:"civilizations"`
}
type NativeCivilizationPersonalities struct {
	SourceIndex *int   `json:"source_index,omitempty"`
	ID          string `json:"id"`
	Male        string `json:"male"`
	Female      string `json:"female"`
}

func (p *RuntimeNativePersonalities) UnmarshalJSON(raw []byte) error {
	if len(raw) > 4<<20 {
		return fmt.Errorf("native personality mappings exceed bound")
	}
	var v RuntimeNativePersonalities
	if err := decodeRequiredRuntimeObject(raw, map[string]any{"version": &v.Version, "catalog_hash": &v.CatalogHash, "source_hash": &v.SourceHash, "civilizations": &v.Civilizations}, "native personality mappings"); err != nil {
		return err
	}
	if err := ValidateNativePersonalities(&v); err != nil {
		return err
	}
	*p = v
	return nil
}
func (p *NativeCivilizationPersonalities) UnmarshalJSON(raw []byte) error {
	var v NativeCivilizationPersonalities
	if err := decodeRuntimeObject(raw, map[string]any{"id": &v.ID, "male": &v.Male, "female": &v.Female}, map[string]any{"source_index": &v.SourceIndex}, "native civilization personality"); err != nil {
		return err
	}
	*p = v
	return nil
}
func ValidateNativePersonalities(p *RuntimeNativePersonalities) error {
	if p == nil {
		return nil
	}
	if p.Version != NativeCivilizationPersonalitiesVersion || !validOriginalAIHash(p.CatalogHash) || !validOriginalAIHash(p.SourceHash) || len(p.Civilizations) == 0 || len(p.Civilizations) > 4096 {
		return fmt.Errorf("unsupported/unbound native personality mappings")
	}
	previous := ""
	indices := map[int]bool{}
	for _, c := range p.Civilizations {
		if c.SourceIndex != nil {
			index := *c.SourceIndex
			if index < 0 || index >= len(p.Civilizations) || indices[index] {
				return fmt.Errorf("invalid/duplicate native civilization source ordinal")
			}
			indices[index] = true
		}
		if !validAIName(c.ID) || !validAIName(c.Male) || !validAIName(c.Female) || c.ID <= previous {
			return fmt.Errorf("invalid/duplicate/unordered native civilization personality")
		}
		previous = c.ID
	}
	return nil
}

// ValidateProgram closes the imported names against the ACTUAL immutable
// admitted catalog, not merely a caller's string naming an expected catalog.
func (p *RuntimeNativePersonalities) ValidateProgram(program *OriginalAIProgram) error {
	if p == nil || program == nil {
		return fmt.Errorf("native personality catalog unavailable")
	}
	if err := ValidateNativePersonalities(p); err != nil {
		return err
	}
	if p.CatalogHash != program.ContentHash() {
		return fmt.Errorf("native personality catalog mismatch")
	}
	for _, c := range p.Civilizations {
		for _, id := range []string{c.Male, c.Female} {
			record, ok := program.Record("Personality", id)
			if !ok || record.Record.ID != id {
				return fmt.Errorf("native civilization %s references missing personality %s", c.ID, id)
			}
		}
	}
	return nil
}

func (p *RuntimeNativePersonalities) Personality(civilization, gender string) (string, bool) {
	if p == nil || gender != NativeGenderMale && gender != NativeGenderFemale {
		return "", false
	}
	n := sort.Search(len(p.Civilizations), func(n int) bool { return p.Civilizations[n].ID >= civilization })
	if n == len(p.Civilizations) || p.Civilizations[n].ID != civilization {
		return "", false
	}
	if gender == NativeGenderMale {
		return p.Civilizations[n].Male, true
	}
	return p.Civilizations[n].Female, true
}

// ImportNativeCivilizationPersonalities reads the actual legacy civilization
// field spellings consumed by Diplomat::Initialize. Other civilization fields
// remain the responsibility of their existing importer. No default activation,
// ordinal0 fallback, gender guessing or source-asset mutation occurs here.
func ImportNativeCivilizationPersonalities(raw []byte, program *OriginalAIProgram) (*RuntimeNativePersonalities, error) {
	if program == nil || len(raw) == 0 || len(raw) > 4<<20 {
		return nil, fmt.Errorf("native personality source/catalog unavailable or unbounded")
	}
	records, err := ParseRetailRawRecords("civilisation.txt", raw, RetailCatalog{Kind: "civilization", Prefixes: []string{""}})
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	p := &RuntimeNativePersonalities{Version: NativeCivilizationPersonalitiesVersion, CatalogHash: program.ContentHash(), SourceHash: hex.EncodeToString(sum[:]), Civilizations: []NativeCivilizationPersonalities{}}
	for index, record := range records {
		sourceIndex := index
		c := NativeCivilizationPersonalities{ID: record.ID, SourceIndex: &sourceIndex}
		counts := map[string]int{}
		for _, field := range record.Fields {
			if field.Key != "CIV_PERSONALITY_MALE" && field.Key != "CIV_PERSONALITY_FEMALE" {
				continue
			}
			counts[field.Key]++
			if len(field.Values) != 1 || len(field.Fields) != 0 || counts[field.Key] != 1 {
				return nil, fmt.Errorf("invalid/duplicate civilization personality field")
			}
			if field.Key == "CIV_PERSONALITY_MALE" {
				c.Male = field.Values[0]
			} else {
				c.Female = field.Values[0]
			}
		}
		if counts["CIV_PERSONALITY_MALE"] != 1 || counts["CIV_PERSONALITY_FEMALE"] != 1 {
			return nil, fmt.Errorf("civilization %s lacks explicit male/female personalities", record.ID)
		}
		p.Civilizations = append(p.Civilizations, c)
	}
	sort.Slice(p.Civilizations, func(i, j int) bool { return p.Civilizations[i].ID < p.Civilizations[j].ID })
	if err := p.ValidateProgram(program); err != nil {
		return nil, err
	}
	return p, nil
}
