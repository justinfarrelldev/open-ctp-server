package rules

// Constructor-owned scalar index; both strings refer to the program's already
// owned immutable names. Store the normalized key once, not per lookup.
type originalAIRecordIdentity struct {
	key string
	id  string
}

// RecordIDs returns an owned list in native database order without copying
// the per-record policy graphs. The constructor fixes this order once.
func (p *OriginalAIProgram) RecordIDs(kind string) []string {
	if p == nil || len(p.orderedIdentities[kind]) == 0 {
		return nil
	}
	rows := p.orderedIdentities[kind]
	ids := make([]string, len(rows))
	for i, row := range rows {
		ids[i] = row.id
	}
	return ids
}

// RecordIDAtOrdinal returns static identity only, never a mutable record graph
// or world/controller/callback authority. Kinds retain the Records API's exact
// schema spelling and ordinals retain source DB order.
func (p *OriginalAIProgram) RecordIDAtOrdinal(kind string, ordinal int) (string, bool) {
	if p == nil || ordinal < 0 || ordinal >= len(p.orderedIdentities[kind]) {
		return "", false
	}
	identity := p.orderedIdentities[kind][ordinal]
	record, present := p.records[kind][identity.key]
	indexed, known := p.ordinals[kind][identity.key]
	if !present || !known || indexed != ordinal || record.ID != identity.id {
		return "", false
	}
	return identity.id, true
}
