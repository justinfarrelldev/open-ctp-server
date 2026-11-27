package engine

import (
	"context"
	"errors"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// GaiaController::CanBuildTowers(false) -> terrainutil_CanPlayerBuild420.
// This is OWN static record/advance eligibility, not a tile candidate, material
// affordability, permission, or evidence that a processing tower was built.
func nativeCanBuildGaiaTowers(ctx context.Context, s State, actor string, r *rules.RuntimeRules) (bool, bool, error) {
	if ctx == nil {
		return false, false, ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return false, false, err
	}
	if r == nil || r.NativeWorldUnion == nil || r.NativeWorldUnion.GaiaTowers == nil {
		return false, false, nil
	}
	binding := r.NativeWorldUnion.GaiaTowers
	if !binding.RecordPresent {
		return false, true, nil
	}
	if r.NativePublicWorks == nil || r.NativePublicWorks.Version != rules.NativePublicWorksVersion {
		return false, false, nil
	}
	nation := nationForID(&s, nationForPlayer(s, actor))
	if nation == nil {
		return false, false, ErrNativePublicWorksEffectUnknown
	}
	var record *rules.NativePublicWorksRecord
	for n := range r.NativePublicWorks.Records {
		if r.NativePublicWorks.Records[n].ID == binding.ImprovementID {
			record = &r.NativePublicWorks.Records[n]
			break
		}
	}
	if record == nil || record.TerraformTerrain != "" {
		return false, false, nil
	}
	unknown := false
	for _, terrain := range r.Movement.Terrains {
		if err := ctx.Err(); err != nil {
			return false, false, err
		}
		effect, exists := r.NativePublicWorks.Effect(record.ID, terrain.ID)
		if !exists {
			continue
		}
		if effect.EnableAdvance == "" {
			unknown = true
			continue
		}
		if !containsString(nation.Advances, effect.EnableAdvance) {
			continue
		}
		obsolete := false
		for _, advance := range effect.ObsoleteAdvances {
			if containsString(nation.Advances, advance) {
				obsolete = true
				break
			}
		}
		if !obsolete {
			return true, true, nil
		}
	}
	return false, !unknown, nil
}

// Keep Gaia's tower branch separate. The ordinary PlaceTileImprovements
// branch can enqueue paid plain work, but never builds inline.
func (session *nativeSourceResolutionSession) checkGaiaPlacement() (bool, error) {
	if err := session.check(); err != nil {
		return false, err
	}
	s := session.state
	ref, _, err := session.callbackDispatchAdmission().inputReference(session, NativeSourceCallbackBeginGaia)
	if err != nil {
		return false, err
	}
	if err := validateNativeDiplomaticParticipants(*s); err != nil {
		return false, err
	}
	row := nativeDiplomaticParticipantFor(s, session.actor)
	if row == nil || row.WorldUnion == nil || row.WorldUnion.LastCheck == nil {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	prior := row.WorldUnion.LastCheck
	if prior.FrameTurn != ref.FrameTurn || prior.Actor != ref.Actor || prior.EventActor != ref.EventActor || prior.EventSerial != ref.EventSerial || prior.PlayerRound != ref.PlayerRound || prior.ParticipantInvocation != ref.ParticipantInvocation || prior.FrameGeneration > math.MaxUint64-2 || prior.FrameGeneration+2 != ref.FrameGeneration {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	player, known := playerByIDValue(*s, session.actor)
	if !known {
		return false, ErrNativeSourceFrameUnavailable
	}
	buildTowers := false
	if player.Controller == ControllerAI {
		canBuild, known, err := nativeCanBuildGaiaTowers(session.ctx, *s, session.actor, session.runtime)
		if err != nil || !known {
			return false, err
		}
		buildTowers = canBuild
	}
	if !buildTowers && !nativeSourceRoadPrioritiesDue(ref.PlayerRound) {
		candidate := *s
		if err := session.callbackDispatchAdmission().ordinal(&candidate, NativeSourceCallbackBeginReadiness); err != nil {
			return false, err
		}
		if err := session.pollContext(); err != nil {
			return false, err
		}
		s.NativeSourceTurn = candidate.NativeSourceTurn
		return true, nil
	}
	trial, unchanged, err := session.ownedCallbackTrial()
	if err != nil {
		return false, err
	}
	if err := ValidateNativeSourceCallbackReference(*trial.state, ref, NativeSourceCallbackBeginGaia, session.actor); err != nil {
		return false, err
	}
	var events []NativeSourceEvent
	if buildTowers {
		events, err = nativeSourceEndgameWorks(trial.ctx, *trial.state, trial.actor, ref.PlayerRound, trial.runtime)
	} else {
		events, err = nativeSourceTilePlacement(trial.ctx, *trial.state, trial.actor, trial.runtime)
	}
	if err != nil {
		if errors.Is(err, ErrNativeEconomyUnavailable) {
			return false, nil
		}
		return false, err
	}
	if len(events) != 0 {
		if err := nativeSourceCreateImprovementInputs(*trial.state, trial.actor, trial.runtime); err != nil {
			return false, err
		}
		if !nativeSourcePlayerScriptsExclude(trial.runtime, "BeginTurnImprovements") ||
			!nativeSourceScriptsExcludeEvent(trial.runtime, "ImprovementAddTurn") || !nativeSourceScriptsExcludeEvent(trial.runtime, "ImprovementComplete") {
			return false, ErrNativeSourceTurnCallbacksUnavailable
		}
		// Even when reached in the Research body continuation this is part
		// of the genuine still-current BeginTurn handler, not a nested drain.
		trial.processing = true
		if err := trial.insertBatch(nativeSourceTail, events); err != nil {
			return false, err
		}
	}
	if err := session.callbackDispatchAdmission().ordinal(trial.state, NativeSourceCallbackBeginReadiness); err != nil {
		return false, err
	}
	if err := unchanged(); err != nil {
		return false, err
	}
	s.NativeSourceTurn = trial.state.NativeSourceTurn
	return true, nil
}
