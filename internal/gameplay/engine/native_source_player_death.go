package engine

import (
	"fmt"
	"slices"
	"sort"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const sourceConquestVictory = "bloodlust_conquest"

// Player::StartDeath marks the player during the actual loss body. The owner
// stays in the canonical identity tables after RemoveDeadPlayers, like retail's
// g_deadPlayer: prior receipts, civilization and score/strength are historical.
type NativePlayerDeath struct {
	KillerID    string                         `json:"killer_id,omitempty"`
	LostAssetID string                         `json:"lost_asset_id"`
	LostCity    bool                           `json:"lost_city"`
	Turn        int                            `json:"turn"`
	Generation  uint64                         `json:"generation"`
	Removed     *NativeSourceCallbackReference `json:"removed,omitempty"`
}

func (p *NativePlayerDeath) UnmarshalJSON(raw []byte) error {
	type plain NativePlayerDeath
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	if !physicalBodyToken(next.LostAssetID) || next.Turn < 1 || next.Generation == 0 {
		return ErrNativeSourceFrameUnavailable
	}
	*p = NativePlayerDeath(next)
	return nil
}

func nativePlayerDeath(n *Nation) *NativePlayerDeath {
	if n == nil || n.NativeEconomy == nil {
		return nil
	}
	return n.NativeEconomy.PlayerDeath
}

// Called only after a real city/ordinary unit leaves its physical owner list.
// An unfounded player is alive with even one unit; a founded player is dead
// after the last city even if units remain. Never infer death at load or End.
func recordNativePlayerAssetLoss(s *State, r *rules.RuntimeRules, owner, killer, asset string, city bool) {
	n := nationForID(s, nationForPlayer(*s, owner))
	if r == nil || r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || isBarbarianPlayer(*s, owner) || n == nil || nativePlayerDeath(n) != nil {
		return
	}
	if n.NativeEconomy == nil || n.NativeEconomy.CityOrder == nil || len(n.NativeEconomy.CityOrder.IDs) != 0 {
		return
	}
	h := s.NativeSourceTurn
	p, known := playerByIDValue(*s, owner)
	if !known || p.NativeIndex == nil || *p.NativeIndex <= 0 || p.Lifecycle != PlayerActive || h == nil || h.Events == nil || n.NativeEconomy.CapitalIdentity == nil || s.NativePhysicalOrder == nil {
		invalidateNativeScoreAfterAssetLoss(s, owner)
		return
	}
	row, known := physicalActorRow(s.NativePhysicalOrder, owner)
	if !known {
		noteNativePhysicalMutation(s, ErrNativePhysicalOrderUnknown)
		return
	}
	if n.NativeEconomy.CapitalIdentity.FirstCity && len(s.NativePhysicalOrder.Actors[row].UnitIDs) != 0 {
		return
	}
	if !nativeSourceScriptsExcludeEvent(r, "KillPlayer") || !nativeSourcePresentationMessagesMatch(r, map[string][]string{
		"75playerdefeated":   nativeSourceSLICTokens(`Text(ID_PLAYER_DEFEATED);Show();MessageType("CIVILIZATION");`),
		"76playerdefeatedby": nativeSourceSLICTokens(`Text(ID_PLAYER_DEFEATED_BY);Show();MessageType("CIVILIZATION");`),
		"77youlose":          nativeSourceSLICTokens(`Text(ID_YOU_LOSE);Show();MessageType("CIVILIZATION");`),
	}, false) {
		noteNativePhysicalMutation(s, ErrNativeSourceTurnCallbacksUnavailable)
		return
	}
	if killer == owner {
		killer = "" // StartDeath does not credit self-conquest.
	}
	if killer != "" {
		other, known := playerByIDValue(*s, killer)
		if !known || other.Lifecycle != PlayerActive {
			noteNativePhysicalMutation(s, ErrNativeSourceFrameUnavailable)
			return
		}
	}
	n.NativeEconomy = cloneNativeNationEconomy(n.NativeEconomy)
	n.NativeEconomy.PlayerDeath = &NativePlayerDeath{KillerID: killer, LostAssetID: asset, LostCity: city, Turn: h.Turn, Generation: h.Generation}
	if h.StopPlayer != nil && *h.StopPlayer == int32(*p.NativeIndex) {
		order := s.Phase.ActivePlayerOrder
		at := slices.Index(order, owner)
		if at < 0 {
			noteNativePhysicalMutation(s, ErrNativeSourceFrameUnavailable)
			return
		}
		for i := 1; i < len(order); i++ {
			next, ok := playerByIDValue(*s, order[(at+i)%len(order)])
			if ok && next.NativeIndex != nil && next.Lifecycle == PlayerActive && nativePlayerDeath(nationForID(s, next.NationID)) == nil {
				stop := int32(*next.NativeIndex)
				h.StopPlayer = &stop
				break
			}
		}
	}
	// StartDeath retires live construction handles immediately, not on the next PASS.
	if err := removeDeadPlayerTerrainWork(s, owner); err != nil {
		noteNativePhysicalMutation(s, err)
		return
	}
	// CheckConquerFeat uses the defeated player's lifetime maximum, not the
	// current roster. The headless body drains the award at this loss boundary.
	if feat, known := r.Feat("FEAT_CONQUERED_BY_FORCE"); killer != "" && known && feat.MinimumCivSize > 0 && n.MaxCityCount >= feat.MinimumCivSize {
		if !nativeSourceScriptsExcludeEvent(r, "AccomplishFeat") {
			noteNativePhysicalMutation(s, ErrNativeSourceTurnCallbacksUnavailable)
			return
		}
		if conqueror := nationForID(s, nationForPlayer(*s, killer)); conqueror != nil {
			applyRuntimeFeat(s, conqueror, feat)
		}
	}
}

// EndTurn first disposes of real dead players in ascending original slot order.
// This must run inside the admitted PASS trial, before ChooseNextActivePlayer.
// policyNext is only a provisional eligible slot from before removal.
func (s *nativeSourceResolutionSession) removeNativeSourceDeadPlayers(scope nativeSourceCallbackScope, policyNext string) (string, error) {
	if !scope.isEndCallback(s, NativeSourceCallbackRemoveDeadPlayers) {
		return "", ErrNativeSourceFrameUnavailable
	}
	ref := scope.ref
	var dead []Player
	for _, p := range s.state.Players {
		if d := nativePlayerDeath(nationForID(s.state, p.NationID)); d != nil && d.Removed == nil {
			dead = append(dead, p)
		}
	}
	if len(dead) == 0 {
		return policyNext, nil
	}
	if !s.processing {
		return "", fmt.Errorf("source death outside EndTurn: %w", ErrNativeSourceTurnCallbacksUnavailable)
	}
	sort.Slice(dead, func(i, j int) bool { return *dead[i].NativeIndex < *dead[j].NativeIndex })
	for _, p := range dead {
		if err := s.retireNativeSourcePlayer(ref, p); err != nil {
			return "", fmt.Errorf("source RemoveDeadPlayers slot %d: %w", *p.NativeIndex, err)
		}
	}
	state := s.state
	order := state.Phase.ActivePlayerOrder
	// Update the policy projection only now. If policy pointed at a player we
	// removed, continue through the same canonical order to the next live slot.
	nextAt := slices.Index(order, policyNext)
	if nextAt < 0 {
		return "", ErrNativeSourceTurnCallbacksUnavailable
	}
	next := ""
	for i := range order {
		candidate, known := playerByIDValue(*state, order[(nextAt+i)%len(order)])
		if known && candidate.Lifecycle == PlayerActive {
			next = candidate.ID
			break
		}
	}
	state.Phase.ActivePlayerOrder = slices.DeleteFunc(order, func(id string) bool {
		p, known := playerByIDValue(*state, id)
		return !known || p.Lifecycle != PlayerActive
	})
	state.Phase.ActivePlayerIndex = slices.Index(state.Phase.ActivePlayerOrder, next)
	if state.Phase.ActivePlayerIndex < 0 {
		return "", ErrNativeSourceTurnCallbacksUnavailable
	}
	if state.Policy.Deadline != nil {
		state.Policy.Deadline.PlayerID = next
	}
	if winner := nativeSourceSoleSurvivor(*state); winner != "" && slices.Contains(s.runtime.VictoryEvaluatorIDs(), sourceConquestVictory) {
		endGame(state, winner, sourceConquestVictory)
	} else if state.Phase.Mode == turns.ModeSimultaneous || state.Phase.Mode == turns.ModeHybrid {
		pruneRetiredPlanningWork(state)
	}
	attachAIWork(state, Command{})
	return next, nil
}

// Retiring a participant cancels its own outstanding intents, not those
// of an unrelated live country. Split hybrid components when their only
// connecting opponent was removed; never open a new conflict subturn.
func pruneRetiredPlanningWork(s *State) {
	live := make(map[string]bool, len(s.Phase.ActivePlayerOrder))
	for _, id := range s.Phase.ActivePlayerOrder {
		live[id] = true
	}
	s.Policy.EarlyEnds = slices.DeleteFunc(s.Policy.EarlyEnds, func(id string) bool { return !live[id] })
	s.Policy.Queue = slices.DeleteFunc(s.Policy.Queue, func(q TurnPolicyCommand) bool {
		return !live[q.ActorID] || q.TargetPlayerID != "" && !live[q.TargetPlayerID]
	})
	s.Policy.Wars = slices.DeleteFunc(s.Policy.Wars, func(w TurnPolicyWar) bool { return !live[w.A] || !live[w.B] })
	if len(s.Policy.Components) == 0 {
		return
	}
	var components [][]string
	policy := s.AsTurnPolicyState()
	for _, previous := range s.Policy.Components {
		var edges []turns.War
		for _, w := range s.Policy.Wars {
			if slices.Contains(previous, w.A) && slices.Contains(previous, w.B) {
				edges = append(edges, turns.War{A: w.A, B: w.B})
			}
		}
		policy.Wars = edges
		components = append(components, policy.WarComponents()...)
	}
	s.Policy.Components = components
}

func (s *nativeSourceResolutionSession) retireNativeSourcePlayer(ref NativeSourceCallbackReference, p Player) error {
	state := s.state
	cities, err := SourceActorCityRoster(*state, p.ID)
	if err != nil || len(cities) != 0 {
		return ErrNativeSourceFrameUnavailable
	}
	units, err := SourceActorUnitRoster(*state, p.ID)
	if err != nil {
		return err
	}
	if len(units) != 0 {
		armyIDs, err := SourceActorArmyRoster(*state, p.ID)
		if err != nil {
			return err
		}
		for ai := len(armyIDs) - 1; ai >= 0; ai-- {
			army, known := armyByID(state, armyIDs[ai])
			if !known {
				continue // Cargo can belong to an army just removed with its carrier.
			}
			members := append([]string(nil), army.UnitIDs...)
			for i := len(members) - 1; i >= 0; i-- {
				if _, known := unitByID(*state, members[i]); known {
					if err := killNativeUnitInTrial(s.ctx, state, members[i], NativeUnitDeathNoMaterialSupport, "", s.runtime); err != nil {
						return err
					}
				}
			}
		}
	}
	if nativeTradeEnabled(s.runtime) {
		traders, err := SourceActorTraderRoster(*state, p.ID)
		if err != nil {
			return err
		}
		for i := len(traders) - 1; i >= 0; i-- {
			if err := killNativeUnitInTrial(s.ctx, state, traders[i], NativeUnitDeathNoMaterialSupport, "", s.runtime); err != nil {
				return err
			}
		}
	}
	if nationHasAssets(*state, p) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	for i := range state.Tiles {
		if state.Tiles[i].OwnerID == p.ID {
			state.Tiles[i].OwnerID, state.Tiles[i].InfluenceCityID = "", ""
		}
	}
	for i := range state.Cities {
		city := &state.Cities[i]
		if city.ConvertedToPlayerID == p.ID {
			city.ConvertedToPlayerID, city.ConvertedBy = "", ""
		}
		if cityFranchiseOwnerID(*city) == p.ID && city.NativeEconomy != nil && city.NativeEconomy.TurnState != nil {
			city.NativeEconomy.TurnState.FranchiseTurns = 0
		}
		city.Effects = slices.DeleteFunc(city.Effects, func(e Effect) bool { return e.Kind == EffectFranchise && e.ID == "franchise:"+p.ID })
	}
	invalidateNativeMapRecipient(state, p.ID)
	cancelNativeNuclearAttempts(state, func(a NativeDiplomaticNuclearAttempt) bool { return a.PlayerID == p.ID || a.TargetPlayerID == p.ID })
	pruneMovementOrders(state)
	if scheduler := state.NativeSourceTurn.Scheduler; scheduler != nil {
		if *p.NativeIndex < 0 || *p.NativeIndex >= len(scheduler.Slots) {
			return ErrNativeSourceFrameUnavailable
		}
		clearRetiredSourceSlot(&scheduler.Slots[*p.NativeIndex])
	}
	n := nationForID(state, p.NationID)
	n.NativeEconomy = cloneNativeNationEconomy(n.NativeEconomy)
	n.NativeEconomy.PlayerDeath.Removed = &ref
	eliminated, _ := playerByID(state, p.ID)
	eliminated.Lifecycle, eliminated.TakeoverPending = PlayerLeft, false
	return s.pollContext()
}

func nativeSourceSoleSurvivor(state State) string {
	winner := ""
	for _, p := range state.Players {
		if p.Lifecycle == PlayerActive && !isBarbarianPlayer(state, p.ID) {
			if winner != "" {
				return ""
			}
			winner = p.ID
		}
	}
	return winner
}

func (read *participantValidationRead) validateNativePlayerDeaths() error {
	state := *read.state
	h := state.NativeSourceTurn
	for _, p := range state.Players {
		n := nationForID(&state, p.NationID)
		d := nativePlayerDeath(n)
		if d == nil {
			if p.Lifecycle == PlayerLeft && h != nil && h.Events != nil {
				return ErrNativeSourceFrameUnavailable
			}
			continue
		}
		if h == nil || h.Events == nil || p.NativeIndex == nil || *p.NativeIndex <= 0 || *p.NativeIndex >= rules.OriginalMaxPlayers || isBarbarianPlayer(state, p.ID) || !physicalBodyToken(d.LostAssetID) || d.Turn < 1 || d.Turn > h.Turn || d.Generation == 0 || d.Generation > h.Generation || n.NativeEconomy.CapitalIdentity == nil {
			return ErrNativeSourceFrameUnavailable
		}
		if d.KillerID != "" {
			if _, known := playerByIDValue(state, d.KillerID); !known || d.KillerID == p.ID {
				return ErrNativeSourceFrameUnavailable
			}
		}
		if ids, err := SourceActorCityRoster(state, p.ID); err != nil || len(ids) != 0 || d.LostCity && n.NativeEconomy.CapitalIdentity.FirstCity {
			return ErrNativeSourceFrameUnavailable
		}
		if !d.LostCity {
			if u, known := unitByID(state, d.LostAssetID); known && u.OwnerID == p.ID {
				return ErrNativeSourceFrameUnavailable
			}
		}
		if d.Removed == nil {
			if n.NativeEconomy.CapitalIdentity.FirstCity {
				ids, err := SourceActorUnitRoster(state, p.ID)
				if err != nil || len(ids) != 0 {
					return ErrNativeSourceFrameUnavailable
				}
			}
			if p.Lifecycle != PlayerActive {
				return ErrNativeSourceFrameUnavailable
			}
			continue
		}
		ref := d.Removed
		if p.Lifecycle != PlayerLeft || p.TakeoverPending || nationHasAssets(state, p) || slices.Contains(state.Phase.ActivePlayerOrder, p.ID) || ref.FrameTurn < d.Turn || ref.FrameGeneration <= d.Generation || !read.validNativeDeadPlayersReference(*ref) {
			return ErrNativeSourceFrameUnavailable
		}
	}
	return nil
}

func (read *participantValidationRead) validNativeDeadPlayersReference(ref NativeSourceCallbackReference) bool {
	state, r := *read.state, read.runtime
	h := state.NativeSourceTurn
	if h == nil || h.Events == nil || r == nil || r.NativeController == nil || ref.SubjectID != "" || ref.Actor != ref.EventActor || ref.Version != rules.NativeSourceEventsVersion || ref.RulesHash != state.Rules.ContentHash || ref.ProgramHash != r.NativeController.CatalogHash || ref.FrameStage != NativeSourceStageCallback || ref.EventKind != NativeSourceEventEndTurn || ref.Callback != NativeSourceCallbackRemoveDeadPlayers || ref.CallbackOrdinal != 1 || ref.MatchCycle != 0 || ref.FrameTurn < 1 || ref.FrameTurn > h.Turn || ref.FrameGeneration == 0 || ref.FrameGeneration >= h.Generation || ref.EventSerial == 0 || ref.EventSerial >= h.Events.NextSerial {
		return false
	}
	cursor, err := read.cursor(ref.Actor)
	return err == nil && cursor != nil && cursor.SourceRound != nil && ref.NativeIdentityHash == cursor.NativeIdentityHash && ref.PlayerRound > 0 && ref.PlayerRound <= *cursor.SourceRound && ref.ParticipantInvocation > 0 && ref.ParticipantInvocation <= cursor.Invocation
}

func nativeConquestRemovalForEnd(state State, end NativeSourceCallbackReference) bool {
	for _, n := range state.Nations {
		death := nativePlayerDeath(&n)
		if death == nil || death.Removed == nil {
			continue
		}
		ref := death.Removed
		if ref.EventSerial == end.EventSerial && ref.FrameTurn == end.FrameTurn && ref.FrameGeneration-1 == end.FrameGeneration && ref.Actor == end.Actor && ref.NativeIdentityHash == end.NativeIdentityHash && ref.PlayerRound == end.PlayerRound && ref.ParticipantInvocation == end.ParticipantInvocation {
			return true
		}
	}
	return false
}

func validateNativeSourceConquestTerminal(state State, runtime *rules.RuntimeRules) error {
	h := state.NativeSourceTurn
	winner := nativeSourceSoleSurvivor(state)
	if winner == "" || !slices.Contains(runtime.VictoryEvaluatorIDs(), sourceConquestVictory) || state.Terminal.WinningPlayerID != winner || state.Victory != (VictoryState{WinnerNationID: nationForPlayer(state, winner), Reason: sourceConquestVictory}) || !state.Terminal.Ended || !state.Phase.ResolutionLocked || state.Phase.DeadlineID != "" || len(state.Deadlines) != 0 || state.Policy.Deadline != nil || h == nil || h.Stage != NativeSourceStageDispatch || h.Events == nil || h.Events.Current != nil || len(h.Events.Queue) != 0 {
		return ErrNativeSourceFrameUnavailable
	}
	n := nationForID(&state, nationForPlayer(state, h.Events.SelectedActor))
	if n == nil || n.NativeEconomy == nil || n.NativeEconomy.TurnFlags == nil {
		return ErrNativeSourceFrameUnavailable
	}
	end := n.NativeEconomy.TurnFlags.LastEnd
	if end == nil || end.FrameTurn != state.Phase.Turn || !nativeConquestRemovalForEnd(state, *end) {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}

func removeDeadPlayerTerrainWork(s *State, owner string) error {
	// TerrImproveData::Complete replaces the pool object with a cell DB
	// improvement. That road (or installation) is no longer in m_terrainImprovements.
	return removePhysicalOverlays(s, func(o TileOverlay) bool {
		return o.OwnerID == owner && o.Kind == "improvement" && (o.Remaining > 0 || o.NativeWork != nil && o.NativeWork.Pending)
	})
}
