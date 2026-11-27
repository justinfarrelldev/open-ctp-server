package stateparts

import (
	"bytes"
	"encoding/json"
	"strings"
)

// ReadPostgresWorld owns the reconstructed document and any reusable physical
// records. Even a structurally valid legacy layout may not equal Split's layout;
// in that case the sparse writer expands the logical section as before.
func ReadPostgresWorld(rows Document) (*World, error) {
	raw, err := JoinPostgresRows(rows)
	if err != nil {
		return nil, err
	}
	m, err := readSections(raw)
	if err != nil {
		return nil, err
	}
	return &World{body: raw, sections: m, schedulerRows: indexPostgresScheduler(rows)}, nil
}

// Called only after joinRows has checked all group positions, counts, names,
// row references and the exact shell/current/history reconstruction. Skip the
// second full logical scheduler split iff no further field in a shell or flat
// slot would itself be archived by the canonical writer.
func indexPostgresScheduler(rows Document) Document {
	if !rows[Key{sourceTurnSection, ""}].Manifest {
		return nil
	}
	d := Document{}
	for k, v := range rows {
		if k.Section != sourceTurnSection {
			continue
		}
		raw := v.JSON
		switch {
		case strings.HasPrefix(k.Member, "archive-slot:"):
			var env []rawSection
			if json.Unmarshal(raw, &env) != nil || len(env) != len(passFamilies)+1 || !flatPostgresSlot(env[0]) {
				return nil
			} // The sparse comparator recognizes the writer's compact count suffix.
			b := make([]byte, 1, len(raw))
			b[0] = '['
			b = append(b, env[0]...)
			for _, n := range env[1:] {
				b = append(b, ',')
				b = append(b, n...)
			}
			v.JSON = append(b, ']')
		case strings.HasPrefix(k.Member, "slot:"):
			if !flatPostgresSlot(raw) {
				return nil
			}
			fallthrough
		default:
			v.JSON = bytes.Clone(raw)
		}
		d[k] = v
	}
	return d
}
func flatPostgresSlot(raw []byte) bool {
	for _, f := range passFamilies {
		for _, key := range []string{f.current, f.history} {
			if bytes.Contains(raw, []byte(`"`+key+`":`)) {
				a, e := splitPassArchives(raw)
				return e == nil && a == nil
			}
		}
	}
	return true
}
