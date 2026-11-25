package engine

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const NativePlayerIdentityVersion = "ctp2-source-player-identity-v1"

// NativePlayerIdentity is actual fresh-constructor metadata for ALL controllers.
// Its digest binds a canonical record; it is NOT proof of caller assertions.
// Missing legacy gender/personality is unknown, never guessed from leader name.
type NativePlayerIdentity struct {
	Version        string `json:"version"`
	GameID         int64  `json:"game_id"`
	PlayerID       string `json:"player_id"`
	NationID       string `json:"nation_id"`
	NativeIndex    int    `json:"native_index"`
	CreatedTurn    int    `json:"created_turn"`
	CivilizationID string `json:"civilization_id"`
	Gender         string `json:"gender"`
	PersonalityID  string `json:"personality_id"`
	RulesHash      string `json:"rules_hash"`
	CatalogHash    string `json:"catalog_hash"`
}

func (p *NativePlayerIdentity) UnmarshalJSON(raw []byte) error {
	type plain NativePlayerIdentity
	if len(raw) > 16384 {
		return fmt.Errorf("native identity exceeds bound")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return fmt.Errorf("native identity requires object")
	}
	fields := map[string]bool{}
	typ := reflect.TypeOf(plain{})
	for n := 0; n < typ.NumField(); n++ {
		fields[typ.Field(n).Tag.Get("json")] = true
	}
	for d.More() {
		token, err = d.Token()
		if err != nil {
			return err
		}
		key, ok := token.(string)
		if !ok || !fields[key] {
			return fmt.Errorf("unknown/duplicate native identity field")
		}
		var v json.RawMessage
		if err := d.Decode(&v); err != nil {
			return err
		}
		if bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
			return fmt.Errorf("null native identity field")
		}
		delete(fields, key)
	}
	if _, err := d.Token(); err != nil {
		return err
	}
	if len(fields) != 0 {
		return fmt.Errorf("missing native identity fields")
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("trailing native identity data")
	}
	var value plain
	if err := json.Unmarshal(raw, &value); err != nil {
		return err
	}
	next := NativePlayerIdentity(value)
	if err := validateNativeIdentityFields(next); err != nil {
		return err
	}
	*p = next
	return nil
}
func validateNativeIdentityFields(p NativePlayerIdentity) error {
	if p.Version != NativePlayerIdentityVersion || p.GameID < 1 || p.NativeIndex < 0 || p.NativeIndex >= rules.OriginalMaxPlayers || p.CreatedTurn < 1 || p.Gender != rules.NativeGenderMale && p.Gender != rules.NativeGenderFemale || !aiHashValid(p.RulesHash) || !aiHashValid(p.CatalogHash) {
		return fmt.Errorf("invalid/unbound native identity")
	}
	for _, v := range []string{p.PlayerID, p.NationID, p.CivilizationID, p.PersonalityID} {
		if v == "" || len(v) > 512 || !utf8.ValidString(v) || strings.TrimSpace(v) != v {
			return fmt.Errorf("invalid native identity reference")
		}
		for _, r := range v {
			if unicode.IsControl(r) {
				return fmt.Errorf("invalid native identity control character")
			}
		}
	}
	return nil
}
func NativePlayerIdentityHash(identity NativePlayerIdentity) (string, error) {
	if err := validateNativeIdentityFields(identity); err != nil {
		return "", err
	}
	raw, err := json.Marshal(identity)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}
func cloneNativePlayerIdentity(p *NativePlayerIdentity) *NativePlayerIdentity {
	if p == nil {
		return nil
	}
	copy := *p
	return &copy
}

func nativeIdentityFor(state State, actor string, runtime *rules.RuntimeRules) (*NativePlayerIdentity, error) {
	player, ok := playerByIDValue(state, actor)
	if !ok {
		// Public projections support unlisted viewers with no private facts.
		return nil, nil
	}
	nation := nationForID(&state, player.NationID)
	if nation == nil {
		// Valid legacy projections may have no nation records at all.
		// No record means unavailable, not an invented source identity.
		return nil, nil
	}
	p := nation.NativeIdentity
	if p == nil {
		return nil, nil
	}
	if err := validateNativeIdentityFields(*p); err != nil {
		return nil, err
	}
	if runtime == nil || runtime.NativePersonalities == nil || state.AIControl == nil || p.GameID != state.AIControl.GameID || p.CatalogHash != state.AIControl.CatalogHash || p.RulesHash != state.Rules.ContentHash || p.PlayerID != actor || p.NationID != nation.ID || p.CivilizationID != nation.CivilizationID || p.CreatedTurn > state.Phase.Turn || player.NativeIndex == nil || *player.NativeIndex != p.NativeIndex {
		return nil, fmt.Errorf("native identity rebound from actual participant/pins")
	}
	expected, known := runtime.NativePersonalities.Personality(p.CivilizationID, p.Gender)
	if !known || expected != p.PersonalityID || runtime.NativePersonalities.CatalogHash != p.CatalogHash {
		return nil, fmt.Errorf("native identity does not match actual source assignment")
	}
	return cloneNativePlayerIdentity(p), nil
}
func OwnNativePlayerIdentity(state State, actor string) (*NativePlayerIdentity, error) {
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		return nil, err
	}
	return nativeIdentityFor(state, actor, runtime)
}

// OwnNativePlayerIdentity reuses the canonical-side immutable runtime index.
// Transport callers authenticate actor before returning only this owned DTO.
func (i *Inspector) OwnNativePlayerIdentity(actor string) (*NativePlayerIdentity, error) {
	if i == nil {
		return nil, nil
	}
	return nativeIdentityFor(i.state, actor, i.runtime)
}

func validateNativeIdentities(state State, admitted ...*rules.RuntimeRules) error {
	var runtime *rules.RuntimeRules
	for _, nation := range state.Nations {
		if nation.NativeIdentity == nil {
			continue
		}
		if nation.NativeIdentity.NationID != nation.ID {
			return fmt.Errorf("native identity attached to wrong nation")
		}
		if runtime == nil {
			var err error
			runtime, err = nativeValidationRuntime(state, admitted)
			if err != nil {
				return err
			}
		}
		actual, err := nativeIdentityFor(state, nation.NativeIdentity.PlayerID, runtime)
		if err != nil {
			return err
		}
		if actual == nil || actual.NationID != nation.ID {
			return fmt.Errorf("persisted native identity lacks its actual participant")
		}
	}
	return nil
}

// InitializeNativePlayerIdentity is an explicit genuine NEW GAME participant
// boundary. Actual late-neutral birth uses the private helper at its real
// creation site; this public helper cannot backfill an already running save.
// No RNG, IDs, resources, history or private work are fabricated.
func InitializeNativePlayerIdentity(state *State, actor, gender string, program *rules.OriginalAIProgram) error {
	if state == nil || state.Revision != 0 || state.EventSequence != 0 || state.Phase.Turn != 1 || len(state.Cities) != 0 || state.AIControl == nil || len(state.AIControl.Players) != 0 || state.AIObservationTrace != nil {
		return fmt.Errorf("native identity requires actual fresh participant construction")
	}
	runtime, err := runtimeRulesForState(*state)
	if err != nil {
		return err
	}
	if runtime == nil || runtime.NativePersonalities == nil {
		return fmt.Errorf("native source personality mappings unavailable")
	}
	if err := runtime.NativePersonalities.ValidateProgram(program); err != nil {
		return err
	}
	return initializeNativeBornIdentity(state, actor, gender, runtime)
}

// Only real engine participant-creation paths may call this helper after turn1.
// Static mapping closure was admitted at game construction under immutable pins.
func initializeNativeBornIdentity(state *State, actor, gender string, runtime *rules.RuntimeRules) error {
	if state == nil || runtime == nil || runtime.NativePersonalities == nil || state.AIControl == nil || state.AIControl.Version != AIControllerVersion || state.AIControl.RulesHash != state.Rules.ContentHash || runtime.NativePersonalities.CatalogHash != state.AIControl.CatalogHash {
		return fmt.Errorf("native participant construction source pins unavailable")
	}
	player, ok := playerByIDValue(*state, actor)
	if !ok || player.NativeIndex == nil {
		return fmt.Errorf("native participant construction index unavailable")
	}
	nation := nationForID(state, player.NationID)
	if nation == nil || nation.NativeIdentity != nil {
		return fmt.Errorf("native participant identity already initialized or unavailable")
	}
	personality, known := runtime.NativePersonalities.Personality(nation.CivilizationID, gender)
	if !known {
		return fmt.Errorf("native actual civilization/gender unavailable")
	}
	identity := NativePlayerIdentity{Version: NativePlayerIdentityVersion, GameID: state.AIControl.GameID, PlayerID: actor, NationID: nation.ID, NativeIndex: *player.NativeIndex, CreatedTurn: state.Phase.Turn, CivilizationID: nation.CivilizationID, Gender: gender, PersonalityID: personality, RulesHash: state.Rules.ContentHash, CatalogHash: state.AIControl.CatalogHash}
	if err := validateNativeIdentityFields(identity); err != nil {
		return err
	}
	cursor, err := prepareBornNativeParticipantCursor(*state, identity, runtime)
	if err != nil {
		return err
	}
	// Identity, source genesis/protocol, and cache enrollment are one birth.
	candidate := *state
	candidate.Nations = append([]Nation(nil), state.Nations...)
	born := nationForID(&candidate, player.NationID)
	born.NativeIdentity = &identity
	born.NativeParticipant = cursor
	if err := initializeBornNativeDiplomaticGenesis(&candidate, actor, runtime); err != nil {
		return err
	}
	if err := initializeBornNativeDiplomaticParticipant(&candidate, actor, runtime); err != nil {
		return err
	}
	*state = candidate
	return nil
}
