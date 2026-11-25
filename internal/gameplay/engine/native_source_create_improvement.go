package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

// PlayerEvent::CreateImprovement's Gaia notifications are not implemented by
// the paid-work body. Prove that branch is inactive before enqueuing or running.
func nativeSourceCreateImprovementInputs(s State, actor string, r *rules.RuntimeRules) error {
	if !nativeTerrainWorkEnabled(r) || !nativeGaiaProfileEnabled(r) || !nativeSourceScriptsExcludeEvent(r, "CreateImprovement") {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	n := nationForID(&s, nationForPlayer(s, actor))
	if n == nil || n.NativeEconomy == nil || n.NativeEconomy.OwnerID != actor || n.NativeEconomy.RulesHash != s.Rules.ContentHash ||
		n.NativeEconomy.TerrainWork == nil || n.NativeEconomy.Gaia == nil || validateNativeGaiaControllerState(n.NativeEconomy.Gaia) != nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	for _, object := range r.NativeWorldUnion.Objects {
		if object.ID == "ENDGAME_PROCESSING_TOWER" && n.NativeEconomy.Gaia.Towers < object.Gaia.MinNeeded {
			return nil
		}
	}
	return ErrNativeSourceTurnCallbacksUnavailable
}

func validateNativeSourceCreateImprovement(s State, event NativeSourceEvent, r *rules.RuntimeRules) error {
	if !nativeTerrainWorkEnabled(r) || r.NativePublicWorks == nil || r.NativeCellObjectsVersion != rules.NativeCellObjectsVersion ||
		!physicalBodyToken(event.SubjectID) || event.Actor != s.NativeSourceTurn.Events.SelectedActor || event.Turn != s.Phase.Turn ||
		event.PlayerRound <= 0 || !nativeSourceRoadPrioritiesDue(event.PlayerRound) || event.ImprovementSourceIndex < 1 || event.ImprovementSourceIndex > len(r.NativePublicWorks.Records) ||
		!nativePlainImprovementRecord(r.NativePublicWorks.Records[event.ImprovementSourceIndex-1]) {
		return ErrNativeSourceFrameUnavailable
	}
	if _, exists := tileByID(s, event.SubjectID); !exists {
		return ErrNativeSourceFrameUnavailable
	}
	// Placement is a tail of this actor's actual BeginTurn after WorldUnion
	// and Roads, not a generally admissible terrain command.
	row := nativeDiplomaticParticipantFor(&s, event.Actor)
	if row == nil || row.WorldUnion == nil || row.WorldUnion.LastCheck == nil {
		return ErrNativeSourceFrameUnavailable
	}
	prior := row.WorldUnion.LastCheck
	if prior.FrameTurn != event.Turn || prior.PlayerRound != event.PlayerRound || prior.Actor != event.Actor || prior.EventSerial >= event.Serial ||
		s.NativeSourceTurn.Generation < prior.FrameGeneration || s.NativeSourceTurn.Generation-prior.FrameGeneration < 2 {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}

func (s *nativeSourceResolutionSession) runNativeSourceCreateImprovement() error {
	trial, unchanged, err := s.ownedCallbackTrial()
	if err != nil {
		return err
	}
	if !trial.processing {
		return ErrNativeSourceFrameUnavailable
	}
	ref, err := CurrentNativeSourceCallbackReference(*trial.state, trial.actor, NativeSourceCallbackCreateImprovement)
	if err != nil {
		return err
	}
	event := *trial.state.NativeSourceTurn.Events.Current
	if event.Actor != ref.Actor || event.PlayerRound != ref.PlayerRound || event.SubjectID != ref.SubjectID {
		return ErrNativeSourceFrameUnavailable
	}
	if err := nativeSourceCreateImprovementInputs(*trial.state, event.Actor, trial.runtime); err != nil {
		return err
	}
	if err := trial.createNativeGovernorImprovement(event); err != nil {
		return err
	}
	return s.publishNativeSourceImprovementTrial(trial, unchanged)
}

func (trial *nativeSourceResolutionSession) createNativeGovernorImprovement(event NativeSourceEvent) error {
	s, r := trial.state, trial.runtime
	tile, exists := tileByID(*s, event.SubjectID)
	if !exists || tile.OwnerID != event.Actor || !MovementSight(*s, event.Actor, false)[tile.ID] {
		return nil // A stale target is a rejected CreateImprovement, not a debit.
	}
	city, known := cityByID(*s, tile.InfluenceCityID)
	if !known || city.OwnerID != event.Actor {
		return nil
	}
	if city.NativeEconomy == nil || city.NativeEconomy.TurnState == nil {
		return ErrNativeEconomyUnavailable
	}
	n := nationForID(s, nationForPlayer(*s, event.Actor))
	offer, allowed := nativeGovernorWorksOfferFor(r, event.ImprovementSourceIndex, tile.Terrain, n.Advances)
	if !allowed {
		return nil
	}
	budget, err := nativeGovernorWorksBudgetFor(*s, event.Actor, r)
	if err != nil {
		return err
	}
	if budget.maxEval == 0 || budget.materials-budget.reserve <= int64(offer.definition.PublicWorksCost) {
		return nil
	}
	records := nativeGovernorWorksRecords(r)
	var overlays []TileOverlay
	for _, overlay := range s.Overlays {
		if overlay.TileID == tile.ID {
			overlays = append(overlays, overlay)
		}
	}
	cell, err := nativeGovernorWorksCellAt(*s, r, tile, records, overlays)
	if err != nil {
		return err
	}
	_, cell.city = cityByTile(*s, tile.ID)
	player, _ := playerByIDValue(*s, event.Actor)
	cell.governed = nativeGovernorWorksEnabled(city, player)
	if !cell.allows(r, offer, records) {
		return nil
	}
	// The ordinary build body owns actual cost, pool allocation and debit. No
	// command/grant, supplied price, or new improvement instance is synthesized.
	if _, _, err := buildTerrainImprovement(s, event.Actor, BuildImprovementPayload{TileID: tile.ID, ImprovementID: offer.record.ID}, r); err != nil {
		return err
	}
	created := s.Overlays[len(s.Overlays)-1]
	if !nativeSourceSimpleWork(created, r) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	return InsertNativeCellTerrainImprovement(trial.ctx, s, r, tile.ID, created.ID)
}
