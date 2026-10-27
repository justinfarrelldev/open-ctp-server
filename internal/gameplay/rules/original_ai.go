package rules

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

const OriginalAISchemaVersion = "ctp2-2003-ai-schema-v1"
const originalAIFileLimit = 4 << 20
const originalAICatalogLimit = 64 << 20

// OriginalAIInput is explicit caller-owned static data. References are record
// names from the corresponding game catalogs, never world/player observations.
// Successful compilation proves schema/reference compatibility, NOT authenticity
// of vanilla strategy values. Original source excluded the retail data files.
type OriginalAIInput struct {
	Files      map[string][]byte
	References []OriginalAIReference
}
type OriginalAIReference struct {
	Kind string   `json:"kind"`
	IDs  []string `json:"ids"`
}
type OriginalAIFile struct {
	Name    string            `json:"name"`
	SHA256  string            `json:"sha256"`
	Records []RetailRawRecord `json:"records"`
}
type OriginalAICatalog struct {
	SchemaVersion string                `json:"schema_version"`
	SchemaSHA256  string                `json:"schema_sha256"`
	References    []OriginalAIReference `json:"references"`
	Files         []OriginalAIFile      `json:"files"`
}

type aiSourceFile struct{ name, kind string }

var originalAISources = []aiSourceFile{
	{"UnitBuildLists.txt", "UnitBuildList"}, {"BuildingBuildLists.txt", "BuildingBuildList"},
	{"WonderBuildLists.txt", "WonderBuildList"}, {"AdvanceLists.txt", "AdvanceList"},
	{"ImprovementLists.txt", "ImprovementList"}, {"BuildListSequences.txt", "BuildListSequence"},
	{"Goals.txt", "Goal"}, {"strategies.txt", "Strategy"}, {"personalities.txt", "Personality"},
	{"diplomacyproposal.txt", "DiplomacyProposal"}, {"diplomacythreat.txt", "DiplomacyThreat"}, {"diplomacy.txt", "Diplomacy"},
}

func OriginalAIFilenames() []string {
	names := make([]string, len(originalAISources))
	for i, file := range originalAISources {
		names[i] = file.name
	}
	return names
}

func CompileOriginalAI(input OriginalAIInput) (OriginalAICatalog, error) {
	schemas, hash, err := originalAISchemas()
	if err != nil {
		return OriginalAICatalog{}, err
	}
	names := make(map[string]bool, len(originalAISources))
	for _, file := range originalAISources {
		names[file.name] = true
	}
	unknown := []string{}
	for name := range input.Files {
		if !names[name] {
			unknown = append(unknown, name)
		}
	}
	sort.Strings(unknown)
	if len(unknown) > 0 {
		return OriginalAICatalog{}, fmt.Errorf("unsupported original AI input file %q", unknown[0])
	}
	refs, err := normalizeOriginalAIReferences(input.References)
	if err != nil {
		return OriginalAICatalog{}, err
	}
	catalog := OriginalAICatalog{SchemaVersion: OriginalAISchemaVersion, SchemaSHA256: hash, References: refs}
	for _, file := range originalAISources {
		data, exists := input.Files[file.name]
		if !exists {
			return OriginalAICatalog{}, fmt.Errorf("missing original AI file %s", file.name)
		}
		tokens, err := lexOriginalAI(file.name, data)
		if err != nil {
			return OriginalAICatalog{}, err
		}
		p := aiTokenParser{file: file.name, tokens: tokens}
		count, err := p.recordCount()
		if err != nil {
			return OriginalAICatalog{}, err
		}
		sum := sha256.Sum256(data)
		parsed := OriginalAIFile{Name: file.name, SHA256: hex.EncodeToString(sum[:])}
		for !p.done() {
			id, err := p.identifier()
			if err != nil {
				return OriginalAICatalog{}, err
			}
			if err = p.expect("{"); err != nil {
				return OriginalAICatalog{}, err
			}
			fields, err := p.dataFields(schemas[file.kind].Fields)
			if err != nil {
				return OriginalAICatalog{}, err
			}
			parsed.Records = append(parsed.Records, RetailRawRecord{Kind: file.kind, ID: id, Fields: fields})
		}
		if count >= 0 && count != len(parsed.Records) {
			return OriginalAICatalog{}, fmt.Errorf("%s: declared record count %d differs from %d", file.name, count, len(parsed.Records))
		}
		catalog.Files = append(catalog.Files, parsed)
	}
	if err := validateOriginalAI(catalog); err != nil {
		return OriginalAICatalog{}, err
	}
	return catalog, nil
}

// LoadOriginalAI reads only the explicitly selected files, with bounded reads.
// It never falls back to another installation or writes to caller-owned assets.
func LoadOriginalAI(directory string, references []OriginalAIReference) (OriginalAICatalog, error) {
	if strings.TrimSpace(directory) == "" {
		return OriginalAICatalog{}, fmt.Errorf("original AI directory must be explicit")
	}
	files := make(map[string][]byte, len(originalAISources))
	for _, file := range originalAISources {
		data, err := readOriginalAIFile(filepath.Join(directory, file.name))
		if err != nil {
			return OriginalAICatalog{}, err
		}
		files[file.name] = data
	}
	return CompileOriginalAI(OriginalAIInput{Files: files, References: references})
}

func (p *aiTokenParser) dataFields(schema []aiSchemaField) ([]RetailRawField, error) {
	var fields []RetailRawField
	counts := make(map[string]int)
	for !p.done() && p.peek() != "}" {
		key, err := p.identifier()
		if err != nil {
			return nil, err
		}
		definition, exists := findAIField(schema, key)
		if !exists {
			return nil, p.errorf("unsupported original AI field %q", key)
		}
		counts[definition.Name]++
		if err := checkAIFieldMultiplicity(definition, counts[definition.Name]); err != nil {
			return nil, p.errorf("%s", err)
		}
		field := RetailRawField{Key: definition.Name}
		switch definition.Type {
		case "flag":
		case "struct":
			if err := p.expect("{"); err != nil {
				return nil, err
			}
			field.Fields, err = p.dataFields(definition.Fields)
			if err != nil {
				return nil, err
			}
		default:
			if definition.Type == "bits" {
				if err := p.expect(":"); err != nil {
					return nil, err
				}
			}
			if p.done() {
				return nil, p.errorf("missing %s assignment", definition.Name)
			}
			token := p.take()
			quoted := definition.Type == "string" || definition.Type == "file"
			if quoted != token.quoted {
				return nil, p.errorf("%s has incorrect quoted/unquoted value", definition.Name)
			}
			if (definition.Type == "int" || definition.Type == "float") && !validOriginalAINumber(token.value, definition.Type == "float") {
				return nil, p.errorf("%s requires original numeric token syntax", definition.Name)
			}
			value, err := normalizeAIScalar(definition, token.value)
			if err != nil {
				return nil, p.errorf("%s", err)
			}
			field.Values = []string{value}
		}
		fields = append(fields, field)
	}
	if err := p.expect("}"); err != nil {
		return nil, err
	}
	return fields, nil
}
func checkAIFieldMultiplicity(field aiSchemaField, count int) error {
	if field.Type == "bits" {
		return nil
	}
	if !field.Repeated && count > 1 || field.MaxCount > 0 && count > field.MaxCount {
		return fmt.Errorf("duplicate field %s exceeds original cardinality", field.Name)
	}
	return nil
}

func normalizeOriginalAIReferences(input []OriginalAIReference) ([]OriginalAIReference, error) {
	allowed := []string{"Advance", "Building", "Government", "Order", "TerrainImprovement", "Unit", "Wonder"}
	refs := make([]OriginalAIReference, 0, len(input))
	kinds := make(map[string]bool)
	for _, ref := range input {
		kind := ""
		for _, known := range allowed {
			if strings.EqualFold(known, ref.Kind) {
				kind = known
				break
			}
		}
		if kind == "" || kinds[kind] {
			return nil, fmt.Errorf("unsupported or duplicate original AI external reference kind %q", ref.Kind)
		}
		kinds[kind] = true
		ids := make(map[string]bool)
		owned := OriginalAIReference{Kind: kind, IDs: append([]string(nil), ref.IDs...)}
		for _, id := range owned.IDs {
			key := strings.ToLower(id)
			if !validAIName(id) || ids[key] {
				return nil, fmt.Errorf("invalid/duplicate %s reference %q", kind, id)
			}
			ids[key] = true
		}
		refs = append(refs, owned)
	}
	sort.Slice(refs, func(i, j int) bool { return refs[i].Kind < refs[j].Kind })
	return refs, nil
}

// CanonicalOriginalAI validates the closed catalog before assigning an identity.
// Source hashes commit to supplied bytes; they are not signatures of retail data.
func CanonicalOriginalAI(catalog OriginalAICatalog) ([]byte, string, error) {
	if err := validateOriginalAI(catalog); err != nil {
		return nil, "", err
	}
	data, err := json.Marshal(catalog)
	if err != nil {
		return nil, "", err
	}
	if len(data) > originalAICatalogLimit {
		return nil, "", fmt.Errorf("original AI catalog exceeds canonical size limit")
	}
	hash := sha256.Sum256(data)
	return data, hex.EncodeToString(hash[:]), nil
}
func DecodeOriginalAI(data []byte, hash string) (OriginalAICatalog, error) {
	if len(data) > originalAICatalogLimit {
		return OriginalAICatalog{}, fmt.Errorf("original AI catalog exceeds canonical size limit")
	}
	sum := sha256.Sum256(data)
	if !validOriginalAIHash(hash) || hex.EncodeToString(sum[:]) != hash {
		return OriginalAICatalog{}, fmt.Errorf("original AI catalog hash mismatch")
	}
	var catalog OriginalAICatalog
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&catalog); err != nil {
		return OriginalAICatalog{}, fmt.Errorf("original AI catalog JSON: %w", err)
	}
	canonical, _, err := CanonicalOriginalAI(catalog)
	if err != nil {
		return OriginalAICatalog{}, err
	}
	if !bytes.Equal(canonical, data) {
		return OriginalAICatalog{}, fmt.Errorf("original AI catalog bytes are not canonical")
	}
	return catalog, nil
}
func validOriginalAIHash(hash string) bool {
	if len(hash) != 64 || strings.ToLower(hash) != hash {
		return false
	}
	_, err := hex.DecodeString(hash)
	return err == nil
}

func validateOriginalAI(catalog OriginalAICatalog) error {
	schemas, schemaHash, err := originalAISchemas()
	if err != nil {
		return err
	}
	if catalog.SchemaVersion != OriginalAISchemaVersion || catalog.SchemaSHA256 != schemaHash {
		return fmt.Errorf("unsupported original AI schema version or digest")
	}
	if len(catalog.Files) != len(originalAISources) {
		return fmt.Errorf("original AI catalog requires all %d files", len(originalAISources))
	}
	normalized, err := normalizeOriginalAIReferences(catalog.References)
	if err != nil {
		return err
	}
	refs := make(map[string]map[string]bool)
	for i, ref := range normalized {
		if ref.Kind != catalog.References[i].Kind {
			return fmt.Errorf("original AI reference kinds are not in canonical order")
		}
		refs[ref.Kind] = make(map[string]bool)
		for _, id := range ref.IDs {
			refs[ref.Kind][strings.ToLower(id)] = true
		}
	}
	records := make(map[string]map[string]RetailRawRecord)
	for i, file := range catalog.Files {
		spec := originalAISources[i]
		if file.Name != spec.name || !validOriginalAIHash(file.SHA256) || len(file.Records) == 0 {
			return fmt.Errorf("invalid original AI source file %q", file.Name)
		}
		refs[spec.kind] = make(map[string]bool)
		records[spec.kind] = make(map[string]RetailRawRecord)
		for _, record := range file.Records {
			key := strings.ToLower(record.ID)
			if record.Kind != spec.kind || !validAIName(record.ID) || refs[spec.kind][key] {
				return fmt.Errorf("invalid/duplicate %s record %q", spec.kind, record.ID)
			}
			refs[spec.kind][key] = true
			records[spec.kind][key] = record
		}
	}
	for i, file := range catalog.Files {
		for _, record := range file.Records {
			if err := validateOriginalAIFields(record.Fields, schemas[originalAISources[i].kind].Fields, refs); err != nil {
				return fmt.Errorf("%s/%s: %w", file.Name, record.ID, err)
			}
		}
	}
	// Other record references may be reciprocal by design. Only Inherit is a
	// dependency graph; cycles would cause invalid/recursive policy composition.
	for _, kind := range []string{"Strategy", "Diplomacy"} {
		if err := validateOriginalAIInheritance(kind, records[kind]); err != nil {
			return err
		}
	}
	return nil
}
func validateOriginalAIFields(fields []RetailRawField, schema []aiSchemaField, refs map[string]map[string]bool) error {
	counts := make(map[string]int)
	for _, field := range fields {
		definition, exists := findAIField(schema, field.Key)
		if !exists || definition.Name != field.Key {
			return fmt.Errorf("unsupported/noncanonical original field %q", field.Key)
		}
		counts[field.Key]++
		if err := checkAIFieldMultiplicity(definition, counts[field.Key]); err != nil {
			return err
		}
		switch definition.Type {
		case "flag":
			if len(field.Values) != 0 || len(field.Fields) != 0 {
				return fmt.Errorf("%s must be a valueless flag", field.Key)
			}
		case "struct":
			if len(field.Values) != 0 {
				return fmt.Errorf("%s must be a struct", field.Key)
			}
			if err := validateOriginalAIFields(field.Fields, definition.Fields, refs); err != nil {
				return err
			}
		default:
			if len(field.Values) != 1 || len(field.Fields) != 0 {
				return fmt.Errorf("%s requires one scalar value", field.Key)
			}
			normalized, err := normalizeAIScalar(definition, field.Values[0])
			if err != nil {
				return err
			}
			if normalized != field.Values[0] {
				return fmt.Errorf("%s scalar is not canonical", field.Key)
			}
			if definition.Type == "record" && !refs[definition.Reference][strings.ToLower(field.Values[0])] {
				return fmt.Errorf("%s references missing %s %q", field.Key, definition.Reference, field.Values[0])
			}
		}
	}
	return nil
}
func validateOriginalAIInheritance(kind string, records map[string]RetailRawRecord) error {
	// Iterative three-state traversal avoids a stack overflow on a hostile chain.
	states := make(map[string]uint8)
	ids := make([]string, 0, len(records))
	for id := range records {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		var path []string
		for current := id; current != "" && states[current] != 2; {
			if states[current] == 1 {
				return fmt.Errorf("%s inheritance cycle at %q", kind, current)
			}
			states[current] = 1
			path = append(path, current)
			current = strings.ToLower(records[current].FirstValue("Inherit"))
		}
		for _, key := range path {
			states[key] = 2
		}
	}
	return nil
}

// Record returns a defensive copy while retaining database source order in Files.
func (c OriginalAICatalog) Record(kind, id string) (RetailRawRecord, bool) {
	for _, file := range c.Files {
		for _, record := range file.Records {
			if strings.EqualFold(record.Kind, kind) && strings.EqualFold(record.ID, id) {
				record.Fields = cloneRetailFields(record.Fields)
				return record, true
			}
		}
	}
	return RetailRawRecord{}, false
}
