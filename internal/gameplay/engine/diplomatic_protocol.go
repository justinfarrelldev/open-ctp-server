package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// DiplomaticProtocolState is ordinary shared authority, not private AI work.
// Policies reference the ACTUAL immutable canonical identity; identity digests
// bind records and do not authenticate caller assertions or requested chance.
type DiplomaticProtocolState struct {
	Commitments *NativeDiplomaticCommitments  `json:"commitments,omitempty"`
	Version     string                        `json:"version"`
	GameID      int64                         `json:"game_id"`
	RulesHash   string                        `json:"rules_hash"`
	CatalogHash string                        `json:"catalog_hash"`
	Directions  []DiplomaticDirection         `json:"directions"`
	Pacts       []DiplomaticPact              `json:"pacts"`
	Policies    []DiplomaticParticipantPolicy `json:"policies"`
}
type DiplomaticParticipantPolicy struct {
	NuclearAttempts     []NativeDiplomaticNuclearAttempt `json:"nuclear_attempts,omitempty"`
	PolicyPhase         *NativeDiplomaticPolicyPhase     `json:"policy_phase,omitempty"`
	PlayerID            string                           `json:"player_id"`
	NationID            string                           `json:"nation_id"`
	NativeIdentityHash  string                           `json:"native_identity_hash"`
	Lawful              *bool                            `json:"lawful"`
	ThreatFollowThrough *float64                         `json:"threat_follow_through"`
	HasLaunchedNukes    *bool                            `json:"has_launched_nukes"`
}

func (p *DiplomaticProtocolState) UnmarshalJSON(raw []byte) error {
	if len(raw) > 4<<20 {
		return fmt.Errorf("diplomatic protocol exceeds bound")
	}
	var v DiplomaticProtocolState
	if err := decodeDiplomaticObject(raw, map[string]any{"version": &v.Version, "game_id": &v.GameID, "rules_hash": &v.RulesHash, "catalog_hash": &v.CatalogHash, "policies": &v.Policies, "directions": &v.Directions, "pacts": &v.Pacts}, map[string]any{"commitments": &v.Commitments}); err != nil {
		return err
	}
	*p = v
	return nil
}
func (p *DiplomaticParticipantPolicy) UnmarshalJSON(raw []byte) error {
	var v DiplomaticParticipantPolicy
	if err := decodeDiplomaticObject(raw, map[string]any{"player_id": &v.PlayerID, "nation_id": &v.NationID, "native_identity_hash": &v.NativeIdentityHash, "lawful": &v.Lawful, "threat_follow_through": &v.ThreatFollowThrough, "has_launched_nukes": &v.HasLaunchedNukes}, map[string]any{"policy_phase": &v.PolicyPhase, "nuclear_attempts": &v.NuclearAttempts}); err != nil {
		return err
	}
	*p = v
	return nil
}
func decodeDiplomaticRequiredObject(raw []byte, fields map[string]any) error {
	return decodeDiplomaticObject(raw, fields, nil)
}
func decodeDiplomaticObject(raw []byte, required, optional map[string]any) error {
	return decodeDiplomaticNullableObject(raw, required, optional, nil)
}
func decodeDiplomaticNullableObject(raw []byte, required, optional map[string]any, nullable map[string]bool) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return fmt.Errorf("diplomatic record requires object")
	}
	seen := map[string]bool{}
	for d.More() {
		token, err = d.Token()
		if err != nil {
			return err
		}
		key, ok := token.(string)
		if !ok || seen[key] {
			return fmt.Errorf("invalid/duplicate diplomatic key")
		}
		seen[key] = true
		target, ok := required[key]
		if !ok {
			target, ok = optional[key]
		}
		if !ok {
			return fmt.Errorf("unknown diplomatic field %q", key)
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) && !nullable[key] {
			return fmt.Errorf("null diplomatic field %q", key)
		}
		if err := json.Unmarshal(value, target); err != nil {
			return err
		}
		delete(required, key)
	}
	if _, err := d.Token(); err != nil {
		return err
	}
	if len(required) != 0 {
		return fmt.Errorf("missing required diplomatic fields")
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("trailing diplomatic record")
	}
	return nil
}

func validateDiplomaticProtocolJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil {
		return err
	}
	if token != json.Delim('{') {
		return nil
	}
	seen := false
	for d.More() {
		token, err = d.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		key := token.(string)
		if !strings.EqualFold(key, "diplomatic_protocol") {
			continue
		}
		if seen || key != "diplomatic_protocol" || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("ambiguous diplomatic protocol root")
		}
		seen = true
		var p DiplomaticProtocolState
		if err := json.Unmarshal(value, &p); err != nil {
			return err
		}
	}
	return nil
}

func InitializeDiplomaticProtocol(s State, p *rules.OriginalAIProgram) (State, error) {
	if s.NativeDiplomaticGenesis == nil {
		return State{}, fmt.Errorf("actual native source genesis unavailable")
	}
	if s.AIControl != nil && (s.AIControl.DiplomaticHistoryVersion != "" || len(s.AIControl.Players) != 0) {
		return State{}, fmt.Errorf("native protocol cannot migrate prior history/work profile")
	}
	if s.DiplomaticProtocol != nil || s.Revision != 0 || s.EventSequence != 0 || s.Phase.Turn != 1 || len(s.Proposals) != 0 || len(s.Diplomacy) != 0 || len(s.Policy.Wars) != 0 || p == nil {
		return State{}, fmt.Errorf("native protocol requires actual fresh diplomatic constructor")
	}
	r, err := runtimeRulesForState(s)
	if err != nil {
		return State{}, err
	}
	if r == nil || r.DiplomaticCommandsVersion != rules.OriginalDiplomaticCommandsVersion {
		return State{}, fmt.Errorf("native diplomatic commands unavailable")
	}
	if r.NativePersonalities == nil {
		return State{}, fmt.Errorf("actual native personality source mapping unavailable")
	}
	if err := r.NativePersonalities.ValidateProgram(p); err != nil {
		return State{}, err
	}
	protocol := &DiplomaticProtocolState{Version: rules.OriginalDiplomaticCommandsVersion, RulesHash: s.Rules.ContentHash, CatalogHash: p.ContentHash(), Policies: []DiplomaticParticipantPolicy{}, Directions: []DiplomaticDirection{}, Pacts: []DiplomaticPact{}}
	if r.NativeDiplomaticTermsVersion == rules.NativeDiplomaticTermsVersion {
		protocol.Commitments = &NativeDiplomaticCommitments{Version: rules.NativeDiplomaticTermsVersion, Rows: []NativeDiplomaticCommitment{}}
	}
	indices := map[int]bool{}
	for _, actor := range s.Players {
		identity, err := nativeIdentityFor(s, actor.ID, r)
		if err != nil {
			return State{}, err
		}
		if identity == nil {
			return State{}, fmt.Errorf("actual participant identity unavailable")
		}
		if identity.CatalogHash != p.ContentHash() || indices[identity.NativeIndex] {
			return State{}, fmt.Errorf("native political identity/source/index mismatch")
		}
		indices[identity.NativeIndex] = true
		if protocol.GameID == 0 {
			protocol.GameID = identity.GameID
		} else if protocol.GameID != identity.GameID {
			return State{}, fmt.Errorf("mixed native participant games")
		}
		own, err := p.CompileDiplomaticParticipantPolicy(identity.PersonalityID)
		if err != nil {
			return State{}, err
		}
		if own.PersonalityID != identity.PersonalityID || own.CatalogHash != identity.CatalogHash {
			return State{}, fmt.Errorf("actual own source policy rebound")
		}
		hash, err := NativePlayerIdentityHash(*identity)
		if err != nil {
			return State{}, err
		}
		lawful, chance, launched := own.Lawful, own.ThreatFollowThrough, false
		protocol.Policies = append(protocol.Policies, DiplomaticParticipantPolicy{PlayerID: actor.ID, NationID: actor.NationID, NativeIdentityHash: hash, Lawful: &lawful, ThreatFollowThrough: &chance, HasLaunchedNukes: &launched})
	}
	next, err := canonicalClone(s)
	if err != nil {
		return State{}, err
	}
	next.DiplomaticProtocol = protocol
	if err := ValidateState(next); err != nil {
		return State{}, err
	}
	return next, nil
}
func validateDiplomaticProtocol(s State) error {
	return validateDiplomaticProtocolPrepared(s, nil)
}

func validateDiplomaticProtocolPrepared(s State, prepared *stateValidationRules) error {
	p := s.DiplomaticProtocol
	if p == nil {
		return nil
	} // unavailable, NOT initialized empty/native defaults
	r, err := validationRuntime(s, prepared, false)
	if err != nil {
		return err
	}
	if r == nil || r.DiplomaticCommandsVersion != rules.OriginalDiplomaticCommandsVersion || p.Version != rules.OriginalDiplomaticCommandsVersion || p.GameID < 1 || p.RulesHash != s.Rules.ContentHash || !aiHashValid(p.CatalogHash) || p.Directions == nil || p.Pacts == nil || p.Policies == nil || len(p.Policies) == 0 || len(p.Policies) > rules.OriginalMaxPlayers {
		return fmt.Errorf("unbound/unsupported native diplomatic protocol")
	}
	seen := map[string]bool{}
	for _, own := range p.Policies {
		if seen[own.PlayerID] || own.Lawful == nil || own.ThreatFollowThrough == nil || math.IsNaN(*own.ThreatFollowThrough) || math.IsInf(*own.ThreatFollowThrough, 0) || own.HasLaunchedNukes == nil {
			return fmt.Errorf("invalid/missing native participant policy")
		}
		seen[own.PlayerID] = true
		if err := validateNativeNuclearAttempts(s, own); err != nil {
			return err
		}
		if err := validateNativeDiplomaticPolicyPhase(s, own.PlayerID, own.PolicyPhase); err != nil {
			return err
		}
		identity, err := nativeIdentityFor(s, own.PlayerID, r)
		if err != nil {
			return err
		}
		if identity == nil || identity.NationID != own.NationID || identity.GameID != p.GameID || identity.CatalogHash != p.CatalogHash {
			return fmt.Errorf("diplomatic participant identity unavailable/rebound")
		}
		hash, err := NativePlayerIdentityHash(*identity)
		if err != nil {
			return err
		}
		birth, err := nativeDiplomaticGenesisFor(s, own.PlayerID, r)
		if err != nil {
			return err
		}
		if birth == nil || birth.NativeIdentityHash != hash || birth.Lawful != *own.Lawful || birth.ThreatFollowThrough != *own.ThreatFollowThrough {
			return fmt.Errorf("native participant static policy changed admitted canonical source")
		}
		if hash != own.NativeIdentityHash {
			return fmt.Errorf("diplomatic participant changed actual canonical identity")
		}
	}
	for _, player := range s.Players {
		if !seen[player.ID] {
			return fmt.Errorf("native diplomatic protocol lost actual participant policy")
		}
	}
	if err := validateNativeCommitments(s, r); err != nil {
		return err
	}
	return validateNativeNegotiations(s)
}
func cloneDiplomaticProtocol(p *DiplomaticProtocolState) *DiplomaticProtocolState {
	if p == nil {
		return nil
	}
	next := *p
	next.Commitments = cloneNativeCommitments(p.Commitments)
	next.Policies = append([]DiplomaticParticipantPolicy{}, p.Policies...)
	for n := range next.Policies {
		next.Policies[n].NuclearAttempts = nil
		for _, attempt := range p.Policies[n].NuclearAttempts {
			next.Policies[n].NuclearAttempts = append(next.Policies[n].NuclearAttempts, cloneNativeNuclearAttempt(attempt))
		}
		next.Policies[n].PolicyPhase = cloneNativeDiplomaticPolicyPhase(p.Policies[n].PolicyPhase)
		if p.Policies[n].Lawful != nil {
			v := *p.Policies[n].Lawful
			next.Policies[n].Lawful = &v
		}
		if p.Policies[n].ThreatFollowThrough != nil {
			v := *p.Policies[n].ThreatFollowThrough
			next.Policies[n].ThreatFollowThrough = &v
		}
		if p.Policies[n].HasLaunchedNukes != nil {
			v := *p.Policies[n].HasLaunchedNukes
			next.Policies[n].HasLaunchedNukes = &v
		}
	}
	cloneNativeNegotiationState(p, &next)
	return &next
}

// The existing real identity-birth trial uses this after its canonical source
// genesis entry exists. No program/name/default is reconstructed at late birth.
func initializeBornNativeDiplomaticProtocol(s *State, actor string, runtime *rules.RuntimeRules) error {
	if s.DiplomaticProtocol == nil {
		return nil
	}
	if nativeParticipantPolicy(s, actor) != nil {
		return fmt.Errorf("native diplomatic participant already exists")
	}
	birth, err := nativeDiplomaticGenesisFor(*s, actor, runtime)
	if err != nil {
		return err
	}
	if birth == nil || birth.BirthTurn != s.Phase.Turn || birth.BirthRevision != s.Revision || birth.BirthSequence != s.EventSequence {
		return fmt.Errorf("native late participant lacks actual source birth")
	}
	identity, err := nativeIdentityFor(*s, actor, runtime)
	if err != nil {
		return err
	}
	if identity == nil {
		return fmt.Errorf("native late identity unavailable")
	}
	lawful, chance, launched := birth.Lawful, birth.ThreatFollowThrough, false
	next := cloneDiplomaticProtocol(s.DiplomaticProtocol)
	next.Policies = append(next.Policies, DiplomaticParticipantPolicy{PlayerID: actor, NationID: identity.NationID, NativeIdentityHash: birth.NativeIdentityHash, Lawful: &lawful, ThreatFollowThrough: &chance, HasLaunchedNukes: &launched})
	s.DiplomaticProtocol = next
	return nil
}
