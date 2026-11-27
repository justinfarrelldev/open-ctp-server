package engine

import (
	"slices"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeSourceImprovementPool(state *State, actor string, r *rules.RuntimeRules) (*Nation, []*TileOverlay, error) {
	if !nativeTerrainWorkEnabled(r) || !nativeSourcePlayerScriptsExclude(r, "BeginTurnImprovements") {
		return nil, nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	n := nationForID(state, nationForPlayer(*state, actor))
	if n == nil || n.NativeEconomy == nil || n.NativeEconomy.TerrainWork == nil {
		return nil, nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	if err := validateNativeTerrainWork(*state, *n); err != nil {
		return nil, nil, err
	}
	var pending []*TileOverlay
	for i := range state.Overlays {
		o := &state.Overlays[i]
		if o.OwnerID != actor || (o.Remaining <= 0 && (o.NativeWork == nil || !o.NativeWork.Pending)) {
			continue
		}
		w := o.NativeWork
		if w == nil || !w.Pending || o.Remaining <= 0 || w.AddTurnSerial != 0 || w.CompleteSerial != 0 || !nativeSourceTerrainWorkSupported(*state, *o, r) {
			return nil, nil, ErrNativeSourceTurnCallbacksUnavailable
		}
		pending = append(pending, o)
	}
	// Normalization sorts overlay IDs, not source constructors. Pending native
	// work is appended in allocation order and its serial never rewinds.
	slices.SortFunc(pending, func(a, b *TileOverlay) int {
		if a.NativeWork.Serial < b.NativeWork.Serial {
			return -1
		}
		if a.NativeWork.Serial > b.NativeWork.Serial {
			return 1
		}
		return 0
	})
	return n, pending, nil
}

func nativeSourceSimpleWork(o TileOverlay, r *rules.RuntimeRules) bool {
	// Installations, terraform, borders and AI endgame objectives have extra
	// completion callbacks. This currently joins plain yield and road work.
	if r == nil || r.NativePublicWorks == nil || r.NativeCellObjectsVersion != rules.NativeCellObjectsVersion || o.Kind != "improvement" ||
		o.TargetTerrain != "" || o.PollutionDelta != 0 || o.Airport || o.Radar || o.ListeningPost || o.Endgame || o.CanUpgrade || o.Freight != 0 ||
		o.DefenseBonusPercent != 0 || o.HealRatePercent != 0 || o.VisionRange != 0 || o.RadarRange != 0 || len(o.CanSee) != 0 ||
		o.IntBorderRadius != 0 || o.SquaredBorderRadius != 0 || (o.NativeConnectivity != nil && o.NativeConnectivity.CanalTunnel) {
		return false
	}
	return nativeSimpleTerrainWorkRecord(r, o.ImprovementID) != nil
}

func nativeSimpleTerrainWorkRecord(r *rules.RuntimeRules, id string) *rules.NativePublicWorksRecord {
	if r == nil || r.NativePublicWorks == nil || r.NativeCellObjectsVersion != rules.NativeCellObjectsVersion {
		return nil
	}
	for i := range r.NativePublicWorks.Records {
		record := &r.NativePublicWorks.Records[i]
		if record.ID == id && nativePlainImprovementRecord(*record) {
			return record
		}
	}
	return nil
}

func nativePlainImprovementRecord(record rules.NativePublicWorksRecord) bool {
	if record.TerraformTerrain != "" || record.IntBorderRadius != 0 || record.SquaredBorderRadius != 0 || len(record.CanSee) != 0 {
		return false
	}
	// terrainutil_IsInstallation considers every effect, not just this terrain.
	plain := func(e rules.NativePublicWorksEffect) bool {
		return e.DefenseBonus == 0 && e.HealRate == 0 && e.VisionRange == 0 && e.RadarRange == 0 && e.Freight == 0 && len(e.Flags) == 0
	}
	if record.Default != nil && !plain(*record.Default) {
		return false
	}
	for _, e := range record.Effects {
		if !plain(e) {
			return false
		}
	}
	return true
}

func nativeSourceTerrainWorkSupported(s State, o TileOverlay, r *rules.RuntimeRules) bool {
	if nativeGaiaTowerID(r, o.ImprovementID) {
		_, supported := nativeGaiaTowerWorkEffect(s, o, r)
		return supported
	}
	return nativeSourceSimpleWork(o, r)
}

func nativeSourceCityWorldImprovementsSupported(state State, r *rules.RuntimeRules) bool {
	for _, o := range state.Overlays {
		if o.NativeWork == nil || !nativeSourceTerrainWorkSupported(state, o, r) {
			return false
		}
	}
	return true
}

// Player::BeginTurnImprovements: start and charge an affordable prefix of
// unstarted work; a previously started job neither recharges nor blocks it.
func startNativeSourceImprovements(n *Nation, pending []*TileOverlay) {
	for _, o := range pending {
		w := o.NativeWork
		if w.Started {
			continue
		}
		if n.PublicWorks < int(w.MaterialCost) {
			break
		}
		n.PublicWorks -= int(w.MaterialCost)
		w.Started = true
	}
}

func (s *nativeSourceResolutionSession) runNativeSourceImprovements() error {
	return s.runImprovementsBeforeVision(nil)
}
func (s *nativeSourceResolutionSession) runImprovementsBeforeVision(f *physicalEventFork) error {
	trial, unchanged, err := s.closedActorCallbackTrial(actorOverlays | actorNations)
	if err != nil {
		return err
	}
	if !trial.processing {
		return ErrNativeSourceFrameUnavailable
	}
	if _, err = CurrentNativeSourceCallbackReference(*trial.state, s.actor, NativeSourceCallbackBeginImprovements); err != nil {
		return err
	}
	n, pending, err := nativeSourceImprovementPool(trial.state, s.actor, trial.runtime)
	if err != nil {
		return err
	}
	if len(pending) != 0 && (!nativeSourceScriptsExcludeEvent(trial.runtime, "ImprovementAddTurn") || !nativeSourceScriptsExcludeEvent(trial.runtime, "ImprovementComplete")) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	startNativeSourceImprovements(n, pending)
	queue := trial.state.NativeSourceTurn.Events
	if len(pending) > MaxNativeSourceEvents-len(queue.Queue) || uint64(len(pending)) > ^uint64(0)-queue.NextSerial {
		return ErrNativeSourceFrameUnavailable
	}
	events := make([]NativeSourceEvent, len(pending))
	for i, o := range pending {
		o.NativeWork.AddTurnSerial = queue.NextSerial + uint64(i)
		events[i] = NativeSourceEvent{Kind: NativeSourceEventImprovementAddTurn, Actor: s.actor, SubjectID: o.ID}
	}
	if err = trial.insertBatch(nativeSourceTail, events); err != nil {
		return err
	}
	// Only the empty pool ran no world writer. Never transfer a proof over
	// charges, construction, or its later callback.
	var seed physicalForkSeed
	if f != nil && len(pending) == 0 && len(queue.Queue) > 0 && isVisionEvent(queue.Queue[0].Kind) {
		seed = seedPhysicalFork(visionEventWrites, *s.state, *trial.state)
	}
	if err := s.publishNativeSourceImprovementTrial(trial, unchanged); err != nil {
		return err
	}
	if f != nil {
		*f = seed.afterWriter(s.state.NativeSourceTurn)
		// Empty improvements only emitted one writer. Verify reapplying it on
		// FIFO entry preserves that exact image before transferring the scheduler.
		if f.turn != nil && !seed.matchesWriter(privateEventWriterTurn(f.turn).Scheduler) {
			*f = physicalEventFork{}
		}
	}
	return nil
}

func sourceImprovementForEvent(state *State, event NativeSourceEvent, r *rules.RuntimeRules) (*TileOverlay, error) {
	for i := range state.Overlays {
		o := &state.Overlays[i]
		if o.ID != event.SubjectID {
			continue
		}
		w := o.NativeWork
		if o.OwnerID != event.Actor || w == nil || !w.Pending || !nativeSourceTerrainWorkSupported(*state, *o, r) {
			return nil, ErrNativeSourceFrameUnavailable
		}
		switch event.Kind {
		case NativeSourceEventImprovementAddTurn:
			if w.AddTurnSerial != event.Serial || o.Remaining <= 0 {
				return nil, ErrNativeSourceFrameUnavailable
			}
		case NativeSourceEventImprovementComplete:
			if w.CompleteSerial != event.Serial || o.Remaining != 0 || !w.Started {
				return nil, ErrNativeSourceFrameUnavailable
			}
		default:
			return nil, ErrNativeSourceFrameUnavailable
		}
		return o, nil
	}
	// The released event handler ignores a canceled/destroyed pool object.
	return nil, nil
}

func (s *nativeSourceResolutionSession) runNativeSourceImprovementProgress() error {
	trial, unchanged, err := s.ownedCallbackTrial()
	if err != nil {
		return err
	}
	if !trial.processing || trial.state.NativeSourceTurn.Events.Current == nil {
		return ErrNativeSourceFrameUnavailable
	}
	event := *trial.state.NativeSourceTurn.Events.Current
	ref, err := CurrentNativeSourceCallbackReference(*trial.state, s.actor, event.Callback)
	if err != nil {
		return err
	}
	if event.Actor != ref.Actor || event.PlayerRound != ref.PlayerRound {
		return ErrNativeSourceFrameUnavailable
	}
	o, err := sourceImprovementForEvent(trial.state, event, trial.runtime)
	if err != nil {
		return err
	}
	if o != nil {
		w := o.NativeWork
		switch event.Kind {
		case NativeSourceEventImprovementAddTurn:
			w.AddTurnSerial = 0
			if w.Started {
				o.Remaining--
				if o.Remaining == 0 {
					w.CompleteSerial = trial.state.NativeSourceTurn.Events.NextSerial
					if err := trial.insert(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventImprovementComplete, Actor: s.actor, SubjectID: o.ID}); err != nil {
						return err
					}
				}
			}
		case NativeSourceEventImprovementComplete:
			if nativeGaiaTowerID(trial.runtime, o.ImprovementID) {
				if err := completeNativeGaiaTower(trial.ctx, trial.state, trial.runtime, o); err != nil {
					return err
				}
				break
			}
			if err := insertNativeCellDBImprovement(trial.ctx, trial.state, trial.runtime, o.TileID, o.ImprovementID); err != nil {
				return err
			}
			if err := DeleteNativeCellTerrainImprovement(trial.ctx, trial.state, trial.runtime, o.TileID, o.ID); err != nil {
				return err
			}
			w.CompleteSerial = 0
			w.Pending = false
			trial.state.Overlays = filterCompletedOneShotImprovements(trial.state.Overlays)
		default:
			return ErrNativeSourceFrameUnavailable
		}
	}
	return s.publishNativeSourceImprovementTrial(trial, unchanged)
}

func (s *nativeSourceResolutionSession) publishNativeSourceImprovementTrial(trial *nativeSourceResolutionSession, unchanged func() error) error {
	if err := trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err := unchanged(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}
