package ai

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"io"
	"math"
	"strings"
	"unicode/utf8"
)

type controllerComponentEnvelope struct {
	Data   []byte `json:"data"`
	SHA256 string `json:"sha256"`
}

// Root validation/encoding is shared by actor-private components. Unknown root
// fields and exact number lexemes remain raw; component bytes are owned base64.
// Preparing this CAS does not persist anything without an ordinary command.
func controllerWorkRoot(ctx context.Context, input ControllerInput) (map[string]json.RawMessage, error) {
	if ctx == nil {
		return nil, fmt.Errorf("controller checkpoint requires context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := validateControllerIdentity(input.Identity()); err != nil {
		return nil, err
	}
	if input.Version != engine.AIControllerVersion {
		return nil, fmt.Errorf("unsupported controller checkpoint version")
	}
	schema, _ := json.Marshal(engine.AIControllerVersion)
	if input.Work == nil {
		return map[string]json.RawMessage{"schema": schema}, nil
	}
	work := input.Work
	if work.PlayerID != input.Projection.ViewerPlayerID || work.Turn > input.Projection.Turn {
		return nil, fmt.Errorf("foreign/future controller checkpoint work")
	}
	checked, err := engine.NewAIPlayerWork(work.PlayerID, work.Turn, work.Sequence, work.Data)
	if err != nil || checked.ContentHash != work.ContentHash {
		return nil, fmt.Errorf("invalid controller work bytes/digest")
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(work.Data, &root); err != nil {
		return nil, err
	}
	return root, nil
}
func prepareControllerComponentWork(input ControllerInput, root map[string]json.RawMessage, key string, data []byte, hash string) (*engine.AIWorkTransition, error) {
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
func prepareControllerRootWork(input ControllerInput, root map[string]json.RawMessage) (*engine.AIWorkTransition, error) {
	if root == nil {
		return nil, fmt.Errorf("nil prepared controller root")
	}
	raw, err := json.Marshal(root)
	if err != nil {
		return nil, err
	}
	transition := &engine.AIWorkTransition{}
	if input.Work != nil {
		if input.Work.Sequence == math.MaxUint64 {
			return nil, fmt.Errorf("controller work sequence exhausted")
		}
		transition.ExpectedSequence = input.Work.Sequence
		transition.ExpectedHash = input.Work.ContentHash
	}
	transition.Next, err = engine.NewAIPlayerWork(input.Projection.ViewerPlayerID, input.Projection.Turn, transition.ExpectedSequence+1, raw)
	if err != nil {
		return nil, err
	}
	return transition, nil
}

// decodeCanonicalControllerEnvelope owns and bounds the bytes before domain
// graph validation. Base64 preserves exact component bytes through JSONB while
// unrelated root fields keep their original number lexemes.
func decodeCanonicalControllerEnvelope(ctx context.Context, raw []byte, maxBytes int, target any) error {
	if ctx == nil {
		return fmt.Errorf("controller component requires context")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if maxBytes < 1 || maxBytes > engine.MaxAIWorkBytes || len(raw) == 0 || len(raw) > 2*maxBytes+512 {
		return fmt.Errorf("controller component envelope exceeds bound")
	}
	var envelope controllerComponentEnvelope
	if err := decodeStrictControllerJSON(raw, &envelope); err != nil {
		return err
	}
	if len(envelope.Data) == 0 || len(envelope.Data) > maxBytes || !controllerHashValid(envelope.SHA256) {
		return fmt.Errorf("invalid controller component bytes/digest")
	}
	sum := sha256.Sum256(envelope.Data)
	if hex.EncodeToString(sum[:]) != envelope.SHA256 {
		return fmt.Errorf("controller component digest mismatch")
	}
	if err := decodeStrictControllerJSON(envelope.Data, target); err != nil {
		return err
	}
	canonical, err := json.Marshal(target)
	if err != nil || !bytes.Equal(canonical, envelope.Data) {
		return fmt.Errorf("noncanonical controller component")
	}
	return ctx.Err()
}

func validateControllerComponentTurn(input ControllerInput, turn int) error {
	if input.Work != nil && turn > input.Work.Turn {
		return fmt.Errorf("controller component postdates its saved work turn")
	}
	return nil
}

func decodeStrictControllerJSON(raw []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("trailing controller component JSON")
	}
	return nil
}

// ControllerIdentity binds component memory to the actual game/actor/rules/data
// cohort. AIHash identifies the admitted AI catalog, not vendor authentication.
// It preserves the established SettlementIdentity wire representation.
type ControllerIdentity struct {
	GameID    int64  `json:"game_id"`
	PlayerID  string `json:"player_id"`
	RulesHash string `json:"rules_hash"`
	AIHash    string `json:"ai_hash"`
}

func (input ControllerInput) Identity() ControllerIdentity {
	return ControllerIdentity{GameID: input.GameID, PlayerID: input.Projection.ViewerPlayerID, RulesHash: input.RulesHash, AIHash: input.CatalogHash}
}
func controllerHashValid(value string) bool {
	if len(value) != 64 || value != strings.ToLower(value) {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}
func validateControllerIdentity(identity ControllerIdentity) error {
	if identity.GameID < 1 || strings.TrimSpace(identity.PlayerID) == "" || !utf8.ValidString(identity.PlayerID) || !controllerHashValid(identity.RulesHash) || !controllerHashValid(identity.AIHash) {
		return fmt.Errorf("invalid controller game/actor/rules/catalog identity")
	}
	return nil
}
