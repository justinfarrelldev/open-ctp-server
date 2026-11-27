package stateparts

import (
	"encoding/json"
	"fmt"
)

// Join reconstructs a complete canonical document and rejects missing,
// duplicate or unreferenced entities. A known-empty array stays [] not null.
func Join(d Document) ([]byte, error) { return joinRows(d, json.Marshal) }

type encodeContainer func(any) ([]byte, error)

func joinRows(d Document, encode encodeContainer) ([]byte, error) {
	root := map[string]json.RawMessage{}
	used := map[Key]bool{}
	for k, v := range d {
		if k.Member != "" {
			continue
		}
		used[k] = true
		if !v.Manifest {
			root[k.Section] = v.JSON
			continue
		}
		var keys []string
		if err := json.Unmarshal(v.JSON, &keys); err != nil || keys == nil {
			return nil, fmt.Errorf("invalid manifest for %s", k.Section)
		}
		items := make([]json.RawMessage, len(keys))
		for i, m := range keys {
			ref := Key{k.Section, m}
			data, ok := d[ref]
			if !ok || used[ref] || data.Manifest || m == "" {
				return nil, fmt.Errorf("invalid member %v", ref)
			}
			used[ref] = true
			items[i] = data.JSON
		}
		var value json.RawMessage
		var err error
		if k.Section == sourceTurnSection {
			value, err = joinSchedulerSlots(keys, items, encode)
		} else {
			value, err = encode(items)
		}
		if err != nil {
			return nil, err
		}
		root[k.Section] = value
	}
	if len(used) != len(d) {
		return nil, fmt.Errorf("unreferenced state member")
	}
	return encode(root)
}
