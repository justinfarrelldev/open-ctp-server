package ai

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

// Frozen caller before the encoding-only extraction. Keep actual checksum/key
// checks and root/CAS preparation; this is not a fabricated source factory.
func originalControllerEncodingCaller(input ControllerInput, root map[string]json.RawMessage, key string, data []byte, hash string) (*engine.AIWorkTransition, error) {
	sum := sha256.Sum256(data)
	if root == nil || key == "" || key == "schema" || len(data) == 0 || !controllerHashValid(hash) || hex.EncodeToString(sum[:]) != hash {
		return nil, fmt.Errorf("invalid prepared controller component bytes/key/digest")
	}
	encoded, err := json.Marshal(controllerComponentEnvelope{Data: data, SHA256: hash})
	if err != nil {
		return nil, err
	}
	root[key] = encoded
	return prepareControllerRootWork(input, root)
}

func TestControllerEnvelopeEncodingKeepsActualCallerErrorsRootAndCAS(t *testing.T) {
	for _, mode := range []string{"valid", "nil-root", "empty-key", "schema-key", "nil-data", "empty-data", "hash-case", "wrong-digest", "bad-owner", "max-sequence"} {
		t.Run(mode, func(t *testing.T) {
			input := ControllerInput{Projection: visibility.Projection{ViewerPlayerID: "own", Turn: 1}}
			root := map[string]json.RawMessage{"schema": json.RawMessage(`"` + engine.AIControllerVersion + `"`), "unknown": json.RawMessage("{\"html\":\"<>&\",\"x\": 9007199254740993}")}
			key := "retained-component"
			data := []byte("{\"version\":\"private\",\"binary\":\"<>&\"}")
			sum := sha256.Sum256(data)
			hash := hex.EncodeToString(sum[:])
			switch mode {
			case "nil-root":
				root = nil
			case "empty-key":
				key = ""
			case "schema-key":
				key = "schema"
			case "nil-data":
				data = nil
			case "empty-data":
				data = []byte{}
			case "hash-case":
				hash = strings.ToUpper(hash)
			case "wrong-digest":
				hash = strings.Repeat("0", 64)
			case "bad-owner":
				input.Projection.ViewerPlayerID = ""
			case "max-sequence":
				input.Work = &engine.AIPlayerWork{Sequence: ^uint64(0)}
			}
			clone := func(source map[string]json.RawMessage) map[string]json.RawMessage {
				if source == nil {
					return nil
				}
				out := make(map[string]json.RawMessage, len(source))
				for k, v := range source {
					out[k] = bytes.Clone(v)
				}
				return out
			}
			oldRoot, newRoot := clone(root), clone(root)
			expected, oldErr := originalControllerEncodingCaller(input, oldRoot, key, data, hash)
			actual, err := prepareControllerComponentWork(input, newRoot, key, data, hash)
			if fmt.Sprint(err) != fmt.Sprint(oldErr) || !reflect.DeepEqual(actual, expected) || !reflect.DeepEqual(newRoot, oldRoot) {
				t.Fatal("encoding changed actual failure/root/work-CAS chronology", mode, err, oldErr)
			}
			if mode == "valid" && (err != nil || actual == nil) {
				t.Fatal("valid caller fixture did not actually prepare work", err)
			}
			if mode != "valid" && err == nil {
				t.Fatal("invalid caller fixture accepted", mode)
			}
		})
	}
}
