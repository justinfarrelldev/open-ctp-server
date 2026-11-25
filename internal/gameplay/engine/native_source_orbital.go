package engine

import (
	"context"
	"errors"
)

var errReentryCityLost = errors.New("orbital reentry destination lost")

func sourceOrbitalMember(s State, u Unit, a *Army) bool {
	if !nativeSingletonMember(u, a) || a.NativeBegin == nil || a.NativeBegin.Version != nativeArmyBeginVersion || !a.NativeBegin.InSpace || !u.InSpace || u.TileID != "" || u.TransportID != "" || u.ReentryTileID == "" || u.ReentryTurns < 0 || unitSpaceLaunchTurns(&u) < 1 || u.ReentryTurns > unitSpaceLaunchTurns(&u) {
		return false
	}
	_, ok := tileByID(s, a.NativeBegin.LaunchTileID)
	return ok
}
func knownSourceOrbit(s State, u Unit) bool {
	a, _ := armyByID(&s, u.ArmyID)
	return sourceOrbitalMember(s, u, a)
}

// ArmyData retains m_pos at launch. A source getter may read that position
// without making the army an occupant, a defender, or a movement target.
func sourceArmyPosition(s State, u Unit, a *Army) (string, error) {
	if physicalOnMap(u) {
		return u.TileID, nil
	}
	if sourceOrbitalMember(s, u, a) {
		return a.NativeBegin.LaunchTileID, nil
	}
	return "", ErrNativeArmyRosterUnknown
}

// ArmyData::BeginTurn schedules Reentry immediately after the due army.
// The caller owns a private trial. A full destination retries on the next
// begin; missing city requires KillUnit callbacks, not a successful landing.
func advanceSourceOrbitalArmy(ctx context.Context, s *State, a *Army) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(a.UnitIDs) != 1 {
		return ErrNativeSourceFrameUnavailable
	}
	u, ok := unitByID(*s, a.UnitIDs[0])
	if !ok || !sourceOrbitalMember(*s, *u, a) {
		return ErrNativeSourceFrameUnavailable
	}
	if u.ReentryTurns > 1 {
		u.ReentryTurns--
		return nil
	}
	city, ok := cityByTile(*s, u.ReentryTileID)
	if !ok || city.OwnerID != u.OwnerID {
		return errReentryCityLost
	}
	u.ReentryTurns = 0
	if unitsOnTileCount(*s, u.ReentryTileID) >= maxArmySize {
		return nil
	}
	before := *u
	u.TileID, u.ReentryTileID, u.InSpace = u.ReentryTileID, "", false
	a.NativeBegin.InSpace, a.NativeBegin.LaunchTileID = false, ""
	return nativePhysicalUnitMutated(ctx, s, before, nil, true)
}

// The lost-city branch queues KillUnit(UNKNOWN,-1). Only join it when the
// normal death kernel and the pre-existing idle agent are both available.
func (s *nativeSourceResolutionSession) killFailedReentry(a *Army, ref NativeSourceCallbackReference) error {
	if !nativeMaterialEnabled(s.runtime) || !nativeSourceScriptsExcludeEvent(s.runtime, "KillUnit") || s.state.NativeSourceTurn.Scheduler == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	p, ok := playerByIDValue(*s.state, s.actor)
	if !ok || p.NativeIndex == nil || *p.NativeIndex < 0 || *p.NativeIndex >= len(s.state.NativeSourceTurn.Scheduler.Slots) {
		return ErrNativeSourceFrameUnavailable
	}
	index := *p.NativeIndex
	work := cloneNativeSourceSchedulerWork(s.state.NativeSourceTurn.Scheduler.Slots[index].Work)
	id, armyID := a.UnitIDs[0], a.ID
	if err := retireIdleSingletonAgent(work, armyID, id, ref); err != nil {
		return err
	}
	if err := removeUnitAndCargoContext(s.ctx, s.state, id, NativeUnitDeathUnknown, "", s.runtime); err != nil {
		return err
	}
	if _, live := armyByID(s.state, armyID); live {
		return ErrNativeSourceFrameUnavailable
	}
	s.state.NativeSourceTurn.Scheduler.Slots[index].Work = work
	return nil
}
