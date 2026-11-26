package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const nativeArmyIDPrefix = "native-army:"

type nativeArmyMintKey struct{ unit, role string }

func copyNativeArmyMints(in map[nativeArmyMintKey]uint64) map[nativeArmyMintKey]uint64 {
	if in == nil {
		return nil
	}
	out := make(map[nativeArmyMintKey]uint64, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
func beginNativeArmyBody(state *State, command Command, rt *rules.RuntimeRules, sourceOptions ...Sources) error {
	if rt == nil || rt.NativeArmyRosterVersion == "" {
		return nil
	}
	if enabled, err := nativeArmyRosterEnabled(state); err != nil || !enabled {
		return ErrNativeArmyRosterUnknown
	}
	if state.AIObservationTrace == nil {
		state.AIObservationTrace = &aiObservationTrace{}
	}
	state.AIObservationTrace.nativeArmyCommandID = command.ID
	matched := false
	if len(sourceOptions) == 1 {
		var err error
		if a := sourceOptions[0].nativeParticipantProgress; a != nil && a.strategicOpportunity != nil {
			matched = true // already checked at the ordinary body boundary
		} else if a != nil && a.refuelOffer != nil && command.Type == CommandMoveUnit {
			err = validateNativeSourceRefuelMoveAdmission(*state, command, rt, sourceOptions[0])
			matched = err == nil
		} else if command.Type == CommandBombard && isNativeSourceBombardSubmission(&command) {
			err = validateNativeSourceBombardAdmission(*state, command, rt, sourceOptions[0])
			matched = err == nil
		} else if command.Type == CommandMoveUnit {
			var task *NativeSourceMatchingTask
			task, err = nativeSourceMatchedMoveAdmission(*state, command, sourceOptions[0])
			matched = task != nil
		} else {
			matched, err = nativeSourceMatchedFoundingAdmission(*state, command, rt, sourceOptions[0])
		}
		matched = matched || nativeSourceCellCombatOwnsOrders(command, rt, sourceOptions[0])
		if err != nil {
			return err
		}
	}
	if !matched {
		invalidateNativeArmyOrdersForBody(state, command, rt)
	}
	return nil
}

// IDs are object identities, NOT source order or historical permission proofs.
// Include the actual original execution frontier, not just reusable caller IDs.
func nativeSingletonArmyID(state *State, u Unit, role string) (string, nativeArmyMintKey, uint64, error) {
	if enabled, err := nativeArmyRosterEnabled(state); err != nil || !enabled {
		return "", nativeArmyMintKey{}, 0, ErrNativeArmyRosterUnknown
	}
	if _, ok := nativeActorArmyRow(state.NativeArmyRoster, u.OwnerID); !ok {
		return "", nativeArmyMintKey{}, 0, ErrNativeArmyRosterUnknown
	}
	if _, ok := physicalActorRow(state.NativePhysicalOrder, u.OwnerID); !ok {
		return "", nativeArmyMintKey{}, 0, ErrNativePhysicalOrderUnknown
	}
	key := nativeArmyMintKey{u.ID, role}
	count := uint64(0)
	command := ""
	if state.AIObservationTrace != nil {
		count = state.AIObservationTrace.nativeArmyMints[key]
		if !strings.HasPrefix(role, "unit-append:") {
			command = state.AIObservationTrace.nativeArmyCommandID
		}
	}
	if count == ^uint64(0) {
		return "", key, 0, fmt.Errorf("native army callback occurrence exhausted")
	}
	mutation := uint64(0)
	if c := nativeLifecycleActor(state.NativeLifecycleJournal, u.OwnerID); c != nil {
		mutation = c.LastMutation
	}
	data := struct {
		Domain                                     string
		GameID                                     int64
		Rules, Catalog, Actor, Unit, Role, Command string
		Revision, Sequence                         int64
		Mutation, Occurrence                       uint64
	}{"ctp2-actual-army-object-v1", state.AIControl.GameID, state.Rules.ContentHash, state.AIControl.CatalogHash, u.OwnerID, u.ID, role, command, state.Revision, state.EventSequence, mutation, count}
	raw, _ := json.Marshal(data)
	hash := sha256.Sum256(raw)
	id := nativeArmyIDPrefix + hex.EncodeToString(hash[:])
	if armyExists(*state, id) {
		return "", key, 0, fmt.Errorf("actual native army identity collision")
	}
	return id, key, count + 1, nil
}
func nativeArmyAppendSeed(state *State, unit Unit, supplied []string) (string, error) {
	if len(supplied) > 1 {
		return "", fmt.Errorf("multiple actual unit birth seeds")
	}
	if len(supplied) == 1 {
		if !physicalBodyToken(supplied[0]) {
			return "", fmt.Errorf("missing actual source unit birth seed")
		}
		return supplied[0], nil
	}
	// Only an actual participant constructor may use its actual append slot.
	if err := physicalBirthAtCurrent(*state, unit.OwnerID); err != nil {
		return "", fmt.Errorf("source unit append requires actual birth callback seed")
	}
	i, ok := physicalActorRow(state.NativePhysicalOrder, unit.OwnerID)
	if !ok {
		return "", ErrNativePhysicalOrderUnknown
	}
	return "participant-append:" + strconv.Itoa(len(state.NativePhysicalOrder.Actors[i].UnitIDs)), nil
}

func createNativeSingletonArmy(state *State, unitID, role string) error {
	enabled, err := nativeArmyRosterEnabled(state)
	if err != nil || !enabled {
		return err
	}
	u, ok := unitByID(*state, unitID)
	if !ok || u.TransportID != "" || u.ArmyID != "" {
		return fmt.Errorf("actual singleton birth requires detached independent unit")
	}
	id, key, count, err := nativeSingletonArmyID(state, *u, role)
	if err != nil {
		return err
	}
	// Actual Player::GetNewArmy/AddArmy precedes this real member insert.
	state.Armies = append(state.Armies, Army{ID: id, OwnerID: u.OwnerID, MemberOrderVersion: rules.OriginalArmyMemberOrderVersion, UnitIDs: []string{}})
	if err := nativeArmyAppended(state, id); err != nil {
		return err
	}
	before := *u
	n := len(state.Armies) - 1
	state.Armies[n].UnitIDs = append(state.Armies[n].UnitIDs, u.ID)
	u.ArmyID = id
	if err := recordNativeLifecycleGroup(state, before, nil); err != nil {
		return err
	}
	// Genuine initial appends already have unique source append slots and no
	// running command. Do not manufacture a command trace during construction:
	// the actual initial cohort is captured once after all starter appends.
	if state.AIObservationTrace == nil && strings.HasPrefix(role, "unit-append:participant-append:") {
		if err := physicalBirthAtCurrent(*state, u.OwnerID); err == nil {
			return nil
		}
	}
	if state.AIObservationTrace == nil {
		state.AIObservationTrace = &aiObservationTrace{}
	}
	if state.AIObservationTrace.nativeArmyMints == nil {
		state.AIObservationTrace.nativeArmyMints = map[nativeArmyMintKey]uint64{}
	}
	state.AIObservationTrace.nativeArmyMints[key] = count
	return nil
}
func nativeSingletonSource(state *State, u Unit) bool {
	a, ok := armyByID(state, u.ArmyID)
	return ok && nativeSingletonMember(u, a)
}
func nativeSingletonMember(u Unit, a *Army) bool {
	return a != nil && a.ID == u.ArmyID && a.OwnerID == u.OwnerID && len(a.UnitIDs) == 1 && a.UnitIDs[0] == u.ID
}
func nativeArmyRequestAllowed(state *State, id string) error {
	enabled, err := nativeArmyRosterEnabled(state)
	if err != nil {
		return err
	}
	if enabled && strings.HasPrefix(id, nativeArmyIDPrefix) {
		return fmt.Errorf("army identity uses server-reserved namespace")
	}
	return nil
}
