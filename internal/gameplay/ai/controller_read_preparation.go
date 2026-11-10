package ai

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sync"
)

// Pure parsing/checksum preparation, NOT actor, work-CAS, source, domain graph or
// replay approval. Root/envelope entries share one FIFO budget; caller outputs
// are always detached. No private keys/bytes are logged or exposed diagnostically.
var controllerReads = newControllerReadPreparation(4, 8<<20)

const controllerRootRead byte = 1
const controllerEnvelopeRead byte = 2
const maxPreparedControllerRootKeys = 512

type controllerReadKey struct {
	kind byte
	raw  string
}
type controllerPreparedRead struct {
	root  map[string]json.RawMessage
	data  []byte
	bytes int
}
type controllerReadPreparation struct {
	mu                          sync.RWMutex
	entries                     map[controllerReadKey]controllerPreparedRead
	order                       []controllerReadKey
	bytes, maxEntries, maxBytes int
}

func newControllerReadPreparation(entries, bytes int) *controllerReadPreparation {
	return &controllerReadPreparation{entries: make(map[controllerReadKey]controllerPreparedRead), maxEntries: entries, maxBytes: bytes}
}
func (c *controllerReadPreparation) get(kind byte, raw []byte) (controllerPreparedRead, bool) {
	if c.maxEntries < 1 || len(raw) > c.maxBytes {
		return controllerPreparedRead{}, false
	}
	c.mu.RLock()
	value, found := c.entries[controllerReadKey{kind: kind, raw: string(raw)}]
	c.mu.RUnlock()
	return value, found
}
func copyControllerReadRoot(root map[string]json.RawMessage) map[string]json.RawMessage {
	if root == nil {
		return nil
	}
	owned := make(map[string]json.RawMessage, len(root))
	for key, value := range root {
		owned[key] = append(json.RawMessage(nil), value...)
	}
	return owned
}
func (c *controllerReadPreparation) put(kind byte, raw []byte, root map[string]json.RawMessage, data []byte) {
	if c.maxEntries < 1 || len(root) > maxPreparedControllerRootKeys {
		return
	}
	cost := len(raw) + len(data)
	for key, value := range root {
		cost += len(key) + len(value)
	}
	if cost > c.maxBytes {
		return
	}
	// Both stored input and decoded payload are owned before publication. Keeping
	// root-key count bounded also bounds map metadata; oversized input stays legal.
	key := controllerReadKey{kind: kind, raw: string(raw)}
	value := controllerPreparedRead{root: copyControllerReadRoot(root), data: append([]byte(nil), data...), bytes: cost}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, found := c.entries[key]; found {
		return
	}
	for len(c.entries) >= c.maxEntries || c.bytes+cost > c.maxBytes {
		oldest := c.order[0]
		c.bytes -= c.entries[oldest].bytes
		delete(c.entries, oldest)
		c.order[0] = controllerReadKey{}
		c.order = c.order[1:]
	}
	c.entries[key] = value
	c.order = append(c.order, key)
	c.bytes += cost
}

func preparedControllerRoot(raw []byte) (map[string]json.RawMessage, error) {
	return controllerReads.root(raw)
}
func (c *controllerReadPreparation) root(raw []byte) (map[string]json.RawMessage, error) {
	if value, found := c.get(controllerRootRead, raw); found {
		return copyControllerReadRoot(value.root), nil
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, err
	}
	c.put(controllerRootRead, raw, root, nil)
	return root, nil
}
func preparedControllerEnvelopeData(raw []byte, maxBytes int) ([]byte, error) {
	return controllerReads.envelope(raw, maxBytes)
}
func (c *controllerReadPreparation) envelope(raw []byte, maxBytes int) ([]byte, error) {
	if value, found := c.get(controllerEnvelopeRead, raw); found {
		// The current caller's bound is never an admission cached by another caller.
		if len(value.data) == 0 || len(value.data) > maxBytes {
			return nil, fmt.Errorf("invalid controller component bytes/digest")
		}
		return append([]byte(nil), value.data...), nil
	}
	envelope, known := canonicalControllerEnvelope(raw)
	if !known {
		if err := decodeStrictControllerJSON(raw, &envelope); err != nil {
			return nil, err
		}
	}
	if len(envelope.Data) == 0 || len(envelope.Data) > maxBytes || !controllerHashValid(envelope.SHA256) {
		return nil, fmt.Errorf("invalid controller component bytes/digest")
	}
	sum := sha256.Sum256(envelope.Data)
	if hex.EncodeToString(sum[:]) != envelope.SHA256 {
		return nil, fmt.Errorf("controller component digest mismatch")
	}
	c.put(controllerEnvelopeRead, raw, nil, envelope.Data)
	return envelope.Data, nil
}
