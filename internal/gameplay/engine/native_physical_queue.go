package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"sort"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// A frozen ordinary queued request, minted by the server after real preflight.
// No unit lifetime tokens or alternate execution cursor are stored here.
type NativeQueuedPhysicalBinding struct {
	Version            string                           `json:"version"`
	GameID             int64                            `json:"game_id"`
	PlayerID           string                           `json:"player_id"`
	RulesHash          string                           `json:"rules_hash"`
	CatalogHash        string                           `json:"catalog_hash"`
	NativeIdentityHash string                           `json:"native_identity_hash"`
	IssuedMutation     uint64                           `json:"issued_mutation"`
	CommandID          string                           `json:"command_id"`
	CommandType        string                           `json:"command_type"`
	ExecutionVersion   string                           `json:"execution_version"`
	Request            json.RawMessage                  `json:"request"`
	Units              []NativeQueuedPhysicalUnit       `json:"units"`
	Armies             []AIPhysicalArmyFact             `json:"armies"`
	Cargo              []NativeCargoUnitRoster          `json:"cargo"`
	Invalidated        *NativePhysicalQueueInvalidation `json:"invalidated,omitempty"`
}
type NativeQueuedPhysicalUnit struct {
	UnitID      string `json:"unit_id"`
	TypeID      string `json:"type_id"`
	ArmyID      string `json:"army_id"`
	TransportID string `json:"transport_id"`
	InSpace     bool   `json:"in_space"`
}
type NativePhysicalQueueInvalidation struct {
	Cause    string `json:"cause"`
	UnitID   string `json:"unit_id"`
	Mutation uint64 `json:"mutation"`
}
type nativePhysicalQueueKey struct{ actor, command string }

func (v *NativeQueuedPhysicalUnit) UnmarshalJSON(raw []byte) error {
	var x NativeQueuedPhysicalUnit
	if err := decodePhysicalOrderObject(raw, map[string]any{"unit_id": &x.UnitID, "type_id": &x.TypeID, "army_id": &x.ArmyID, "transport_id": &x.TransportID, "in_space": &x.InSpace}); err != nil {
		return err
	}
	*v = x
	return nil
}
func (v *NativePhysicalQueueInvalidation) UnmarshalJSON(raw []byte) error {
	var x NativePhysicalQueueInvalidation
	if err := decodePhysicalOrderObject(raw, map[string]any{"cause": &x.Cause, "unit_id": &x.UnitID, "mutation": &x.Mutation}); err != nil {
		return err
	}
	*v = x
	return nil
}
func (v *NativeQueuedPhysicalBinding) UnmarshalJSON(raw []byte) error {
	if len(raw) > MaxAIPhysicalBodyBytes {
		return fmt.Errorf("physical queue binding exceeds byte bound")
	}
	if err := validatePhysicalEvidenceJSONKeys(raw); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	var x NativeQueuedPhysicalBinding
	targets := map[string]any{"version": &x.Version, "game_id": &x.GameID, "player_id": &x.PlayerID, "rules_hash": &x.RulesHash, "catalog_hash": &x.CatalogHash, "native_identity_hash": &x.NativeIdentityHash, "issued_mutation": &x.IssuedMutation, "command_id": &x.CommandID, "command_type": &x.CommandType, "execution_version": &x.ExecutionVersion, "request": &x.Request, "units": &x.Units, "armies": &x.Armies, "cargo": &x.Cargo}
	if _, ok := fields["invalidated"]; ok {
		targets["invalidated"] = &x.Invalidated
	}
	if err := decodePhysicalOrderObject(raw, targets); err != nil {
		return err
	}
	if err := validateNativeQueuedPhysicalBinding(x); err != nil {
		return err
	}
	*v = x
	return nil
}
func cloneNativeQueuedPhysicalBinding(b *NativeQueuedPhysicalBinding) *NativeQueuedPhysicalBinding {
	if b == nil {
		return nil
	}
	out := *b
	out.Request = append(json.RawMessage(nil), b.Request...)
	out.Units = append([]NativeQueuedPhysicalUnit{}, b.Units...)
	out.Armies = cloneAIPhysicalArmies(b.Armies)
	out.Cargo = append([]NativeCargoUnitRoster{}, b.Cargo...)
	for i := range out.Cargo {
		out.Cargo[i].UnitIDs = append([]string{}, b.Cargo[i].UnitIDs...)
	}
	if b.Invalidated != nil {
		v := *b.Invalidated
		out.Invalidated = &v
	}
	return &out
}
func physicalExecutionVersion(kind string, rt *rules.RuntimeRules) string {
	if kind == CommandNuclearAttack && rt != nil && rt.NativeNuclearAttack != nil {
		return rules.NativeNuclearAttackVersion
	}
	return ""
}
func nativeQueuedUnit(u Unit) NativeQueuedPhysicalUnit {
	return NativeQueuedPhysicalUnit{UnitID: u.ID, TypeID: u.TypeID, ArmyID: u.ArmyID, TransportID: u.TransportID, InSpace: u.InSpace}
}
func mintNativeQueuedPhysicalBinding(state State, command Command, rt *rules.RuntimeRules) (*NativeQueuedPhysicalBinding, error) {
	if rt == nil || rt.NativePhysicalQueueVersion == "" {
		return nil, nil
	}
	version := physicalExecutionVersion(command.Type, rt)
	request, subjects, err := NormalizePhysicalCommandExecution(command.Type, command.Payload, version)
	if err != nil {
		return nil, nil
	} // Nonphysical management orders retain their old wire.
	if len(subjects.UnitIDs) == 1 && subjects.UnitIDs[0] == "" {
		return nil, nil
	}
	if _, err := PrepareSourcePhysicalRosters(state); err != nil {
		return nil, err
	}
	cursor, err := OwnNativeLifecycleCursor(state, command.ActorPlayerID)
	if err != nil || cursor == nil {
		return nil, fmt.Errorf("physical queue requires actual owner lifecycle birth: %v", err)
	}
	refs := physicalOwnReferenceClosure(&state, command.ActorPlayerID, subjects)
	b := &NativeQueuedPhysicalBinding{Version: rules.NativePhysicalQueueVersion, GameID: state.AIControl.GameID, PlayerID: command.ActorPlayerID, RulesHash: state.Rules.ContentHash, CatalogHash: state.AIControl.CatalogHash, NativeIdentityHash: cursor.Baseline.NativeIdentityHash, IssuedMutation: cursor.LastMutation, CommandID: command.ID, CommandType: command.Type, ExecutionVersion: version, Request: request, Units: []NativeQueuedPhysicalUnit{}, Armies: physicalArmyFacts(&state, command.ActorPlayerID, refs), Cargo: []NativeCargoUnitRoster{}}
	if b.Armies == nil {
		b.Armies = []AIPhysicalArmyFact{}
	}
	for _, u := range state.Units {
		if u.OwnerID == command.ActorPlayerID && refs[u.ID] {
			b.Units = append(b.Units, nativeQueuedUnit(u))
		}
	}
	sort.Slice(b.Units, func(i, j int) bool { return b.Units[i].UnitID < b.Units[j].UnitID })
	for _, c := range state.NativePhysicalOrder.Cargo {
		if refs[c.TransportUnitID] {
			b.Cargo = append(b.Cargo, NativeCargoUnitRoster{TransportUnitID: c.TransportUnitID, UnitIDs: append([]string{}, c.UnitIDs...)})
		}
	}
	if err := validateNativeQueuedPhysicalBinding(*b); err != nil {
		return nil, err
	}
	return b, nil
}
func validateNativeQueuedPhysicalBinding(b NativeQueuedPhysicalBinding) error {
	if err := validatePhysicalEvidenceJSONKeys(b.Request); err != nil {
		return err
	}
	if b.Version != rules.NativePhysicalQueueVersion || b.GameID < 1 || !physicalBodyToken(b.PlayerID) || !physicalBodyToken(b.CommandID) || !aiHashValid(b.RulesHash) || !aiHashValid(b.CatalogHash) || !aiHashValid(b.NativeIdentityHash) || b.Units == nil || len(b.Units) == 0 || len(b.Units) > MaxAIPhysicalBodyUnits || b.Armies == nil || b.Cargo == nil || len(b.Armies) > MaxAIPhysicalBodyUnits || len(b.Cargo) > MaxAIPhysicalBodyUnits {
		return fmt.Errorf("invalid physical queue binding header/cohort")
	}
	normalized, subjects, err := NormalizePhysicalCommandExecution(b.CommandType, b.Request, b.ExecutionVersion)
	if err != nil || !physicalJSONEqual(normalized, b.Request) {
		return fmt.Errorf("invalid physical queue semantic request")
	}
	units := map[string]NativeQueuedPhysicalUnit{}
	previous := ""
	for _, u := range b.Units {
		if !physicalBodyToken(u.UnitID) || u.UnitID <= previous {
			return fmt.Errorf("invalid physical queue member order")
		}
		previous = u.UnitID
		for _, id := range []string{u.TypeID, u.ArmyID, u.TransportID} {
			if id != "" && !physicalBodyToken(id) {
				return fmt.Errorf("invalid physical queue reference")
			}
		}
		units[u.UnitID] = u
	}
	for _, id := range subjects.UnitIDs {
		if _, ok := units[id]; !ok {
			return fmt.Errorf("physical queue actor absent")
		}
	}
	armies := map[string]bool{}
	previous = ""
	for _, a := range b.Armies {
		if !physicalBodyToken(a.ArmyID) || a.ArmyID <= previous || a.MemberOrderVersion != rules.OriginalArmyMemberOrderVersion || len(a.UnitIDs) == 0 || len(a.UnitIDs) > maxArmySize {
			return fmt.Errorf("invalid physical queue army")
		}
		previous = a.ArmyID
		armies[a.ArmyID] = true
		seen := map[string]bool{}
		for _, id := range a.UnitIDs {
			u, ok := units[id]
			if !ok || u.ArmyID != a.ArmyID || seen[id] {
				return fmt.Errorf("invalid physical queue army members")
			}
			seen[id] = true
		}
	}
	if b.CommandType != CommandArmyCreate {
		for _, id := range subjects.ArmyIDs {
			if !armies[id] {
				return fmt.Errorf("physical queue target army absent")
			}
		}
	}
	previous = ""
	for _, c := range b.Cargo {
		if !physicalBodyToken(c.TransportUnitID) || c.TransportUnitID <= previous || c.UnitIDs == nil || len(c.UnitIDs) > MaxAIPhysicalBodyUnits {
			return fmt.Errorf("invalid physical queue cargo")
		}
		previous = c.TransportUnitID
		if _, ok := units[c.TransportUnitID]; !ok {
			return fmt.Errorf("physical queue carrier absent")
		}
		seen := map[string]bool{}
		for _, id := range c.UnitIDs {
			u, ok := units[id]
			if !ok || u.TransportID != c.TransportUnitID || seen[id] {
				return fmt.Errorf("invalid physical queue cargo members")
			}
			seen[id] = true
		}
	}
	if b.Invalidated != nil {
		v := b.Invalidated
		switch v.Cause {
		case "removed", "owner", "type", "transport", "space", "army":
		default:
			return fmt.Errorf("invalid physical queue invalidation cause")
		}
		if !physicalBodyToken(v.UnitID) || v.Mutation <= b.IssuedMutation {
			return fmt.Errorf("invalid physical queue invalidation frontier")
		}
	}
	raw, err := json.Marshal(b)
	if err != nil || len(raw) > MaxAIPhysicalBodyBytes {
		return fmt.Errorf("physical queue binding exceeds byte bound")
	}
	return nil
}
func validateNativePhysicalQueueBindingScope(state State, b *NativeQueuedPhysicalBinding, command Command, rt *rules.RuntimeRules) error {
	if b == nil {
		return nil
	}
	if err := validateNativeQueuedPhysicalBinding(*b); err != nil {
		return err
	}
	cursor := nativeLifecycleActor(state.NativeLifecycleJournal, b.PlayerID)
	if rt == nil || rt.NativePhysicalQueueVersion != b.Version || state.AIControl == nil || b.GameID != state.AIControl.GameID || b.PlayerID != command.ActorPlayerID || b.CommandID != command.ID || b.CommandType != command.Type || b.RulesHash != state.Rules.ContentHash || b.CatalogHash != state.AIControl.CatalogHash || cursor == nil || cursor.Baseline.NativeIdentityHash != b.NativeIdentityHash || b.IssuedMutation > cursor.LastMutation || b.Invalidated != nil && b.Invalidated.Mutation > cursor.LastMutation {
		return fmt.Errorf("physical queue binding scope/birth mismatch")
	}
	version := physicalExecutionVersion(command.Type, rt)
	request, _, err := NormalizePhysicalCommandExecution(command.Type, command.Payload, version)
	if err != nil || version != b.ExecutionVersion || !physicalJSONEqual(request, b.Request) {
		return fmt.Errorf("physical queue binding request mismatch")
	}
	return nil
}
func validateNativePhysicalQueue(state State, admitted ...*rules.RuntimeRules) error {
	if len(state.Policy.Queue) == 0 {
		return nil
	}
	rt, err := nativeValidationRuntime(state, admitted)
	if err != nil {
		return err
	}
	selected := rt != nil && rt.NativePhysicalQueueVersion != ""
	for _, q := range state.Policy.Queue {
		if q.NativePhysicalBinding == nil && !selected {
			continue
		}
		c, err := decodeQueuedCommand(turns.Command{Payload: q.Payload, ActorID: q.ActorID, CommandID: q.CommandID})
		if err != nil {
			return err
		}
		if q.NativePhysicalBinding == nil {
			if _, _, err := NormalizePhysicalCommandExecution(c.Type, c.Payload, physicalExecutionVersion(c.Type, rt)); err == nil {
				return fmt.Errorf("selected physical pending entry lacks server binding")
			}
			continue
		}
		if err := validateNativePhysicalQueueBindingScope(state, q.NativePhysicalBinding, c, rt); err != nil {
			return err
		}
	}
	return nil
}

// StartNativePhysicalQueueBatch derives execution-only guards ONLY from actual
// resolved entries, after turns.Apply has removed them from the persisted queue.
func StartNativePhysicalQueueBatch(state *State, entries []turns.Command) error {
	if state.AIObservationTrace == nil {
		state.AIObservationTrace = &aiObservationTrace{}
	}
	if state.AIObservationTrace.physicalQueue != nil {
		return fmt.Errorf("physical queue batch already active")
	}
	active := map[nativePhysicalQueueKey]*NativeQueuedPhysicalBinding{}
	rt, err := runtimeRulesForState(*state)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		command, err := decodeQueuedCommand(entry)
		if err != nil {
			return err
		}
		binding, err := decodeNativePhysicalBinding(entry.NativePhysicalBinding)
		if err != nil {
			return err
		}
		if binding == nil && rt != nil && rt.NativePhysicalQueueVersion != "" {
			if _, _, err := NormalizePhysicalCommandExecution(command.Type, command.Payload, physicalExecutionVersion(command.Type, rt)); err == nil {
				return fmt.Errorf("selected physical queue entry lacks server binding")
			}
		}
		if binding == nil {
			continue
		}
		if err := validateNativePhysicalQueueBindingScope(*state, binding, command, rt); err != nil {
			return err
		}
		key := nativePhysicalQueueKey{entry.ActorID, entry.CommandID}
		if active[key] != nil {
			return fmt.Errorf("duplicate physical queue execution entry")
		}
		active[key] = cloneNativeQueuedPhysicalBinding(binding)
	}
	state.AIObservationTrace.physicalQueue = active
	return nil
}

// RetireNativePhysicalQueueEntry runs BEFORE its trial, so the body's intended
// effects cannot invalidate itself. Accepted trials retain other invalidations;
// failed trials discard their deep-owned mechanics, callbacks, RNG and guards.
func RetireNativePhysicalQueueEntry(state *State, entry turns.Command) (bool, error) {
	if state.AIObservationTrace == nil {
		return false, fmt.Errorf("physical queue batch absent")
	}
	key := nativePhysicalQueueKey{entry.ActorID, entry.CommandID}
	b := state.AIObservationTrace.physicalQueue[key]
	if len(entry.NativePhysicalBinding) == 0 {
		if b != nil {
			return false, fmt.Errorf("physical queue execution binding stripped")
		}
		return false, nil
	}
	if b == nil {
		return false, fmt.Errorf("physical queue execution entry missing")
	}
	delete(state.AIObservationTrace.physicalQueue, key)
	if b.Invalidated != nil {
		return true, nil
	}
	// Recheck exact reference fields/cohorts as defense in depth, not as a
	// replacement for mutation invalidation (same-ID reuse cannot be inferred).
	for _, ref := range b.Units {
		u, ok := unitByID(*state, ref.UnitID)
		if !ok || u.OwnerID != b.PlayerID || nativeQueuedUnit(*u) != ref {
			return true, nil
		}
	}
	refs := map[string]bool{}
	for _, u := range b.Units {
		refs[u.UnitID] = true
	}
	armies := physicalArmyFacts(state, b.PlayerID, refs)
	if armies == nil {
		armies = []AIPhysicalArmyFact{}
	}
	if !reflect.DeepEqual(armies, b.Armies) {
		return true, nil
	}
	for _, c := range b.Cargo {
		n, ok := physicalCargoRow(state.NativePhysicalOrder, c.TransportUnitID)
		if !ok || !reflect.DeepEqual(state.NativePhysicalOrder.Cargo[n].UnitIDs, c.UnitIDs) {
			return true, nil
		}
	}
	return false, nil
}
func cloneNativePhysicalQueueBatch(in map[nativePhysicalQueueKey]*NativeQueuedPhysicalBinding) map[nativePhysicalQueueKey]*NativeQueuedPhysicalBinding {
	if in == nil {
		return nil
	}
	out := make(map[nativePhysicalQueueKey]*NativeQueuedPhysicalBinding, len(in))
	for key, b := range in {
		out[key] = cloneNativeQueuedPhysicalBinding(b)
	}
	return out
}
func invalidateNativePhysicalQueue(state *State, before Unit, after *Unit) error {
	cause := ""
	switch {
	case after == nil:
		cause = "removed"
	case before.OwnerID != after.OwnerID:
		cause = "owner"
	case before.TypeID != after.TypeID:
		cause = "type"
	case before.TransportID != after.TransportID:
		cause = "transport"
	case before.InSpace != after.InSpace:
		cause = "space"
	case before.ArmyID != after.ArmyID:
		cause = "army"
	default:
		return nil
	}
	invalidate := func(b *NativeQueuedPhysicalBinding) error {
		if b == nil || b.Invalidated != nil {
			return nil
		}
		touches := false
		for _, u := range b.Units {
			if u.UnitID == before.ID {
				touches = true
				break
			}
		}
		if !touches && b.PlayerID == before.OwnerID {
			for _, a := range b.Armies {
				if a.ArmyID == before.ArmyID || after != nil && a.ArmyID == after.ArmyID {
					touches = true
					break
				}
			}
		}
		// A future create alias also cannot acquire an unrelated earlier group.
		if !touches && b.CommandType == CommandArmyCreate && after != nil && after.OwnerID == b.PlayerID && after.ArmyID != "" {
			var p armyCreatePayload
			if json.Unmarshal(b.Request, &p) == nil && p.ArmyID == after.ArmyID {
				touches = true
			}
		}
		if !touches {
			return nil
		}
		cursor := nativeLifecycleActor(state.NativeLifecycleJournal, b.PlayerID)
		if cursor == nil || cursor.LastMutation == math.MaxUint64 {
			return fmt.Errorf("physical queue invalidation frontier unavailable")
		}
		b.Invalidated = &NativePhysicalQueueInvalidation{Cause: cause, UnitID: before.ID, Mutation: cursor.LastMutation + 1}
		return nil
	}
	for i := range state.Policy.Queue {
		if err := invalidate(state.Policy.Queue[i].NativePhysicalBinding); err != nil {
			return err
		}
	}
	if state.AIObservationTrace != nil {
		for _, b := range state.AIObservationTrace.physicalQueue {
			if err := invalidate(b); err != nil {
				return err
			}
		}
	}
	return nil
}
func marshalNativePhysicalBinding(b *NativeQueuedPhysicalBinding) json.RawMessage {
	if b == nil {
		return nil
	}
	raw, _ := json.Marshal(b)
	return raw
}
func decodeNativePhysicalBinding(raw json.RawMessage) (*NativeQueuedPhysicalBinding, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil, fmt.Errorf("null physical queue binding")
	}
	var b NativeQueuedPhysicalBinding
	err := json.Unmarshal(raw, &b)
	return &b, err
}
