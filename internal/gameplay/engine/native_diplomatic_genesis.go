package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"reflect"
	"sort"
	"strings"
	"sync"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const NativeDiplomaticGenesisVersion = "ctp2-source-diplomatic-genesis-v1"

type NativeDiplomaticStaticSource struct {
	PersonalityID       string  `json:"personality_id"`
	Ordinal             int     `json:"ordinal"`
	Lawful              bool    `json:"lawful"`
	ThreatFollowThrough float64 `json:"threat_follow_through"`
}
type NativeDiplomaticGenesisEntry struct {
	BirthController    *string  `json:"birth_controller,omitempty"`
	PlayerID           string   `json:"player_id"`
	NativeIdentityHash string   `json:"native_identity_hash"`
	PersonalityID      string   `json:"personality_id"`
	Political          bool     `json:"political"`
	BirthTurn          int      `json:"birth_turn"`
	BirthRevision      int64    `json:"birth_revision"`
	BirthSequence      int64    `json:"birth_sequence"`
	Participants       []string `json:"participants"`
}
type NativeDiplomaticGenesisState struct {
	Version     string                         `json:"version"`
	RulesHash   string                         `json:"rules_hash"`
	CatalogHash string                         `json:"catalog_hash"`
	Sources     []NativeDiplomaticStaticSource `json:"sources"`
	Entries     []NativeDiplomaticGenesisEntry `json:"entries"`
}
type OwnNativeDiplomaticGenesisObservation struct {
	Version             string   `json:"version"`
	GameID              int64    `json:"game_id"`
	PlayerID            string   `json:"player_id"`
	NativeIdentityHash  string   `json:"native_identity_hash"`
	PersonalityID       string   `json:"personality_id"`
	NativeIndex         int      `json:"native_index"`
	Ordinal             int      `json:"ordinal"`
	Political           bool     `json:"political"`
	Lawful              bool     `json:"lawful"`
	ThreatFollowThrough float64  `json:"threat_follow_through"`
	BirthTurn           int      `json:"birth_turn"`
	BirthRevision       int64    `json:"birth_revision"`
	BirthSequence       int64    `json:"birth_sequence"`
	Participants        []string `json:"participants"`
	RulesHash           string   `json:"rules_hash"`
	CatalogHash         string   `json:"catalog_hash"`
}

// Only immutable Go type metadata is retained. Required and duplicate checks
// use a fresh bitset for every object; no values or admission results are cached.
type nativeGenesisShape struct {
	fieldIDs map[string]int
	required []uint64
}

var nativeGenesisShapes sync.Map // reflect.Type -> *nativeGenesisShape

func nativeGenesisShapeFor(typ reflect.Type) *nativeGenesisShape {
	if known, ok := nativeGenesisShapes.Load(typ); ok {
		return known.(*nativeGenesisShape)
	}
	shape := &nativeGenesisShape{
		fieldIDs: make(map[string]int, typ.NumField()),
		required: make([]uint64, (typ.NumField()+63)/64),
	}
	for i := 0; i < typ.NumField(); i++ {
		name, options, _ := strings.Cut(typ.Field(i).Tag.Get("json"), ",")
		if name == "-" {
			continue
		}
		first, _, _ := strings.Cut(options, ",")
		id, known := shape.fieldIDs[name]
		if !known {
			id = len(shape.fieldIDs)
			shape.fieldIDs[name] = id
		}
		if first != "omitempty" {
			shape.required[id/64] |= uint64(1) << (id % 64)
		}
	}
	known, _ := nativeGenesisShapes.LoadOrStore(typ, shape)
	return known.(*nativeGenesisShape)
}

// Decoder still scans each value's full JSON syntax. We need only its null
// status for the closed-object check, not a second copy of the payload.
type nativeGenesisPresence struct{ null bool }

func (p *nativeGenesisPresence) UnmarshalJSON(raw []byte) error {
	p.null = bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
	return nil
}

func decodeNativeGenesisObject(raw []byte, target any) error {
	return decodeNativeGenesisShape(raw, target, nativeGenesisShapeFor(reflect.TypeOf(target).Elem()))
}

func decodeNativeGenesisShape(raw []byte, target any, shape *nativeGenesisShape) error {
	if matchesNativeJSONShape(raw, shape) {
		return json.Unmarshal(raw, target)
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return fmt.Errorf("native genesis requires closed object")
	}
	var small [1]uint64
	seen := small[:min(len(small), len(shape.required))]
	if len(seen) != len(shape.required) {
		seen = make([]uint64, len(shape.required))
	}
	var value nativeGenesisPresence
	for d.More() {
		token, err = d.Token()
		if err != nil {
			return err
		}
		key, ok := token.(string)
		id, allowed := shape.fieldIDs[key]
		mask := uint64(1) << (id % 64)
		if !ok || !allowed || seen[id/64]&mask != 0 {
			return fmt.Errorf("unknown/duplicate native genesis field")
		}
		if err := d.Decode(&value); err != nil {
			return err
		}
		if value.null {
			return fmt.Errorf("missing/null native genesis proof")
		}
		seen[id/64] |= mask
	}
	if _, err = d.Token(); err != nil {
		return err
	}
	for i, required := range shape.required {
		if seen[i]&required != required {
			return fmt.Errorf("missing required native genesis field")
		}
	}
	if _, err = d.Token(); err != io.EOF {
		return fmt.Errorf("trailing native genesis bytes")
	}
	return json.Unmarshal(raw, target)
}

func (v *NativeDiplomaticStaticSource) UnmarshalJSON(raw []byte) error {
	type plain NativeDiplomaticStaticSource
	var x plain
	if err := decodeNativeGenesisObject(raw, &x); err != nil {
		return err
	}
	*v = NativeDiplomaticStaticSource(x)
	return nil
}
func (v *NativeDiplomaticGenesisEntry) UnmarshalJSON(raw []byte) error {
	type plain NativeDiplomaticGenesisEntry
	var x plain
	if err := decodeNativeGenesisObject(raw, &x); err != nil {
		return err
	}
	*v = NativeDiplomaticGenesisEntry(x)
	return nil
}
func (v *NativeDiplomaticGenesisState) UnmarshalJSON(raw []byte) error {
	type plain NativeDiplomaticGenesisState
	var x plain
	if err := decodeNativeGenesisObject(raw, &x); err != nil {
		return err
	}
	*v = NativeDiplomaticGenesisState(x)
	return nil
}
func (v *OwnNativeDiplomaticGenesisObservation) UnmarshalJSON(raw []byte) error {
	type plain OwnNativeDiplomaticGenesisObservation
	var x plain
	if err := decodeNativeGenesisObject(raw, &x); err != nil {
		return err
	}
	*v = OwnNativeDiplomaticGenesisObservation(x)
	return nil
}

// InitializeNativeDiplomaticGenesis is genuine canonical new-game construction,
// not admission of a hash/name supplied in private controller work. The source
// catalog is compiled once for actual pinned civilization/gender mappings. It
// remains canonical-private; owner DTOs expose only their actual selected row.
func InitializeNativeDiplomaticGenesis(s *State, p *rules.OriginalAIProgram) error {
	if s == nil || p == nil || s.NativeDiplomaticGenesis != nil || s.AIControl == nil || s.Revision != 0 || s.EventSequence != 0 || s.Phase.Turn != 1 || len(s.AIControl.Players) != 0 || s.AIObservationTrace != nil || s.AIControl.DiplomaticHistoryVersion != "" || len(s.Proposals) != 0 || len(s.Diplomacy) != 0 || len(s.Policy.Wars) != 0 {
		return fmt.Errorf("diplomatic genesis requires genuine fresh canonical construction")
	}
	runtime, err := runtimeRulesForState(*s)
	if err != nil {
		return err
	}
	if runtime == nil || runtime.NativePersonalities == nil {
		return fmt.Errorf("native source mappings unavailable")
	}
	if err := runtime.NativePersonalities.ValidateProgram(p); err != nil {
		return err
	}
	g := &NativeDiplomaticGenesisState{Version: NativeDiplomaticGenesisVersion, RulesHash: s.Rules.ContentHash, CatalogHash: p.ContentHash(), Sources: []NativeDiplomaticStaticSource{}, Entries: []NativeDiplomaticGenesisEntry{}}
	ids := map[string]bool{}
	for _, civilization := range runtime.NativePersonalities.Civilizations {
		ids[civilization.Male] = true
		ids[civilization.Female] = true
	}
	sorted := []string{}
	for id := range ids {
		sorted = append(sorted, id)
	}
	sort.Strings(sorted)
	for _, id := range sorted {
		value, err := p.CompileDiplomaticParticipantPolicy(id)
		if err != nil {
			return err
		}
		record, known := p.Record("Personality", id)
		if !known {
			return fmt.Errorf("mapped personality source missing")
		}
		g.Sources = append(g.Sources, NativeDiplomaticStaticSource{PersonalityID: value.PersonalityID, Ordinal: record.Ordinal, Lawful: value.Lawful, ThreatFollowThrough: value.ThreatFollowThrough})
	}
	trial := *s
	trial.NativeDiplomaticGenesis = g
	for _, player := range s.Players {
		if err := initializeBornNativeDiplomaticGenesis(&trial, player.ID, runtime); err != nil {
			return err
		}
	}
	if err := validateNativeDiplomaticGenesis(trial); err != nil {
		return err
	}
	s.NativeDiplomaticGenesis = trial.NativeDiplomaticGenesis
	return nil
}

// Called only by the actual successful identity-birth path. Missing old genesis
// remains unavailable; this never creates a catalog or backfills a running save.
func initializeBornNativeDiplomaticGenesis(s *State, actor string, runtime *rules.RuntimeRules) error {
	if s.NativeDiplomaticGenesis == nil {
		return nil
	}
	identity, err := nativeIdentityFor(*s, actor, runtime)
	if err != nil {
		return err
	}
	if identity == nil || identity.CreatedTurn != s.Phase.Turn {
		return fmt.Errorf("actual current native identity birth unavailable")
	}
	g := s.NativeDiplomaticGenesis
	found := false
	for _, source := range g.Sources {
		if source.PersonalityID == identity.PersonalityID {
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("actual native birth lacks admitted static source")
	}
	for _, entry := range g.Entries {
		if entry.PlayerID == actor {
			return fmt.Errorf("native diplomatic birth already exists")
		}
	}
	hash, err := NativePlayerIdentityHash(*identity)
	if err != nil {
		return err
	}
	participants := []string{}
	for _, player := range s.Players {
		participants = append(participants, player.ID)
	}
	sort.Strings(participants)
	player, known := playerByIDValue(*s, actor)
	if !known {
		return fmt.Errorf("actual birth controller unavailable")
	}
	controller := player.Controller
	copy := cloneNativeDiplomaticGenesis(g)
	copy.Entries = append(copy.Entries, NativeDiplomaticGenesisEntry{BirthController: &controller, PlayerID: actor, NativeIdentityHash: hash, PersonalityID: identity.PersonalityID, Political: identity.NativeIndex != 0, BirthTurn: s.Phase.Turn, BirthRevision: s.Revision, BirthSequence: s.EventSequence, Participants: participants})
	trial := *s
	trial.NativeDiplomaticGenesis = copy
	if err := initializeBornNativeDiplomaticProtocol(&trial, actor, runtime); err != nil {
		return err
	}
	trial.NativeMapIntelligence = cloneNativeMapIntelligence(s.NativeMapIntelligence)
	if err := initializeNativeMapRecipient(&trial, actor, runtime); err != nil {
		return err
	}
	s.NativeMapIntelligence = trial.NativeMapIntelligence
	s.NativeDiplomaticGenesis = copy
	s.DiplomaticProtocol = trial.DiplomaticProtocol
	return nil
}
func cloneNativeDiplomaticGenesis(g *NativeDiplomaticGenesisState) *NativeDiplomaticGenesisState {
	if g == nil {
		return nil
	}
	copy := *g
	copy.Sources = append([]NativeDiplomaticStaticSource{}, g.Sources...)
	copy.Entries = append([]NativeDiplomaticGenesisEntry{}, g.Entries...)
	for n := range copy.Entries {
		copy.Entries[n].BirthController = copyMapValue(g.Entries[n].BirthController)
		copy.Entries[n].Participants = append([]string{}, g.Entries[n].Participants...)
	}
	return &copy
}
func nativeDiplomaticGenesisFor(s State, actor string, runtime *rules.RuntimeRules) (*OwnNativeDiplomaticGenesisObservation, error) {
	if s.NativeDiplomaticGenesis == nil {
		return nil, nil
	}
	identity, err := nativeIdentityFor(s, actor, runtime)
	if err != nil || identity == nil {
		return nil, err
	}
	hash, err := NativePlayerIdentityHash(*identity)
	if err != nil {
		return nil, err
	}
	g := s.NativeDiplomaticGenesis
	for _, entry := range g.Entries {
		if entry.PlayerID != actor {
			continue
		}
		if entry.NativeIdentityHash != hash || entry.PersonalityID != identity.PersonalityID || entry.BirthTurn != identity.CreatedTurn || entry.Political != (identity.NativeIndex != 0) {
			return nil, fmt.Errorf("native diplomatic genesis actual identity rebound")
		}
		for _, source := range g.Sources {
			if source.PersonalityID == identity.PersonalityID {
				return &OwnNativeDiplomaticGenesisObservation{Version: g.Version, GameID: identity.GameID, PlayerID: actor, NativeIdentityHash: hash, PersonalityID: identity.PersonalityID, NativeIndex: identity.NativeIndex, Ordinal: source.Ordinal, Political: entry.Political, Lawful: source.Lawful, ThreatFollowThrough: source.ThreatFollowThrough, BirthTurn: entry.BirthTurn, BirthRevision: entry.BirthRevision, BirthSequence: entry.BirthSequence, Participants: append([]string{}, entry.Participants...), RulesHash: g.RulesHash, CatalogHash: g.CatalogHash}, nil
			}
		}
		return nil, fmt.Errorf("native diplomatic genesis static source unavailable")
	}
	return nil, nil
}
func OwnNativeDiplomaticGenesis(s State, actor string) (*OwnNativeDiplomaticGenesisObservation, error) {
	runtime, err := runtimeRulesForState(s)
	if err != nil {
		return nil, err
	}
	return nativeDiplomaticGenesisFor(s, actor, runtime)
}
func (i *Inspector) OwnNativeDiplomaticGenesis(actor string) (*OwnNativeDiplomaticGenesisObservation, error) {
	if i == nil {
		return nil, nil
	}
	return nativeDiplomaticGenesisFor(i.state, actor, i.runtime)
}
func validateNativeDiplomaticGenesis(s State, admitted ...*rules.RuntimeRules) error {
	g := s.NativeDiplomaticGenesis
	if g == nil {
		return nil
	}
	if s.AIControl == nil || g.Version != NativeDiplomaticGenesisVersion || g.RulesHash != s.Rules.ContentHash || g.CatalogHash != s.AIControl.CatalogHash || g.Sources == nil || g.Entries == nil || len(g.Sources) > 4096 || len(g.Entries) > 32 {
		return fmt.Errorf("invalid native diplomatic genesis header/bounds")
	}
	runtime, err := nativeValidationRuntime(s, admitted)
	if err != nil {
		return err
	}
	if runtime == nil || runtime.NativePersonalities == nil {
		return fmt.Errorf("native diplomatic genesis lacks canonical source mappings")
	}
	expectedSources := map[string]bool{}
	for _, civilization := range runtime.NativePersonalities.Civilizations {
		expectedSources[civilization.Male] = true
		expectedSources[civilization.Female] = true
	}
	if len(expectedSources) != len(g.Sources) {
		return fmt.Errorf("native diplomatic source catalog closure mismatch")
	}
	participants := map[string]bool{}
	for _, player := range s.Players {
		participants[player.ID] = true
	}
	sources := map[string]bool{}
	for _, source := range g.Sources {
		if !expectedSources[source.PersonalityID] || source.PersonalityID == "" || source.Ordinal < 0 || math.IsNaN(source.ThreatFollowThrough) || math.IsInf(source.ThreatFollowThrough, 0) || sources[source.PersonalityID] {
			return fmt.Errorf("invalid native diplomatic static source")
		}
		sources[source.PersonalityID] = true
	}
	seen := map[string]bool{}
	for _, entry := range g.Entries {
		if entry.BirthController != nil && *entry.BirthController != ControllerHuman && *entry.BirthController != ControllerAI {
			return fmt.Errorf("invalid historical birth controller")
		}
		if seen[entry.PlayerID] || entry.BirthTurn < 1 || entry.BirthTurn > s.Phase.Turn || entry.BirthRevision < 0 || entry.BirthRevision > s.Revision || entry.BirthSequence < 0 || entry.BirthSequence > s.EventSequence || entry.Participants == nil || len(entry.Participants) > 32 {
			return fmt.Errorf("invalid native diplomatic actual birth frontier")
		}
		seen[entry.PlayerID] = true
		ownerPresent := false
		for n, participant := range entry.Participants {
			if !participants[participant] || (n > 0 && entry.Participants[n-1] >= participant) {
				return fmt.Errorf("invalid native diplomatic birth participant namespace/order")
			}
			ownerPresent = ownerPresent || participant == entry.PlayerID
		}
		if !ownerPresent {
			return fmt.Errorf("native diplomatic birth owner absent from cohort")
		}
		owned, err := nativeDiplomaticGenesisFor(s, entry.PlayerID, runtime)
		if err != nil {
			return err
		}
		if owned == nil {
			return fmt.Errorf("orphan native diplomatic birth")
		}
	}
	for _, player := range s.Players {
		identity, err := nativeIdentityFor(s, player.ID, runtime)
		if err != nil {
			return err
		}
		if identity != nil && !seen[player.ID] {
			return fmt.Errorf("native identity missing its actual diplomatic birth entry")
		}
	}
	return nil
}
