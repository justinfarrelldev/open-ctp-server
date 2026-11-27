package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type NativeMapOverlay struct {
	Kind          string `json:"kind"`
	ImprovementID string `json:"improvement_id"`
	Complete      bool   `json:"complete"`
}
type NativeMapOverlaySnapshot struct {
	Version  string             `json:"version"`
	Overlays []NativeMapOverlay `json:"overlays"`
}

func (p *NativeMapOverlay) UnmarshalJSON(raw []byte) error {
	type plain NativeMapOverlay
	var v plain
	if err := decodeNativeGenesisObject(raw, &v); err != nil {
		return err
	}
	*p = NativeMapOverlay(v)
	return nil
}
func (p *NativeMapOverlaySnapshot) UnmarshalJSON(raw []byte) error {
	type plain NativeMapOverlaySnapshot
	var v plain
	if err := decodeNativeGenesisObject(raw, &v); err != nil {
		return err
	}
	*p = NativeMapOverlaySnapshot(v)
	return nil
}
func mapOverlaySnapshot(m FogObservation) *NativeMapOverlaySnapshot {
	if m.MapOverlays != nil {
		v := *m.MapOverlays
		v.Overlays = append([]NativeMapOverlay{}, v.Overlays...)
		return &v
	}
	if m.Inspection == nil {
		return nil
	}
	v := &NativeMapOverlaySnapshot{Version: rules.NativeMapSharingVersion, Overlays: []NativeMapOverlay{}}
	for _, o := range m.Inspection.Overlays {
		if o.Kind == "improvement" {
			v.Overlays = append(v.Overlays, NativeMapOverlay{Kind: o.Kind, ImprovementID: o.ImprovementID, Complete: o.Remaining <= 0})
		}
	}
	return v
}
func validateMapOverlaySnapshots(fog []FogObservation, r *rules.RuntimeRules) error {
	for _, m := range fog {
		v := m.MapOverlays
		if v == nil {
			continue
		}
		if r == nil || r.NativeMapSharingVersion != rules.NativeMapSharingVersion || v.Version != rules.NativeMapSharingVersion || v.Overlays == nil || len(v.Overlays) > 65536 {
			return fmt.Errorf("invalid source map overlay snapshot")
		}
		seen := map[string]bool{}
		for _, o := range v.Overlays {
			if o.Kind != "improvement" || o.ImprovementID == "" || seen[o.ImprovementID] {
				return fmt.Errorf("invalid/duplicate public map overlay")
			}
			if _, ok := r.TerrainImprovement(o.ImprovementID); !ok {
				return fmt.Errorf("map overlay type outside source pin")
			}
			seen[o.ImprovementID] = true
		}
	}
	return nil
}

type NativeMapIntelligenceState struct {
	Version    string                           `json:"version"`
	RulesHash  string                           `json:"rules_hash"`
	Recipients []NativeMapIntelligenceRecipient `json:"recipients"`
}
type NativeMapIntelligenceRecipient struct {
	PlayerID            string              `json:"player_id"`
	NativeIdentityHash  string              `json:"native_identity_hash"`
	BirthTurn           int                 `json:"birth_turn"`
	BirthRevision       int64               `json:"birth_revision"`
	BirthSequence       int64               `json:"birth_sequence"`
	LastBeginGeneration uint64              `json:"last_begin_generation"`
	Grants              nativeMapUnitGrants `json:"grants"`
}
type NativeMapUnitGrant struct {
	UnitID      string `json:"unit_id"`
	TypeID      string `json:"type_id"`
	OwnerID     string `json:"owner_id"`
	GrantedTurn int    `json:"granted_turn"`
}
type nativeMapUnitGrants map[string]NativeMapUnitGrant

func (g *nativeMapUnitGrants) UnmarshalJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return fmt.Errorf("map intel grants require object")
	}
	next := nativeMapUnitGrants{}
	for d.More() {
		token, err = d.Token()
		if err != nil {
			return err
		}
		key := token.(string)
		if _, seen := next[key]; seen {
			return fmt.Errorf("duplicate map intel grant")
		}
		var v NativeMapUnitGrant
		if err = d.Decode(&v); err != nil {
			return err
		}
		if key != v.UnitID {
			return fmt.Errorf("map intel grant key mismatch")
		}
		next[key] = v
	}
	if _, err = d.Token(); err != nil {
		return err
	}
	*g = next
	return nil
}
func (p *NativeMapIntelligenceState) UnmarshalJSON(raw []byte) error {
	type plain NativeMapIntelligenceState
	var v plain
	if err := decodeNativeGenesisObject(raw, &v); err != nil {
		return err
	}
	*p = NativeMapIntelligenceState(v)
	return nil
}
func (p *NativeMapIntelligenceRecipient) UnmarshalJSON(raw []byte) error {
	type plain NativeMapIntelligenceRecipient
	var v plain
	if err := decodeNativeGenesisObject(raw, &v); err != nil {
		return err
	}
	*p = NativeMapIntelligenceRecipient(v)
	return nil
}
func (p *NativeMapUnitGrant) UnmarshalJSON(raw []byte) error {
	type plain NativeMapUnitGrant
	var v plain
	if err := decodeNativeGenesisObject(raw, &v); err != nil {
		return err
	}
	*p = NativeMapUnitGrant(v)
	return nil
}
func cloneNativeMapIntelligence(p *NativeMapIntelligenceState) *NativeMapIntelligenceState {
	if p == nil {
		return nil
	}
	next := *p
	next.Recipients = append([]NativeMapIntelligenceRecipient{}, p.Recipients...)
	for n := range next.Recipients {
		next.Recipients[n].Grants = nativeMapUnitGrants{}
		for key, g := range p.Recipients[n].Grants {
			next.Recipients[n].Grants[key] = g
		}
	}
	return &next
}
func nativeMapRecipient(s *State, actor string) *NativeMapIntelligenceRecipient {
	if s.NativeMapIntelligence != nil {
		for n := range s.NativeMapIntelligence.Recipients {
			if s.NativeMapIntelligence.Recipients[n].PlayerID == actor {
				return &s.NativeMapIntelligence.Recipients[n]
			}
		}
	}
	return nil
}
func initializeNativeMapIntelligence(s *State, r *rules.RuntimeRules) error {
	if r.NativeMapSharingVersion == "" {
		return nil
	}
	if s.NativeMapIntelligence != nil || s.Revision != 0 || s.EventSequence != 0 || s.Phase.Turn != 1 || s.NativeSourceTurn == nil {
		return fmt.Errorf("map intel requires genuine fresh source construction")
	}
	s.NativeMapIntelligence = &NativeMapIntelligenceState{Version: rules.NativeMapSharingVersion, RulesHash: s.Rules.ContentHash, Recipients: []NativeMapIntelligenceRecipient{}}
	for _, p := range s.Players {
		if err := initializeNativeMapRecipient(s, p.ID, r); err != nil {
			return err
		}
	}
	return nil
}
func initializeNativeMapRecipient(s *State, actor string, r *rules.RuntimeRules) error {
	if r.NativeMapSharingVersion == "" || s.NativeMapIntelligence == nil {
		return nil
	}
	if err := physicalBirthAtCurrent(*s, actor); err != nil {
		return err
	}
	birth, err := OwnNativeDiplomaticGenesis(*s, actor)
	if err != nil || birth == nil {
		return fmt.Errorf("map viewer actual source birth unavailable")
	}
	row := NativeMapIntelligenceRecipient{PlayerID: actor, NativeIdentityHash: birth.NativeIdentityHash, BirthTurn: birth.BirthTurn, BirthRevision: birth.BirthRevision, BirthSequence: birth.BirthSequence, Grants: nativeMapUnitGrants{}}
	if old := nativeMapRecipient(s, actor); old != nil {
		if old.NativeIdentityHash == row.NativeIdentityHash && old.BirthTurn == row.BirthTurn && old.BirthRevision == row.BirthRevision && old.BirthSequence == row.BirthSequence {
			return fmt.Errorf("map viewer birth already initialized")
		}
		*old = row
		return nil
	}
	s.NativeMapIntelligence.Recipients = append(s.NativeMapIntelligence.Recipients, row)
	return nil
}
func validateNativeMapIntelligence(s State) error {
	return validateNativeMapIntelligencePrepared(s, nil)
}

func validateNativeMapIntelligencePrepared(s State, prepared *stateValidationRules) error {
	p := s.NativeMapIntelligence
	if p == nil {
		shared := false
		for _, m := range s.Fog {
			if m.MapOverlays != nil {
				shared = true
				break
			}
		}
		if !shared {
			return nil
		}
	}
	r, err := validationRuntime(s, prepared, false)
	if err != nil {
		return err
	}
	if err := validateMapOverlaySnapshots(s.Fog, r); err != nil {
		return err
	}
	if p == nil {
		return nil
	}
	if r == nil || r.NativeMapSharingVersion != rules.NativeMapSharingVersion || p.Version != rules.NativeMapSharingVersion || p.RulesHash != s.Rules.ContentHash || s.NativeSourceTurn == nil || len(p.Recipients) != len(s.Players) {
		return fmt.Errorf("unbound native map intelligence")
	}
	units := map[string]Unit{}
	for _, u := range s.Units {
		units[u.ID] = u
	}
	seen := map[string]bool{}
	for _, row := range p.Recipients {
		birth, err := nativeDiplomaticGenesisFor(s, row.PlayerID, r)
		if err != nil || birth == nil || seen[row.PlayerID] || row.NativeIdentityHash != birth.NativeIdentityHash || row.BirthTurn != birth.BirthTurn || row.BirthRevision != birth.BirthRevision || row.BirthSequence != birth.BirthSequence || row.LastBeginGeneration > s.NativeSourceTurn.Generation || row.Grants == nil || len(row.Grants) > len(s.Units) {
			return fmt.Errorf("map viewer birth/frontier rebound")
		}
		seen[row.PlayerID] = true
		for key, g := range row.Grants {
			u, ok := units[key]
			d, known := r.Unit(g.TypeID)
			if !known || d.OriginalClass == nil || !d.OriginalClass.VisionStandard {
				return fmt.Errorf("map grant lacks actual Standard class")
			}
			if !ok || key != g.UnitID || u.OwnerID != g.OwnerID || u.TypeID != g.TypeID || u.InSpace || u.TransportID != "" || g.GrantedTurn < 1 || g.GrantedTurn > s.Phase.Turn {
				return fmt.Errorf("map intel lost actual lifetime invalidation")
			}
		}
	}
	return nil
}

// Real viewer BeginTurnVision only. Unlike the defective retail ring getter
// (AI083), this expires ONLY this viewer's one-turn grants, never other bits.
// Ordinary LOS is independent. Re-entry cannot expire a newly issued grant.
func BeginNativeMapUnitVision(ctx context.Context, s *State, frame NativeSourceExecutionFrame) error {
	if ctx == nil || s == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := ValidateNativeSourceExecutionFrame(*s, frame, NativeSourceStagePlayerBegin, frame.Actor()); err != nil {
		return err
	}
	r, err := runtimeRulesForState(*s)
	if err != nil {
		return err
	}
	if r.NativeSourceEventsVersion != "" {
		return ErrNativeSourceFrameUnavailable
	}
	return beginNativeMapUnitVision(ctx, s, frame.Actor(), frame.Generation(), r)
}

// BeginNativeMapUnitVisionAtCallback is the typed source-event adapter for the
// actual Player::BeginTurn -> UnitData::BeginTurnVision callsite. It expires
// only this viewer's grants and does NOT complete PlayerBegin or advance events.
func BeginNativeMapUnitVisionAtCallback(ctx context.Context, s *State, ref NativeSourceCallbackReference) error {
	return beginNativeMapUnitVisionAtCallback(ctx, s, ref, coldPlayerBeginReference)
}

func beginNativeMapUnitVisionAtCallback(ctx context.Context, s *State, ref NativeSourceCallbackReference, check playerBeginReferenceCheck) error {
	if ctx == nil || s == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := check(*s, ref); err != nil {
		return err
	}
	r, err := readOnlyRuntimeForState(*s)
	if err != nil {
		return err
	}
	return beginNativeMapUnitVision(ctx, s, ref.Actor, ref.FrameGeneration, r)
}

func beginNativeMapUnitVision(ctx context.Context, s *State, actor string, generation uint64, r *rules.RuntimeRules) error {
	if r.NativeMapSharingVersion == "" {
		return nil
	}
	row := nativeMapRecipient(s, actor)
	if row == nil {
		return fmt.Errorf("map viewer source baseline unavailable")
	}
	if row.LastBeginGeneration >= generation {
		return fmt.Errorf("map viewer begin callback replayed")
	}
	candidate := *s
	candidate.NativeMapIntelligence = cloneNativeMapIntelligence(s.NativeMapIntelligence)
	row = nativeMapRecipient(&candidate, actor)
	row.Grants = nativeMapUnitGrants{}
	row.LastBeginGeneration = generation
	if err := ctx.Err(); err != nil {
		return err
	}
	s.NativeMapIntelligence = candidate.NativeMapIntelligence
	return nil
}
func invalidateNativeMapUnit(s *State, id string) {
	// Unjoined movement/ownership/type/cargo effects can change reciprocal LOS.
	// Never reconstruct another unit's historical masks from a current census.
	invalidateNativeVisibilityHistories(s)
	removeNativeMapUnitGrants(s, id)
}
func removeNativeMapUnitGrants(s *State, id string) {
	if s.NativeMapIntelligence != nil {
		for n := range s.NativeMapIntelligence.Recipients {
			delete(s.NativeMapIntelligence.Recipients[n].Grants, id)
		}
	}
}
func invalidateNativeMapRecipient(s *State, actor string) {
	if row := nativeMapRecipient(s, actor); row != nil {
		row.Grants = nativeMapUnitGrants{}
	}
}

type NativeMapUnitIntelligence struct {
	Version     string `json:"version"`
	GrantedTurn int    `json:"granted_turn"`
	X           int    `json:"x"`
	Y           int    `json:"y"`
}

func NativeMapUnitIntelligenceFor(s State, viewer, id string) (*NativeMapUnitIntelligence, error) {
	row := nativeMapRecipient(&s, viewer)
	if s.NativeSourcePreflight || row == nil || s.NativeMapIntelligence.Version != rules.NativeMapSharingVersion || s.NativeMapIntelligence.RulesHash != s.Rules.ContentHash {
		return nil, fmt.Errorf("map intelligence unavailable")
	}
	g, ok := row.Grants[id]
	if !ok {
		return nil, fmt.Errorf("map unit not disclosed")
	}
	u, ok := unitByID(s, id)
	if !ok || u.OwnerID != g.OwnerID || u.TypeID != g.TypeID || u.InSpace || u.TransportID != "" {
		return nil, fmt.Errorf("map unit reference unavailable")
	}
	tile, ok := tileByID(s, u.TileID)
	if !ok {
		return nil, fmt.Errorf("map unit position unavailable")
	}
	return &NativeMapUnitIntelligence{Version: rules.NativeMapSharingVersion, GrantedTurn: g.GrantedTurn, X: tile.X, Y: tile.Y}, nil
}
func nativeMapTerm(kind string) bool { return kind == "offer-map" || kind == "request-map" }
func sanitizedMapMemory(m FogObservation, recipient string) FogObservation {
	// Deliberate public allowlist. Never copy private effects/queue/economy,
	// canonical identity/art, inspection timers or hidden current city state.
	return FogObservation{MapOverlays: mapOverlaySnapshot(m), PlayerID: recipient, TileID: m.TileID, Turn: m.Turn, Terrain: m.Terrain, River: copyMapValue(m.River), GoodID: copyMapValue(m.GoodID), Ruin: copyMapValue(m.Ruin), OwnerID: copyMapValue(m.OwnerID), InfluenceCityID: copyMapValue(m.InfluenceCityID), CityID: m.CityID, CityOwnerID: m.CityOwnerID, CityName: m.CityName, CityTypeID: m.CityTypeID, CityPopulation: copyMapValue(m.CityPopulation)}
}
func copyMapValue[T any](v *T) *T {
	if v == nil {
		return nil
	}
	copy := *v
	return &copy
}
func enactNativeMapTerm(s *State, p DiplomaticProposal, t DiplomaticTerm) error {
	r, err := runtimeRulesForState(*s)
	if err != nil {
		return err
	}
	if s.NativeSourcePreflight || r == nil || r.NativeMapSharingVersion != rules.NativeMapSharingVersion || s.NativeMapIntelligence == nil {
		return fmt.Errorf("actual native map sharing unavailable")
	}
	from, to := nativeTermTransferParties(p, t)
	row := nativeMapRecipient(s, to)
	if row == nil {
		return fmt.Errorf("map viewer source baseline unavailable")
	}
	rosters, err := PrepareSourcePhysicalRosters(*s)
	if err != nil {
		return err
	}
	ownSight, hisSight := MovementSight(*s, to, true), MovementSight(*s, from, true)
	theirs, mine := map[string]FogObservation{}, map[string]int{}
	for n, m := range s.Fog {
		if m.PlayerID == from {
			theirs[m.TileID] = m
		}
		if m.PlayerID == to {
			mine[m.TileID] = n
		}
	}
	overlays := map[string][]NativeMapOverlay{}
	for _, o := range s.Overlays {
		if o.Kind == "improvement" && hisSight[o.TileID] {
			overlays[o.TileID] = append(overlays[o.TileID], NativeMapOverlay{Kind: o.Kind, ImprovementID: o.ImprovementID, Complete: o.Remaining <= 0})
		}
	}
	// Source explored/current predicates, NOT newest-memory merging. No LOS is
	// created; current sender snapshots become recipient's remembered map only.
	for _, tile := range s.Tiles {
		memory, explored := theirs[tile.ID]
		if !explored && !hisSight[tile.ID] {
			continue
		}
		if ownSight[tile.ID] {
			continue
		}
		slot, recipientExplored := mine[tile.ID]
		if recipientExplored && !hisSight[tile.ID] {
			continue
		}
		if hisSight[tile.ID] {
			ruin := tile.Ruin != nil
			memory = FogObservation{MapOverlays: &NativeMapOverlaySnapshot{Version: rules.NativeMapSharingVersion, Overlays: append([]NativeMapOverlay{}, overlays[tile.ID]...)}, Ruin: &ruin, TileID: tile.ID, Turn: s.Phase.Turn, Terrain: EffectiveTerrain(*s, tile.ID), River: &tile.River, GoodID: &tile.GoodID, OwnerID: &tile.OwnerID, InfluenceCityID: &tile.InfluenceCityID}
			if city, ok := cityByTile(*s, tile.ID); ok {
				memory.CityID = city.ID
				memory.CityOwnerID = city.OwnerID
				memory.CityName = city.Name
				memory.CityTypeID = city.TypeID
				memory.CityPopulation = &city.Population
			}
		}
		shared := sanitizedMapMemory(memory, to)
		if recipientExplored {
			s.Fog[slot] = shared
		} else {
			mine[tile.ID] = len(s.Fog)
			s.Fog = append(s.Fog, shared)
		}
		ids, err := rosters.Cell(tile.ID)
		if err != nil {
			return err
		}
		for _, id := range ids {
			unit, _ := unitByID(*s, id)
			if !MovementUnitVisible(*s, from, hisSight, *unit) {
				continue
			}
			d, ok := r.Unit(unit.TypeID)
			if !ok || d.OriginalClass == nil {
				return fmt.Errorf("detected map unit Standard class unavailable")
			}
			if d.OriginalClass.VisionStandard {
				row.Grants[id] = NativeMapUnitGrant{UnitID: id, OwnerID: unit.OwnerID, TypeID: unit.TypeID, GrantedTurn: s.Phase.Turn}
				if unit.NativeVision != nil {
					viewer, known := playerByIDValue(*s, to)
					if !known || viewer.NativeIndex == nil || *viewer.NativeIndex < 0 || *viewer.NativeIndex >= 32 {
						return ErrNativeSourceFrameUnavailable
					}
					// Actual ForceVisibleDuration(viewer,1); missing old unit
					// history remains unknown, never initialized by this grant.
					index := uint(*viewer.NativeIndex)
					bit := uint32(1) << index
					unit.NativeVision.Temporary |= bit
					unit.NativeVision.Duration[(unit.NativeVision.Indices>>index)&1] |= bit
				}
			}
		}
	}
	return nil
}
func validateNativeMapIntelligenceJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		return fmt.Errorf("map state requires object")
	}
	seen := false
	for d.More() {
		token, err := d.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err = d.Decode(&value); err != nil {
			return err
		}
		name := token.(string)
		if !strings.EqualFold(name, "native_map_intelligence") {
			continue
		}
		if seen || name != "native_map_intelligence" || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("ambiguous/null map intelligence")
		}
		seen = true
	}
	return nil
}

func nativeMapUnitDisclosed(s State, viewer string, u Unit) bool {
	if s.NativeSourcePreflight || s.NativeMapIntelligence == nil || s.NativeMapIntelligence.Version != rules.NativeMapSharingVersion || s.NativeMapIntelligence.RulesHash != s.Rules.ContentHash {
		return false
	}
	row := nativeMapRecipient(&s, viewer)
	if row == nil {
		return false
	}
	g, ok := row.Grants[u.ID]
	return ok && u.TypeID == g.TypeID && u.OwnerID == g.OwnerID && u.TransportID == "" && !u.InSpace
}

// One prepared public projection, not a per-unit canonical scan or live map view.
func NativeMapUnitIntelligenceForViewer(s State, viewer string) map[string]NativeMapUnitIntelligence {
	row := nativeMapRecipient(&s, viewer)
	if s.NativeSourcePreflight || row == nil || len(row.Grants) == 0 {
		return nil
	}
	wanted := map[string]bool{}
	for _, u := range s.Units {
		if nativeMapUnitDisclosed(s, viewer, u) {
			wanted[u.TileID] = true
		}
	}
	positions := map[string][2]int{}
	for _, t := range s.Tiles {
		if wanted[t.ID] {
			positions[t.ID] = [2]int{t.X, t.Y}
		}
	}
	out := map[string]NativeMapUnitIntelligence{}
	for _, u := range s.Units {
		if nativeMapUnitDisclosed(s, viewer, u) {
			p, ok := positions[u.TileID]
			if ok {
				out[u.ID] = NativeMapUnitIntelligence{Version: rules.NativeMapSharingVersion, GrantedTurn: row.Grants[u.ID].GrantedTurn, X: p[0], Y: p[1]}
			}
		}
	}
	return out
}
