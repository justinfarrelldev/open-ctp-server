package rules

import (
	"fmt"
	"sort"
	"strings"
)

// OriginalAIProgram is an immutable, indexed static policy catalog. Construction
// verifies and owns the complete graph once; composition never rereads files,
// recompiles schemas or consults world/player state. It is not the AI driver.
type OriginalAIProgram struct {
	initialBases      map[string]string // successful constructor policy by native personality spelling
	compositionDomain *compositionDomain
	hash              string
	schemas           map[string]aiRecordSchema
	records           map[string]map[string]RetailRawRecord
	ordinals          map[string]map[string]int
	orderedIdentities map[string][]originalAIRecordIdentity
}

func NewOriginalAIProgram(catalog OriginalAICatalog) (*OriginalAIProgram, error) {
	raw, hash, err := CanonicalOriginalAI(catalog)
	if err != nil {
		return nil, err
	}
	owned, err := DecodeOriginalAI(raw, hash)
	if err != nil {
		return nil, err
	}
	schemas, _, err := originalAISchemas()
	if err != nil {
		return nil, err
	}
	program := &OriginalAIProgram{
		hash: hash, schemas: schemas, compositionDomain: new(compositionDomain),
		records:           make(map[string]map[string]RetailRawRecord),
		ordinals:          make(map[string]map[string]int),
		orderedIdentities: make(map[string][]originalAIRecordIdentity),
	}
	for _, file := range owned.Files {
		for _, record := range file.Records {
			if program.records[record.Kind] == nil {
				program.records[record.Kind] = make(map[string]RetailRawRecord)
				program.ordinals[record.Kind] = make(map[string]int)
			}
			key := strings.ToLower(record.ID)
			program.ordinals[record.Kind][key] = len(program.records[record.Kind])
			program.records[record.Kind][key] = record
			program.orderedIdentities[record.Kind] = append(program.orderedIdentities[record.Kind], originalAIRecordIdentity{key: key, id: record.ID})
		}
	}
	// Only now is the Strategy inheritance table complete. Missing constructor
	// policies are legal in partial catalogs: report the usual error on read.
	program.initialBases = make(map[string]string, len(program.records["Personality"]))
	for _, id := range program.orderedIdentities["Personality"] {
		if policy, err := program.compileInitialStrategicPolicy(id.id); err == nil {
			program.initialBases[id.id] = policy.Base
		}
	}
	return program, nil
}

// OriginalAIIndexedRecord owns a raw schema record and its native per-kind DB
// ordinal. In particular personality0 is the source barbarian policy, not an
// invented spelling-based test. IDs are case-insensitive; kinds are schema names.
type OriginalAIIndexedRecord struct {
	Ordinal int
	Record  RetailRawRecord
}

// recordIdentity reads only owned immutable identity metadata. It preserves the
// same record AND ordinal-presence guards as Record without copying fields that
// an identity-only caller never reads. No mutable catalog graph escapes.
func (p *OriginalAIProgram) recordIdentity(kind, id string) (string, bool) {
	if p == nil {
		return "", false
	}
	key := strings.ToLower(id)
	record, known := p.records[kind][key]
	if !known {
		return "", false
	}
	if _, indexed := p.ordinals[kind][key]; !indexed {
		return "", false
	}
	return record.ID, true
}

func (p *OriginalAIProgram) Record(kind, id string) (OriginalAIIndexedRecord, bool) {
	v, ok := p.RecordView(kind, id)
	if !ok {
		return OriginalAIIndexedRecord{}, false
	}
	record := v.record
	record.Fields = cloneRetailFields(record.Fields)
	return OriginalAIIndexedRecord{Ordinal: v.Ordinal, Record: record}, true
}

// OriginalAIRecordView exposes static identity and selected owned values without
// giving callers writable access to the program's field graph.
type OriginalAIRecordView struct {
	ID      string
	Ordinal int
	record  RetailRawRecord
}

func (v OriginalAIRecordView) Values(key string) []string { return v.record.Values(key) }
func (p *OriginalAIProgram) RecordView(kind, id string) (OriginalAIRecordView, bool) {
	if p == nil {
		return OriginalAIRecordView{}, false
	}
	key := strings.ToLower(id)
	record, known := p.records[kind][key]
	if !known {
		return OriginalAIRecordView{}, false
	}
	ordinal, indexed := p.ordinals[kind][key]
	if !indexed {
		return OriginalAIRecordView{}, false
	}
	return OriginalAIRecordView{ID: record.ID, Ordinal: ordinal, record: record}, true
}

// Records returns independently owned records in native per-kind database
// order. A missing kind/program is absent, not an invented ordinal0 record.
func (p *OriginalAIProgram) Records(kind string) []OriginalAIIndexedRecord {
	if p == nil || len(p.records[kind]) == 0 {
		return nil
	}
	result := make([]OriginalAIIndexedRecord, 0, len(p.records[kind]))
	for id, record := range p.records[kind] {
		record.Fields = cloneRetailFields(record.Fields)
		result = append(result, OriginalAIIndexedRecord{Ordinal: p.ordinals[kind][id], Record: record})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Ordinal < result[j].Ordinal })
	return result
}
func (p *OriginalAIProgram) ContentHash() string {
	if p == nil {
		return ""
	}
	return p.hash
}

// OriginalAIEffectiveRecord preserves both values and the base optional masks.
// Generated Strategy/Diplomacy Merge updates values but does not OR masks into
// the destination. Absent getters return an explicit false, never an undefined
// out-parameter. All array/struct returns are defensive copies.
type OriginalAIEffectiveRecord struct {
	catalogHash string
	kind        string
	schema      []aiSchemaField
	values      map[string][]RetailRawField
	present     map[string]bool
}

// CatalogHash retains composition provenance without changing pinned catalog or
// runtime bytes. A derived strategy must never borrow another program's pin.
func (r *OriginalAIEffectiveRecord) CatalogHash() string {
	if r == nil {
		return ""
	}
	return r.catalogHash
}

// Strategy follows Diplomat::SetStrategy then ordered MergeStrategy calls. The
// overlay order is caller-owned strategic state; it is never silently sorted.
func (p *OriginalAIProgram) Strategy(base string, overlays []string) (*OriginalAIEffectiveRecord, error) {
	result, err := p.resolve("Strategy", base)
	if err != nil {
		return nil, err
	}
	for _, id := range overlays {
		chain, err := p.chain("Strategy", id)
		if err != nil {
			return nil, err
		}
		for i := len(chain) - 1; i >= 0; i-- {
			result.merge(chain[i])
		}
	}
	return result, nil
}

// Diplomacy follows Diplomat::ChangeDiplomacy's root-copy/child-merge sequence.
func (p *OriginalAIProgram) Diplomacy(id string) (*OriginalAIEffectiveRecord, error) {
	return p.resolve("Diplomacy", id)
}

func (p *OriginalAIProgram) chain(kind, id string) ([]RetailRawRecord, error) {
	if p == nil {
		return nil, fmt.Errorf("original AI program is unavailable")
	}
	var chain []RetailRawRecord
	// Catalog validation forbids cycles. Retain a local guard so this operation
	// remains bounded even if future construction changes introduce a regression.
	seen := make(map[string]bool)
	for id != "" {
		key := strings.ToLower(id)
		record, ok := p.records[kind][key]
		if !ok || seen[key] {
			return nil, fmt.Errorf("invalid %s strategy/inheritance reference %q", kind, id)
		}
		seen[key] = true
		chain = append(chain, record)
		id = record.FirstValue("Inherit")
	}
	if len(chain) == 0 {
		return nil, fmt.Errorf("empty original AI %s reference", kind)
	}
	return chain, nil
}
func (p *OriginalAIProgram) resolve(kind, id string) (*OriginalAIEffectiveRecord, error) {
	chain, err := p.chain(kind, id)
	if err != nil {
		return nil, err
	}
	result := &OriginalAIEffectiveRecord{catalogHash: p.hash, kind: kind, schema: p.schemas[kind].Fields, values: make(map[string][]RetailRawField), present: make(map[string]bool)}
	for _, field := range chain[len(chain)-1].Fields {
		result.values[field.Key] = append(result.values[field.Key], cloneRetailFields([]RetailRawField{field})[0])
		result.present[field.Key] = true
	}
	for i := len(chain) - 2; i >= 0; i-- {
		result.merge(chain[i])
	}
	return result, nil
}

func (r *OriginalAIEffectiveRecord) merge(source RetailRawRecord) {
	incoming := make(map[string][]RetailRawField)
	for _, field := range source.Fields {
		incoming[field.Key] = append(incoming[field.Key], field)
	}
	keyed := map[string]string{"GoalElement": "Goal", "BuildListSequenceElement": "BuildListSequence", "ProposalElement": "Proposal"}
	for _, definition := range r.schema {
		fields := incoming[definition.Name]
		if len(fields) == 0 {
			continue
		}
		current := r.values[definition.Name]
		switch {
		case definition.Name == "Government":
			// Retail grows for a longer incoming list, otherwise replaces a prefix and
			// retains the old tail. Go slices avoid the source delete/new[] mismatch.
			if len(fields) > len(current) {
				r.values[definition.Name] = cloneRetailFields(fields)
			} else {
				for i := range fields {
					current[i] = cloneRetailFields(fields[i : i+1])[0]
				}
			}
		case definition.Name == "Inherit":
			for i := 0; i < len(current) && i < len(fields); i++ {
				current[i] = cloneRetailFields(fields[i : i+1])[0]
			}
		case keyed[definition.Name] != "":
			key := keyed[definition.Name]
			for i := range current {
				for _, field := range fields {
					if strings.EqualFold(current[i].FirstValue(key), field.FirstValue(key)) {
						current[i] = cloneRetailFields([]RetailRawField{field})[0]
					}
				}
			}
		case definition.Repeated:
			// PopAssignmentElement and SliderElement equality return false in the
			// supplied generated headers. No match means no replacement or append.
		case definition.Optional || definition.Type == "bits":
			r.values[definition.Name] = cloneRetailFields(fields)
			// Non-Bit improvement-list records are not copied by generated Merge.
		}
	}
}

func (r *OriginalAIEffectiveRecord) definition(key string) (aiSchemaField, bool) {
	if r == nil {
		return aiSchemaField{}, false
	}
	return findAIField(r.schema, key)
}
func (r *OriginalAIEffectiveRecord) available(definition aiSchemaField) bool {
	return !definition.Optional || r.present[definition.Name]
}

// Scalar models a source accessor, including optional presence. Required
// numeric constructor defaults are zero; unresolved reference defaults are absent.
func (r *OriginalAIEffectiveRecord) Scalar(key string) (string, bool) {
	definition, ok := r.definition(key)
	if !ok || definition.Repeated || definition.Type == "struct" || definition.Type == "bits" || definition.Type == "flag" || !r.available(definition) {
		return "", false
	}
	if fields := r.values[definition.Name]; len(fields) > 0 && len(fields[0].Values) > 0 {
		return fields[0].Values[0], true
	}
	if definition.Type == "int" || definition.Type == "float" {
		return "0", true
	}
	return "", false
}
func (r *OriginalAIEffectiveRecord) Values(key string) []string {
	definition, ok := r.definition(key)
	if !ok || !r.available(definition) {
		return nil
	}
	var values []string
	for _, field := range r.values[definition.Name] {
		values = append(values, field.Values...)
	}
	return values
}
func (r *OriginalAIEffectiveRecord) Elements(key string) []RetailRawField {
	definition, ok := r.definition(key)
	if !ok || !definition.Repeated || definition.Type != "struct" {
		return nil
	}
	fields := cloneRetailFields(r.values[definition.Name])
	for i := range fields {
		fields[i].Fields = originalAIConstructorFields(fields[i].Fields, definition.Fields)
	}
	return fields
}

// OriginalAIBlockValues reads immutable scalar strings without exposing the
// mutable child slices. FirstValue mirrors Block(key).FirstValue(name),
// including numeric defaults appended by the original constructor.
type OriginalAIBlockValues struct {
	field  RetailRawField
	schema []aiSchemaField
}

func (b OriginalAIBlockValues) FirstValue(key string) string {
	present := false
	for _, f := range b.field.Fields {
		if f.Key == key {
			present = true
			if len(f.Values) > 0 {
				return f.Values[0]
			}
		}
	}
	if !present {
		for _, d := range b.schema {
			if d.Name == key && constructorNumericZero(d) {
				return "0"
			}
		}
	}
	return ""
}

func constructorNumericZero(d aiSchemaField) bool {
	return !d.Optional && !d.Repeated && (d.Type == "int" || d.Type == "float")
}

func (r *OriginalAIEffectiveRecord) BlockValues(key string) (OriginalAIBlockValues, bool) {
	definition, ok := r.definition(key)
	if !ok || definition.Repeated || definition.Type != "struct" || !r.available(definition) {
		return OriginalAIBlockValues{}, false
	}
	fields := r.values[definition.Name]
	if len(fields) == 0 {
		return OriginalAIBlockValues{}, false
	}
	return OriginalAIBlockValues{fields[0], definition.Fields}, true
}

func (r *OriginalAIEffectiveRecord) Block(key string) (RetailRawField, bool) {
	b, ok := r.BlockValues(key)
	if !ok {
		return RetailRawField{}, false
	}
	result := cloneRetailFields([]RetailRawField{b.field})[0]
	result.Fields = originalAIConstructorFields(result.Fields, b.schema)
	return result, true
}
func originalAIConstructorFields(fields []RetailRawField, schema []aiSchemaField) []RetailRawField {
	present := make(map[string]bool)
	for _, field := range fields {
		present[field.Key] = true
	}
	for _, definition := range schema {
		if !present[definition.Name] && constructorNumericZero(definition) {
			fields = append(fields, RetailRawField{Key: definition.Name, Values: []string{"0"}})
		}
	}
	return fields
}

func (r *OriginalAIEffectiveRecord) Goals() ([]OriginalAIGoalElement, error) {
	if r == nil || r.kind != "Strategy" {
		return nil, fmt.Errorf("effective record is not a strategy")
	}
	definition, ok := r.definition("GoalElement")
	if !ok || !definition.Repeated || definition.Type != "struct" {
		return nil, nil
	}
	// The typed reader owns its result and supplies the same constructor
	// zeroes as Elements. No caller needs the intermediate owned raw tree.
	return originalAIStrategyGoals(r.values[definition.Name])
}
func (r *OriginalAIEffectiveRecord) GoalByID(id string) (OriginalAIGoalElement, error) {
	goals, err := r.Goals()
	if err != nil {
		return OriginalAIGoalElement{}, err
	}
	for _, goal := range goals {
		if strings.EqualFold(goal.GoalID, id) {
			return goal, nil
		}
	}
	return OriginalAIGoalElement{}, fmt.Errorf("strategy has no original goal %q", id)
}
