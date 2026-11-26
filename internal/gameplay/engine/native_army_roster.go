package engine

import (
	"errors"
	"fmt"
	"sort"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

var ErrNativeArmyRosterUnknown = errors.New("native actor army roster unavailable")

// Distinct Player.m_all_armies ARRAY order only. Army.UnitIDs remains the sole
// member authority. Record keys sort; ArmyIDs preserve actual append/DelIndex.
type NativeActorArmyRoster struct {
	PlayerID string   `json:"player_id"`
	ArmyIDs  []string `json:"army_ids"`
}
type NativeArmyRosterState struct {
	Version     string                  `json:"version"`
	RulesHash   string                  `json:"rules_hash"`
	CatalogHash string                  `json:"catalog_hash"`
	Actors      []NativeActorArmyRoster `json:"actors"`
}

func (r *NativeActorArmyRoster) UnmarshalJSON(raw []byte) error {
	var v NativeActorArmyRoster
	if err := decodePhysicalOrderObject(raw, map[string]any{"player_id": &v.PlayerID, "army_ids": &v.ArmyIDs}); err != nil {
		return err
	}
	*r = v
	return nil
}
func (r *NativeArmyRosterState) UnmarshalJSON(raw []byte) error {
	var v NativeArmyRosterState
	if err := decodePhysicalOrderObject(raw, map[string]any{"version": &v.Version, "rules_hash": &v.RulesHash, "catalog_hash": &v.CatalogHash, "actors": &v.Actors}); err != nil {
		return err
	}
	*r = v
	return nil
}
func cloneNativeArmyRoster(r *NativeArmyRosterState) *NativeArmyRosterState {
	if r == nil {
		return nil
	}
	v := *r
	v.Actors = append([]NativeActorArmyRoster{}, r.Actors...)
	for i := range v.Actors {
		v.Actors[i].ArmyIDs = append([]string{}, r.Actors[i].ArmyIDs...)
	}
	return &v
}
func nativeActorArmyRow(r *NativeArmyRosterState, actor string) (int, bool) {
	if r == nil {
		return 0, false
	}
	i := sort.Search(len(r.Actors), func(i int) bool { return r.Actors[i].PlayerID >= actor })
	return i, i < len(r.Actors) && r.Actors[i].PlayerID == actor
}
func nativeArmyRosterEnabled(state *State) (bool, error) {
	if state == nil {
		return false, ErrNativeArmyRosterUnknown
	}
	rt, err := readOnlyRuntimeForState(*state)
	if err != nil {
		return false, err
	}
	return nativeArmyRosterEnabledWithRuntime(state, rt)
}
func nativeArmyRosterEnabledWithRuntime(state *State, rt *rules.RuntimeRules) (bool, error) {
	if state == nil {
		return false, ErrNativeArmyRosterUnknown
	}
	if rt == nil || rt.NativeArmyRosterVersion == "" {
		if state.NativeArmyRoster != nil {
			return false, ErrNativeArmyRosterUnknown
		}
		return false, nil
	}
	if rt.NativeArmyRosterVersion != rules.NativeArmyRosterVersion || state.NativeArmyRoster == nil || state.NativeArmyRoster.Version != rules.NativeArmyRosterVersion || state.NativePhysicalOrder == nil || state.NativeArmyRoster.RulesHash != state.Rules.ContentHash || state.AIControl == nil || state.NativeArmyRoster.CatalogHash != state.AIControl.CatalogHash {
		return false, ErrNativeArmyRosterUnknown
	}
	return true, nil
}
func InitializeNativeArmyRoster(state *State) error {
	if state == nil || state.NativeArmyRoster != nil || state.Revision != 0 || state.EventSequence != 0 || state.Phase.Turn != 1 || len(state.Units) != 0 || len(state.Armies) != 0 || state.NativePhysicalOrder == nil {
		return fmt.Errorf("native army roster requires actual fresh empty pre-unit constructor")
	}
	rt, err := runtimeRulesForState(*state)
	if err != nil {
		return err
	}
	if rt == nil || rt.NativeArmyRosterVersion != rules.NativeArmyRosterVersion {
		return ErrNativeArmyRosterUnknown
	}
	if err := validateNativePhysicalOrder(*state); err != nil {
		return err
	}
	r := &NativeArmyRosterState{Version: rules.NativeArmyRosterVersion, RulesHash: state.Rules.ContentHash, CatalogHash: state.AIControl.CatalogHash, Actors: []NativeActorArmyRoster{}}
	for _, p := range state.Players {
		if err := physicalBirthAtCurrent(*state, p.ID); err != nil {
			return err
		}
		r.Actors = append(r.Actors, NativeActorArmyRoster{PlayerID: p.ID, ArmyIDs: []string{}})
	}
	sort.Slice(r.Actors, func(i, j int) bool { return r.Actors[i].PlayerID < r.Actors[j].PlayerID })
	state.NativeArmyRoster = r
	return nil
}
func RegisterNativeArmyRosterActorBirth(state *State, actor string) error {
	if enabled, err := nativeArmyRosterEnabled(state); err != nil || !enabled {
		return ErrNativeArmyRosterUnknown
	}
	if err := physicalBirthAtCurrent(*state, actor); err != nil {
		return err
	}
	if _, ok := physicalActorRow(state.NativePhysicalOrder, actor); !ok {
		return ErrNativePhysicalOrderUnknown
	}
	if _, ok := nativeActorArmyRow(state.NativeArmyRoster, actor); ok {
		return fmt.Errorf("source actor army birth already recorded")
	}
	for _, a := range state.Armies {
		if a.OwnerID == actor {
			return fmt.Errorf("source army birth cannot hydrate existing armies")
		}
	}
	state.NativeArmyRoster.Actors = append(state.NativeArmyRoster.Actors, NativeActorArmyRoster{PlayerID: actor, ArmyIDs: []string{}})
	sort.Slice(state.NativeArmyRoster.Actors, func(i, j int) bool {
		return state.NativeArmyRoster.Actors[i].PlayerID < state.NativeArmyRoster.Actors[j].PlayerID
	})
	return nil
}
func validateNativeArmyRoster(state State, admitted ...*rules.RuntimeRules) error {
	if state.NativeArmyRoster == nil {
		for _, army := range state.Armies {
			if army.NativeOrders != nil {
				return fmt.Errorf("source army orders lack selected actual roster")
			}
		}
		return nil
	}
	runtime, err := nativeValidationRuntime(state, admitted)
	if err != nil {
		return err
	}
	if _, err := nativeArmyRosterEnabledWithRuntime(&state, runtime); err != nil {
		return err
	}
	r := state.NativeArmyRoster
	if r.Actors == nil || len(r.Actors) > len(state.Players) {
		return fmt.Errorf("invalid source actor army roster bounds")
	}
	units := make(map[string]Unit, len(state.Units))
	for _, u := range state.Units {
		if _, duplicate := units[u.ID]; duplicate {
			return fmt.Errorf("duplicate actual source unit")
		}
		units[u.ID] = u
	}
	members := make(map[string]bool, len(state.Units))
	armies := map[string]Army{}
	for _, a := range state.Armies {
		if a.NativeOrders != nil && (runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || !nativeArmyOrdersKnownEmpty(a)) {
			return fmt.Errorf("unbound source army order history")
		}
		if a.NativeBegin != nil && (runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || a.NativeBegin.Version != nativeArmyBeginVersion) {
			return fmt.Errorf("unbound source army flag history")
		}
		if _, dup := armies[a.ID]; dup {
			return fmt.Errorf("duplicate canonical source army")
		}
		armies[a.ID] = a
		if len(a.UnitIDs) == 0 || len(a.UnitIDs) > maxArmySize {
			return fmt.Errorf("invalid sole source army member bounds")
		}
		for _, id := range a.UnitIDs {
			u, present := units[id]
			if !present || members[id] || u.OwnerID != a.OwnerID || u.ArmyID != a.ID || u.TransportID != "" {
				return fmt.Errorf("source army sole member closure mismatch")
			}
			if a.NativeBegin != nil && a.NativeBegin.LaunchTileID != "" && !sourceOrbitalMember(state, u, &a) {
				return fmt.Errorf("source orbital position lacks traveling singleton")
			}
			members[id] = true
		}
	}
	seen := map[string]bool{}
	actors := map[string]bool{}
	previous := ""
	for _, row := range r.Actors {
		if !physicalBodyToken(row.PlayerID) || row.PlayerID <= previous || row.ArmyIDs == nil || len(row.ArmyIDs) > MaxAIPhysicalBodyUnits {
			return fmt.Errorf("invalid source army actor record")
		}
		previous = row.PlayerID
		if _, ok := physicalActorRow(state.NativePhysicalOrder, row.PlayerID); !ok {
			return ErrNativeArmyRosterUnknown
		}
		actors[row.PlayerID] = true
		for _, id := range row.ArmyIDs {
			a, ok := armies[id]
			if !physicalBodyToken(id) || !ok || a.OwnerID != row.PlayerID || seen[id] || len(a.UnitIDs) == 0 || a.MemberOrderVersion != rules.OriginalArmyMemberOrderVersion {
				return fmt.Errorf("source actor army closure mismatch")
			}
			seen[id] = true
		}
	}
	for _, row := range state.NativePhysicalOrder.Actors {
		if !actors[row.PlayerID] {
			return fmt.Errorf("actual source army actor birth missing")
		}
	}
	if len(seen) != len(armies) {
		return fmt.Errorf("canonical army absent from source actor array")
	}
	traders, err := nativeTraderMembership(state)
	if err != nil {
		return err
	}
	for _, u := range state.Units {
		if traders[u.ID] != "" {
			if u.ArmyID != "" || members[u.ID] {
				return fmt.Errorf("trader duplicated as army resource")
			}
			continue
		}
		if u.TransportID == "" && (u.ArmyID == "" || !seen[u.ArmyID] || !members[u.ID]) {
			return fmt.Errorf("source independent unit lacks actual canonical army")
		}
		if u.TransportID != "" && u.ArmyID != "" {
			return fmt.Errorf("source cargo retained independent army")
		}
	}
	return nil
}

type SourceActorArmyRosterReader struct{ roster *NativeArmyRosterState }

func PrepareSourceActorArmyRosters(state State) (*SourceActorArmyRosterReader, error) {
	if _, err := PrepareSourcePhysicalRosters(state); err != nil {
		return nil, err
	}
	if enabled, err := nativeArmyRosterEnabled(&state); err != nil || !enabled {
		return nil, ErrNativeArmyRosterUnknown
	}
	if err := validateNativeArmyRoster(state); err != nil {
		return nil, err
	}
	return &SourceActorArmyRosterReader{roster: state.NativeArmyRoster}, nil
}
func (r *SourceActorArmyRosterReader) Actor(actor string) ([]string, error) {
	if r == nil {
		return nil, ErrNativeArmyRosterUnknown
	}
	i, ok := nativeActorArmyRow(r.roster, actor)
	if !ok {
		return nil, ErrNativeArmyRosterUnknown
	}
	return append([]string{}, r.roster.Actors[i].ArmyIDs...), nil
}
func SourceActorArmyRoster(state State, actor string) ([]string, error) {
	r, err := PrepareSourceActorArmyRosters(state)
	if err != nil {
		return nil, err
	}
	return r.Actor(actor)
}

// Actual Player::AddArmy/RemoveArmy callsites only, including temporary empty
// creation before member insertion. No getter/normalization creates metadata.
func nativeArmyAppended(state *State, id string) error {
	enabled, err := nativeArmyRosterEnabled(state)
	if err != nil || !enabled {
		return err
	}
	a, ok := armyByID(state, id)
	if !ok {
		return fmt.Errorf("actual appended army absent")
	}
	i, ok := nativeActorArmyRow(state.NativeArmyRoster, a.OwnerID)
	if !ok {
		return ErrNativeArmyRosterUnknown
	}
	for _, row := range state.NativeArmyRoster.Actors {
		if containsString(row.ArmyIDs, id) {
			return fmt.Errorf("actual army append already recorded")
		}
	}
	runtime, err := runtimeRulesForState(*state)
	if err != nil {
		return err
	}
	if runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion {
		if a.NativeBegin != nil {
			return fmt.Errorf("source army birth cannot import existing flag history")
		}
		a.NativeBegin = &NativeArmyBeginFlags{Version: nativeArmyBeginVersion}
		if a.NativeOrders != nil {
			return fmt.Errorf("source army birth cannot import existing orders")
		}
		if state.NativeSourceTurn != nil && state.NativeSourceTurn.Events == nil && state.NativeSourceTurn.Generation == 1 && state.NativeSourceTurn.Stage == NativeSourceStagePlayerBegin && state.Revision == 0 && state.EventSequence == 0 && state.Phase.Turn == 1 && state.AIObservationTrace == nil {
			if err := physicalBirthAtCurrent(*state, a.OwnerID); err != nil {
				return err
			}
			a.NativeOrders = &NativeArmyOrders{Version: nativeArmyOrdersVersion, Empty: true}
		}
	}
	if err := registerNativeStartupArmyAgent(state, id, runtime); err != nil {
		return err
	}
	state.NativeArmyRoster.Actors[i].ArmyIDs = append(state.NativeArmyRoster.Actors[i].ArmyIDs, id)
	return nil
}
func nativeArmyRemoving(state *State, id string) error {
	enabled, err := nativeArmyRosterEnabled(state)
	if err != nil || !enabled {
		return err
	}
	a, ok := armyByID(state, id)
	if !ok {
		return fmt.Errorf("actual removed army absent")
	}
	i, ok := nativeActorArmyRow(state.NativeArmyRoster, a.OwnerID)
	if !ok || !containsString(state.NativeArmyRoster.Actors[i].ArmyIDs, id) {
		return ErrNativeArmyRosterUnknown
	}
	state.NativeArmyRoster.Actors[i].ArmyIDs = physicalStableDelete(state.NativeArmyRoster.Actors[i].ArmyIDs, id)
	invalidateNativeSourceSquadKnowledge(state, a.OwnerID)
	return nil
}
