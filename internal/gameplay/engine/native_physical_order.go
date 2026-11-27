package engine

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

var ErrNativePhysicalOrderUnknown = errors.New("native physical roster unavailable")

type NativeActorUnitRoster struct {
	PlayerID string   `json:"player_id"`
	UnitIDs  []string `json:"unit_ids"`
}
type NativeCellUnitRoster struct {
	TileID  string   `json:"tile_id"`
	UnitIDs []string `json:"unit_ids"`
}
type NativeCargoUnitRoster struct {
	TransportUnitID string   `json:"transport_unit_id"`
	UnitIDs         []string `json:"unit_ids"`
}

// Record keys are canonical sorted. UnitIDs are source mutable-array order:
// append, stable deletion, and physical leave/reenter append, never ID sorting.
// This is ordinary physical authority for ALL controllers, not an AI journal.
type NativePhysicalOrderState struct {
	Version     string                  `json:"version"`
	RulesHash   string                  `json:"rules_hash"`
	CatalogHash string                  `json:"catalog_hash"`
	Actors      []NativeActorUnitRoster `json:"actors"`
	Cells       []NativeCellUnitRoster  `json:"cells"`
	Cargo       []NativeCargoUnitRoster `json:"cargo"`
}
type OwnNativePhysicalOrderObservation struct {
	GameID      int64    `json:"game_id"`
	Revision    int64    `json:"revision"`
	Sequence    int64    `json:"sequence"`
	Turn        int      `json:"turn"`
	Version     string   `json:"version"`
	PlayerID    string   `json:"player_id"`
	RulesHash   string   `json:"rules_hash"`
	CatalogHash string   `json:"catalog_hash"`
	UnitIDs     []string `json:"unit_ids"`
	// Sorted record keys are transport only, not Player.m_all_armies chronology.
	Armies []AIPhysicalArmyFact `json:"armies"`
	// Only owned members, NEVER a completeness/foreign-absence claim for a cell.
	Cells []NativeCellUnitRoster  `json:"cells"`
	Cargo []NativeCargoUnitRoster `json:"cargo"`
}

func decodePhysicalOrderObject(raw []byte, fields map[string]any) error {
	if len(raw) > 64<<20 {
		return fmt.Errorf("physical roster encoding exceeds bound")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return fmt.Errorf("physical roster requires object")
	}
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return err
		}
		target, known := fields[key.(string)]
		if !known {
			return fmt.Errorf("unknown/duplicate physical roster field")
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("null physical roster field")
		}
		if err := json.Unmarshal(value, target); err != nil {
			return err
		}
		delete(fields, key.(string))
	}
	if _, err := d.Token(); err != nil {
		return err
	}
	if len(fields) != 0 {
		return fmt.Errorf("missing physical roster field")
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("trailing physical roster encoding")
	}
	return nil
}
func (x *NativePhysicalOrderState) UnmarshalJSON(raw []byte) error {
	var v NativePhysicalOrderState
	if err := decodePhysicalOrderObject(raw, map[string]any{"version": &v.Version, "rules_hash": &v.RulesHash, "catalog_hash": &v.CatalogHash, "actors": &v.Actors, "cells": &v.Cells, "cargo": &v.Cargo}); err != nil {
		return err
	}
	*x = v
	return nil
}
func (x *NativeActorUnitRoster) UnmarshalJSON(raw []byte) error {
	var v NativeActorUnitRoster
	if err := decodePhysicalOrderObject(raw, map[string]any{"player_id": &v.PlayerID, "unit_ids": &v.UnitIDs}); err != nil {
		return err
	}
	*x = v
	return nil
}
func (x *NativeCellUnitRoster) UnmarshalJSON(raw []byte) error {
	var v NativeCellUnitRoster
	if err := decodePhysicalOrderObject(raw, map[string]any{"tile_id": &v.TileID, "unit_ids": &v.UnitIDs}); err != nil {
		return err
	}
	*x = v
	return nil
}
func (x *NativeCargoUnitRoster) UnmarshalJSON(raw []byte) error {
	var v NativeCargoUnitRoster
	if err := decodePhysicalOrderObject(raw, map[string]any{"transport_unit_id": &v.TransportUnitID, "unit_ids": &v.UnitIDs}); err != nil {
		return err
	}
	*x = v
	return nil
}
func cloneNativePhysicalOrder(p *NativePhysicalOrderState) *NativePhysicalOrderState {
	if p == nil {
		return nil
	}
	copy := *p
	copy.Actors = append([]NativeActorUnitRoster{}, p.Actors...)
	copy.Cells = append([]NativeCellUnitRoster{}, p.Cells...)
	copy.Cargo = append([]NativeCargoUnitRoster{}, p.Cargo...)
	for n := range copy.Actors {
		copy.Actors[n].UnitIDs = append([]string{}, copy.Actors[n].UnitIDs...)
	}
	for n := range copy.Cells {
		copy.Cells[n].UnitIDs = append([]string{}, copy.Cells[n].UnitIDs...)
	}
	for n := range copy.Cargo {
		copy.Cargo[n].UnitIDs = append([]string{}, copy.Cargo[n].UnitIDs...)
	}
	return &copy
}
func physicalBirthAtCurrent(state State, actor string) error {
	birth, err := OwnNativeDiplomaticGenesis(state, actor)
	if err != nil {
		return err
	}
	if birth == nil || birth.BirthTurn != state.Phase.Turn || birth.BirthRevision != state.Revision || birth.BirthSequence != state.EventSequence {
		return fmt.Errorf("physical roster requires actual current canonical participant birth")
	}
	return nil
}
func InitializeNativePhysicalOrder(state *State) error {
	if state == nil || state.NativePhysicalOrder != nil || state.Revision != 0 || state.EventSequence != 0 || state.Phase.Turn != 1 || len(state.Units) != 0 || len(state.Armies) != 0 || state.AIControl == nil || len(state.AIControl.Players) != 0 || state.AIObservationTrace != nil || len(state.Players) == 0 {
		return fmt.Errorf("physical roster requires genuine EMPTY fresh construction before appends")
	}
	rt, err := runtimeRulesForState(*state)
	if err != nil {
		return err
	}
	if rt == nil || rt.NativePhysicalOrderVersion != rules.NativePhysicalOrderVersion {
		return ErrNativePhysicalOrderUnknown
	}
	if err := validateNativeDiplomaticGenesis(*state); err != nil {
		return err
	}
	p := &NativePhysicalOrderState{Version: rules.NativePhysicalOrderVersion, RulesHash: state.Rules.ContentHash, CatalogHash: state.AIControl.CatalogHash, Actors: []NativeActorUnitRoster{}, Cells: []NativeCellUnitRoster{}, Cargo: []NativeCargoUnitRoster{}}
	for _, actor := range state.Players {
		if err := physicalBirthAtCurrent(*state, actor.ID); err != nil {
			return err
		}
		p.Actors = append(p.Actors, NativeActorUnitRoster{PlayerID: actor.ID, UnitIDs: []string{}})
	}
	sort.Slice(p.Actors, func(i, j int) bool { return p.Actors[i].PlayerID < p.Actors[j].PlayerID })
	state.NativePhysicalOrder = p
	return nil
}
func RegisterNativePhysicalActorBirth(state *State, actor string) error {
	if state == nil || state.NativePhysicalOrder == nil {
		return ErrNativePhysicalOrderUnknown
	}
	if err := physicalOrderHeader(*state); err != nil {
		return err
	}
	if err := physicalBirthAtCurrent(*state, actor); err != nil {
		return err
	}
	p := state.NativePhysicalOrder
	if _, known := physicalActorRow(p, actor); known {
		return fmt.Errorf("physical actor roster already initialized")
	}
	for _, unit := range state.Units {
		if unit.OwnerID == actor {
			return fmt.Errorf("late physical actor must precede actual append")
		}
	}
	p.Actors = append(p.Actors, NativeActorUnitRoster{PlayerID: actor, UnitIDs: []string{}})
	sort.Slice(p.Actors, func(i, j int) bool { return p.Actors[i].PlayerID < p.Actors[j].PlayerID })
	return nil
}
func physicalActorRow(p *NativePhysicalOrderState, id string) (int, bool) {
	n := sort.Search(len(p.Actors), func(n int) bool { return p.Actors[n].PlayerID >= id })
	return n, n < len(p.Actors) && p.Actors[n].PlayerID == id
}
func physicalCellRow(p *NativePhysicalOrderState, id string) (int, bool) {
	n := sort.Search(len(p.Cells), func(n int) bool { return p.Cells[n].TileID >= id })
	return n, n < len(p.Cells) && p.Cells[n].TileID == id
}
func physicalCargoRow(p *NativePhysicalOrderState, id string) (int, bool) {
	n := sort.Search(len(p.Cargo), func(n int) bool { return p.Cargo[n].TransportUnitID >= id })
	return n, n < len(p.Cargo) && p.Cargo[n].TransportUnitID == id
}
func physicalOrderHeader(state State) error {
	p := state.NativePhysicalOrder
	if p == nil || p.Version != rules.NativePhysicalOrderVersion || p.RulesHash != state.Rules.ContentHash || state.AIControl == nil || p.CatalogHash != state.AIControl.CatalogHash {
		return ErrNativePhysicalOrderUnknown
	}
	return nil
}

// Sparse physical rosters name only occupied cells. A matching ID proves
// membership even on unsorted input. On a miss, index the actual tiles once:
// ordering is a speed hint, never a requirement on an untrusted caller.
type physicalTileMembership struct {
	tiles    []Tile
	dense    bool
	cursor   int
	fallback map[string]bool
}

func physicalRosterTiles(tiles []Tile, cells int) physicalTileMembership {
	// For a dense ordered roster, merge the two lists in one forward pass.
	return physicalTileMembership{tiles: tiles, dense: cells > len(tiles)/8}
}

func (m *physicalTileMembership) has(id string) bool {
	if m.fallback == nil {
		var i int
		if m.dense {
			for m.cursor < len(m.tiles) && m.tiles[m.cursor].ID < id {
				m.cursor++
			}
			i = m.cursor
		} else {
			i = sort.Search(len(m.tiles), func(i int) bool { return m.tiles[i].ID >= id })
		}
		if i < len(m.tiles) && m.tiles[i].ID == id {
			return true
		}
		m.fallback = make(map[string]bool, len(m.tiles))
		for i := range m.tiles {
			m.fallback[m.tiles[i].ID] = true
		}
	}
	return m.fallback[id]
}

func validateNativePhysicalOrder(state State, admitted ...*rules.RuntimeRules) error {
	if state.NativePhysicalOrderError != nil {
		return state.NativePhysicalOrderError
	}
	// Optional nil is UNKNOWN during actual participant construction, not an
	// initialized empty authority. Source getters, append hooks and execution gate it.
	if state.NativePhysicalOrder == nil {
		return nil
	}
	rt, err := nativeValidationRuntime(state, admitted)
	if err != nil {
		return err
	}
	if rt == nil || rt.NativePhysicalOrderVersion == "" {
		if state.NativePhysicalOrder != nil {
			return fmt.Errorf("physical roster lacks explicit pinned profile")
		}
		return nil
	}
	if err := validateNativeTradePool(state, rt); err != nil {
		return err
	}
	if err := physicalOrderHeader(state); err != nil {
		return err
	}
	p := state.NativePhysicalOrder
	if p.Actors == nil || p.Cells == nil || p.Cargo == nil || len(p.Actors) > len(state.Players) || len(p.Cells) > len(state.Tiles) || len(p.Cargo) > len(state.Units) {
		return fmt.Errorf("physical roster bounds/required arrays invalid")
	}
	units := make(map[string]Unit, len(state.Units))
	tiles := physicalRosterTiles(state.Tiles, len(p.Cells))
	for _, u := range state.Units {
		if _, dup := units[u.ID]; dup {
			return fmt.Errorf("duplicate actual physical unit")
		}
		units[u.ID] = u
	}
	actors := map[string]bool{}
	owned := map[string]bool{}
	placed := map[string]bool{}
	loaded := map[string]bool{}
	carriers := map[string]bool{}
	last := ""
	for _, row := range p.Actors {
		if !physicalBodyToken(row.PlayerID) || row.PlayerID <= last || row.UnitIDs == nil {
			return fmt.Errorf("invalid physical actor roster key/array")
		}
		last = row.PlayerID
		birth, err := nativeDiplomaticGenesisFor(state, row.PlayerID, rt)
		if err != nil || birth == nil {
			return fmt.Errorf("physical actor lacks actual genesis")
		}
		actors[row.PlayerID] = true
		for _, id := range row.UnitIDs {
			u, known := units[id]
			if !known || !physicalBodyToken(id) || owned[id] || u.OwnerID != row.PlayerID {
				return fmt.Errorf("physical actor membership mismatch")
			}
			owned[id] = true
		}
	}
	last = ""
	for _, row := range p.Cells {
		if !tiles.has(row.TileID) || row.TileID <= last || row.UnitIDs == nil || len(row.UnitIDs) > maxArmySize {
			return fmt.Errorf("invalid physical cell roster key/array/capacity")
		}
		last = row.TileID
		for _, id := range row.UnitIDs {
			u, known := units[id]
			if !known || placed[id] || u.TileID != row.TileID || u.TransportID != "" || u.InSpace {
				return fmt.Errorf("physical cell membership mismatch")
			}
			placed[id] = true
		}
	}
	last = ""
	for _, row := range p.Cargo {
		carrier, known := units[row.TransportUnitID]
		if !known || carrier.CargoCapacity < 1 || row.TransportUnitID <= last || row.UnitIDs == nil || len(row.UnitIDs) > carrier.CargoCapacity {
			return fmt.Errorf("invalid physical cargo roster/carrier")
		}
		last = row.TransportUnitID
		carriers[row.TransportUnitID] = true
		for _, id := range row.UnitIDs {
			u, known := units[id]
			if !known || loaded[id] || u.TransportID != carrier.ID || u.OwnerID != carrier.OwnerID || u.TileID != "" || u.InSpace || id == carrier.ID {
				return fmt.Errorf("physical cargo membership mismatch")
			}
			loaded[id] = true
		}
	}
	done := map[string]bool{}
	for _, unit := range state.Units {
		path := []string{}
		visiting := map[string]bool{}
		id := unit.ID
		for id != "" && !done[id] {
			if visiting[id] {
				return fmt.Errorf("cyclic actual physical transport membership")
			}
			visiting[id] = true
			path = append(path, id)
			id = units[id].TransportID
		}
		for _, id := range path {
			done[id] = true
		}
	}
	for _, player := range state.Players {
		identity, err := nativeIdentityFor(state, player.ID, rt)
		if err != nil {
			return err
		}
		if identity != nil && !actors[player.ID] {
			return fmt.Errorf("actual native actor missing physical roster birth")
		}
	}
	for _, army := range state.Armies {
		if army.MemberOrderVersion != rules.OriginalArmyMemberOrderVersion {
			return fmt.Errorf("physical army lacks actual source member order")
		}
	}
	traders, err := nativeTraderMembership(state)
	if err != nil {
		return err
	}
	for _, u := range state.Units {
		if nativeTradeEnabled(rt) && traders[u.ID] != "" {
			if owned[u.ID] || placed[u.ID] || loaded[u.ID] || carriers[u.ID] {
				return fmt.Errorf("trader duplicated in ordinary physical arrays")
			}
			continue
		}
		if !owned[u.ID] || !actors[u.OwnerID] || u.TransportID != "" && !loaded[u.ID] || u.TransportID == "" && !u.InSpace && !placed[u.ID] || u.CargoCapacity > 0 && !carriers[u.ID] {
			return fmt.Errorf("actual unit missing from physical membership authority")
		}
	}
	return nil
}

// Source getters return owned slices. Batch mechanics should prepare once rather
// than repeatedly validating/indexing an entire canonical world.
type SourcePhysicalRosterReader struct {
	order *NativePhysicalOrderState
	tiles map[string]bool
}

func PrepareSourcePhysicalRosters(state State) (*SourcePhysicalRosterReader, error) {
	if err := validateNativePhysicalOrder(state); err != nil {
		return nil, err
	}
	if state.NativePhysicalOrder == nil {
		return nil, ErrNativePhysicalOrderUnknown
	}
	r := &SourcePhysicalRosterReader{order: state.NativePhysicalOrder, tiles: make(map[string]bool, len(state.Tiles))}
	for _, tile := range state.Tiles {
		r.tiles[tile.ID] = true
	}
	return r, nil
}
func (r *SourcePhysicalRosterReader) Actor(actor string) ([]string, error) {
	if r == nil || r.order == nil {
		return nil, ErrNativePhysicalOrderUnknown
	}
	n, known := physicalActorRow(r.order, actor)
	if !known {
		return nil, ErrNativePhysicalOrderUnknown
	}
	return append([]string{}, r.order.Actors[n].UnitIDs...), nil
}
func (r *SourcePhysicalRosterReader) Cell(tile string) ([]string, error) {
	if r == nil || !r.tiles[tile] {
		return nil, ErrNativePhysicalOrderUnknown
	}
	n, known := physicalCellRow(r.order, tile)
	if !known {
		return []string{}, nil
	}
	return append([]string{}, r.order.Cells[n].UnitIDs...), nil
}
func (r *SourcePhysicalRosterReader) Cargo(carrier string) ([]string, error) {
	if r == nil {
		return nil, ErrNativePhysicalOrderUnknown
	}
	n, known := physicalCargoRow(r.order, carrier)
	if !known {
		return nil, ErrNativePhysicalOrderUnknown
	}
	return append([]string{}, r.order.Cargo[n].UnitIDs...), nil
}
func SourceActorUnitRoster(state State, actor string) ([]string, error) {
	return sourceActorUnitRoster(state, actor, nil)
}

// The cell getter needs a tile index. An actor read needs only the physical
// order itself, but must still reject an invalid cell anywhere in that order.
func sourceActorUnitRoster(state State, actor string, admitted *rules.RuntimeRules) ([]string, error) {
	if err := validateNativePhysicalOrder(state, admitted); err != nil {
		return nil, err
	}
	reader := SourcePhysicalRosterReader{order: state.NativePhysicalOrder}
	return reader.Actor(actor)
}
func SourceCellUnitRoster(state State, tile string) ([]string, error) {
	r, err := PrepareSourcePhysicalRosters(state)
	if err != nil {
		return nil, err
	}
	return r.Cell(tile)
}
func SourceCargoUnitRoster(state State, carrier string) ([]string, error) {
	r, err := PrepareSourcePhysicalRosters(state)
	if err != nil {
		return nil, err
	}
	return r.Cargo(carrier)
}
func OwnNativePhysicalOrder(state State, actor string) (*OwnNativePhysicalOrderObservation, error) {
	r, err := PrepareSourcePhysicalRosters(state)
	if err != nil {
		return nil, err
	}
	ids, err := r.Actor(actor)
	if err != nil {
		return nil, err
	}
	owned := map[string]bool{}
	for _, id := range ids {
		owned[id] = true
	}
	p := state.NativePhysicalOrder
	out := &OwnNativePhysicalOrderObservation{GameID: state.AIControl.GameID, Revision: state.Revision, Sequence: state.EventSequence, Turn: state.Phase.Turn, Version: p.Version, PlayerID: actor, RulesHash: p.RulesHash, CatalogHash: p.CatalogHash, UnitIDs: ids, Cells: []NativeCellUnitRoster{}, Cargo: []NativeCargoUnitRoster{}}
	out.Armies = physicalArmyFacts(&state, actor, owned)
	if out.Armies == nil {
		out.Armies = []AIPhysicalArmyFact{}
	}
	for _, row := range p.Cells {
		members := []string{}
		for _, id := range row.UnitIDs {
			if owned[id] {
				members = append(members, id)
			}
		}
		if len(members) > 0 {
			out.Cells = append(out.Cells, NativeCellUnitRoster{TileID: row.TileID, UnitIDs: members})
		}
	}
	for _, row := range p.Cargo {
		if owned[row.TransportUnitID] {
			out.Cargo = append(out.Cargo, NativeCargoUnitRoster{TransportUnitID: row.TransportUnitID, UnitIDs: append([]string{}, row.UnitIDs...)})
		}
	}
	return out, nil
}

func validateNativePhysicalOrderStateJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	if _, err := d.Token(); err != nil {
		return err
	}
	seen := map[string]bool{}
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return err
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return err
		}
		name := strings.ToLower(key.(string))
		if name != "native_physical_order" && name != "native_observer_lifecycle" && name != "native_lifecycle_journal" && name != "native_army_roster" {
			continue
		}
		if name == "native_army_roster" && key != "native_army_roster" || seen[name] || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("duplicate/null native physical/lifecycle metadata")
		}
		seen[name] = true
	}
	return nil
}

func (i *Inspector) OwnNativePhysicalOrder(actor string) (*OwnNativePhysicalOrderObservation, error) {
	if i == nil {
		return nil, ErrNativePhysicalOrderUnknown
	}
	return OwnNativePhysicalOrder(i.state, actor)
}
