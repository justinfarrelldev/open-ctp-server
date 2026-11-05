package engine

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strings"
	"unicode/utf8"
)

// This is the private controller-state protocol, not a claim that every retail
// policy subsystem is implemented. Nil AIControl explicitly preserves old saves.
const AIControllerVersion = "ctp2-2003-ai-controller-v1"
const MaxAIWorkBytes = 8 << 20

type AIControlState struct {
	PhysicalBodyHistoryVersion  string         `json:"physical_body_history_version,omitempty"`
	EvidenceVerificationVersion string         `json:"evidence_verification_version,omitempty"`
	OrdinaryBodyHistoryVersion  string         `json:"ordinary_body_history_version,omitempty"`
	DiplomaticHistoryVersion    string         `json:"diplomatic_history_version,omitempty"`
	Version                     string         `json:"version"`
	GameID                      int64          `json:"game_id"`
	RulesHash                   string         `json:"rules_hash"`
	CatalogHash                 string         `json:"catalog_hash"`
	Players                     []AIPlayerWork `json:"players,omitempty"`
}
type AIPlayerWork struct {
	PlayerID    string `json:"player_id"`
	Turn        int    `json:"turn"`
	Sequence    uint64 `json:"sequence"`
	ContentHash string `json:"content_hash"`
	// Base64 in aggregate JSON, so PostgreSQL jsonb cannot reformat the
	// checkpoint object/numbers and invalidate its byte digest on reload.
	Data []byte `json:"data"`
}
type AIWorkTransition struct {
	ExpectedSequence uint64       `json:"expected_sequence"`
	ExpectedHash     string       `json:"expected_hash"`
	Next             AIPlayerWork `json:"next"`
}

func aiHashValid(value string) bool {
	if len(value) != 64 || value != strings.ToLower(value) {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}
func validateAIWorkData(data json.RawMessage) error {
	return admittedAIWorkData.validate(data)
}

// The unchanged first-admission validator. The memo never substitutes for a
// changed input, failed admission, metadata/digest validation or source authority.
func validateUncachedAIWorkData(data json.RawMessage) error {
	if len(data) == 0 || len(data) > MaxAIWorkBytes || !utf8.Valid(data) {
		return fmt.Errorf("invalid private AI work size/encoding")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var object map[string]any
	if err := decoder.Decode(&object); err != nil || object == nil {
		return fmt.Errorf("private AI work must be a versioned object")
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("private AI work has trailing data")
	}
	if object["schema"] != AIControllerVersion {
		return fmt.Errorf("unsupported private AI work schema")
	}
	canonical, err := json.Marshal(object)
	if err != nil || !bytes.Equal(canonical, data) {
		return fmt.Errorf("private AI work is not canonical")
	}
	return nil
}

// NewAIPlayerWork constructs independently owned, bounded canonical versioned
// checkpoint bytes. Controller-specific graph/observation validation is upstream.
func NewAIPlayerWork(playerID string, turn int, sequence uint64, data json.RawMessage) (AIPlayerWork, error) {
	work := AIPlayerWork{PlayerID: playerID, Turn: turn, Sequence: sequence, Data: data}
	if err := validateAIWorkBody(work); err != nil {
		return AIPlayerWork{}, err
	}
	sum := sha256.Sum256(data)
	work.ContentHash = hex.EncodeToString(sum[:])
	work.Data = append([]byte(nil), data...)
	return work, nil
}
func validateAIWorkBody(work AIPlayerWork) error {
	if strings.TrimSpace(work.PlayerID) == "" || !utf8.ValidString(work.PlayerID) || work.Turn < 0 || work.Sequence == 0 {
		return fmt.Errorf("invalid private AI actor/turn/sequence")
	}
	return validateAIWorkData(work.Data)
}

// ValidateAIPlayerWork checks actor/turn/sequence, canonical bytes and their
// digest without constructing a discarded owned Data copy. It does not approve
// current-world membership, controller graphs, work CAS or any source factory.
func ValidateAIPlayerWork(work AIPlayerWork) error {
	return validateAIPlayerWork(work)
}

func validateAIPlayerWork(work AIPlayerWork) error {
	if err := validateAIWorkBody(work); err != nil {
		return err
	}
	// Validation must not allocate a redundant owned copy of every actor's
	// potentially large checkpoint on each invariant/hash/save pass.
	sum := sha256.Sum256(work.Data)
	if work.ContentHash != hex.EncodeToString(sum[:]) {
		return fmt.Errorf("private AI work digest mismatch")
	}
	return nil
}
func validateAIControl(state State) error {
	control := state.AIControl
	if control == nil {
		return nil
	}
	if control.Version != AIControllerVersion || control.GameID < 1 || control.RulesHash != state.Rules.ContentHash || !aiHashValid(control.CatalogHash) {
		return fmt.Errorf("invalid private AI controller pin")
	}
	if control.OrdinaryBodyHistoryVersion != "" && control.OrdinaryBodyHistoryVersion != AIOrdinaryBodyObservationVersion {
		return fmt.Errorf("unsupported ordinary body history version")
	}
	if err := validateDiplomaticHistoryControl(control); err != nil {
		return err
	}
	if control.PhysicalBodyHistoryVersion != "" && (control.PhysicalBodyHistoryVersion != AIPhysicalBodyObservationVersion || control.EvidenceVerificationVersion != AIEvidenceVerificationVersion) {
		return fmt.Errorf("unsupported/unbound physical body history profile")
	}
	if err := validateAIEvidenceControl(control); err != nil {
		return err
	}
	seen := make(map[string]bool, len(control.Players))
	for _, work := range control.Players {
		player, ok := playerByIDValue(state, work.PlayerID)
		if !ok || player.Controller != ControllerAI || player.Lifecycle != PlayerActive || state.Terminal.Ended || seen[work.PlayerID] || work.Turn > state.Phase.Turn {
			return fmt.Errorf("invalid private AI actor state")
		}
		if err := validateAIPlayerWork(work); err != nil {
			return err
		}
		seen[work.PlayerID] = true
	}
	return nil
}
func findAIPlayerWork(control *AIControlState, playerID string) (AIPlayerWork, bool) {
	if control != nil {
		for _, work := range control.Players {
			if work.PlayerID == playerID {
				return work, true
			}
		}
	}
	return AIPlayerWork{}, false
}
func validateAIWorkTransition(state State, command Command) error {
	if command.AI == nil {
		return nil
	}
	if state.AIControl == nil || state.AIControl.Version != AIControllerVersion {
		return fmt.Errorf("private AI work is unavailable for legacy policy")
	}
	player, ok := playerByIDValue(state, command.ActorPlayerID)
	if !ok || player.Controller != ControllerAI || player.Lifecycle != PlayerActive {
		return fmt.Errorf("private AI work requires the active server-controlled actor")
	}
	update := command.AI
	if update.Next.PlayerID != command.ActorPlayerID || update.Next.Turn != state.Phase.Turn {
		return fmt.Errorf("private AI work actor/turn mismatch")
	}
	if err := validateAIPlayerWork(update.Next); err != nil {
		return err
	}
	previous, exists := findAIPlayerWork(state.AIControl, command.ActorPlayerID)
	if !exists {
		if update.ExpectedSequence != 0 || update.ExpectedHash != "" || update.Next.Sequence != 1 {
			return fmt.Errorf("stale initial private AI work")
		}
	} else if previous.Sequence == math.MaxUint64 || update.ExpectedSequence != previous.Sequence || update.ExpectedHash != previous.ContentHash || update.Next.Sequence != previous.Sequence+1 {
		return fmt.Errorf("stale private AI work sequence/digest")
	}
	return nil
}
func cloneAIControl(input *AIControlState) *AIControlState {
	if input == nil {
		return nil
	}
	copy := *input
	copy.Players = append([]AIPlayerWork(nil), input.Players...)
	for i := range copy.Players {
		copy.Players[i].Data = append([]byte(nil), copy.Players[i].Data...)
	}
	return &copy
}

// attachAIWork runs only after the ordinary command succeeded. It is part of
// that same next canonical aggregate, revision and transaction, never a second
// mutable authority. Admission occurred before mechanics/ID/RNG source use.
func attachAIWork(next *State, command Command) {
	if next.AIControl == nil {
		return
	}
	next.AIControl = cloneAIControl(next.AIControl)
	if command.AI != nil {
		update := command.AI.Next
		update.Data = append([]byte(nil), update.Data...)
		replaced := false
		for i := range next.AIControl.Players {
			if next.AIControl.Players[i].PlayerID == update.PlayerID {
				next.AIControl.Players[i] = update
				replaced = true
				break
			}
		}
		if !replaced {
			next.AIControl.Players = append(next.AIControl.Players, update)
		}
	}
	retained := next.AIControl.Players[:0]
	for _, work := range next.AIControl.Players {
		player, ok := playerByIDValue(*next, work.PlayerID)
		if !next.Terminal.Ended && ok && player.Lifecycle == PlayerActive && player.Controller == ControllerAI {
			retained = append(retained, work)
		}
	}
	next.AIControl.Players = retained
}

// Only new optional history fields gain strict admission. Existing controller
// fields retain prior decoding semantics; absent legacy bytes remain omitted.
func (c *AIControlState) UnmarshalJSON(raw []byte) error {
	if out, ok := decodeAIControlFields(raw); ok {
		*c = out
		return nil
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return fmt.Errorf("controller pin must be object")
	}
	seen := make(map[string]bool, 2)
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		if key == "diplomatic_history_version" || key == "ordinary_body_history_version" || key == "evidence_verification_version" || key == "physical_body_history_version" {
			name := key.(string)
			if seen[name] || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
				return fmt.Errorf("duplicate/null AI history version %s", name)
			}
			seen[name] = true
		}
	}
	if _, err := d.Token(); err != nil {
		return err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("trailing controller pin")
	}
	type plain AIControlState
	var out plain
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	*c = AIControlState(out)
	return nil
}
