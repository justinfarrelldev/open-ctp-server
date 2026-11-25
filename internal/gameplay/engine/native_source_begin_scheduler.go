package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

// BeginScheduler is produced by the actual held Director item, never an
// arbitrary cached clock or ordinary policy envelope. Positive AI target and
// hostile-command branches remain unsupported.
func nativeSourceBeginSchedulerEntry(state State, event NativeSourceEvent, runtime *rules.RuntimeRules) error {
	player, known := playerByIDValue(state, event.Actor)
	if !known || (player.Controller != ControllerHuman && player.Controller != ControllerAI) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if player.Controller == ControllerAI {
		if err := nativeSourceClosedAINuclearInputs(state, event.Actor, runtime); err != nil {
			return err
		}
	}
	if state.NativeSourceTurn == nil || state.NativeSourceTurn.Director == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if player.NativeIndex == nil || state.NativeSourceTurn.Scheduler == nil || *player.NativeIndex < 0 || *player.NativeIndex >= len(state.NativeSourceTurn.Scheduler.Slots) || state.NativeSourceTurn.Scheduler.NeededTransport == nil || state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex].Work == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	d := state.NativeSourceTurn.Director
	if d.Held == nil || d.Held.Actor != event.Actor || d.Held.SchedulerEventSerial != event.Serial {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	return nil
}

// CtpAi_ConsiderNuclearWar (ctpai.cpp686–727) returns BEFORE computing a target,
// war age or RNG for a non-robot. This is a real source guard, not a fabricated
// empty nuclear policy. A robot instead needs the closed no-target branch:
// zero cached arsenal, or sole-participant positive weapons with known empty
// army order queues. Positive targeting/launch remains unavailable. PRIMARY and Director POST remain
// mandatory afterward; positive nuclear target/command work remains closed.
func (s *nativeSourceResolutionSession) runNuclearConsiderEvent() error {
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing || (s.state.AIObservationTrace != nil && s.state.AIObservationTrace.nuclearExecution != nil) {
		return ErrNativeSourceFrameUnavailable
	}
	p := s.state.NativeSourceTurn.Events
	if p.Current == nil || !nativeSourcePlayerScriptsExclude(s.runtime, "BeginScheduler") {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if err := nativeSourceBeginSchedulerEntry(*s.state, *p.Current, s.runtime); err != nil {
		return err
	}
	ref, err := CurrentNativeSourceCallbackReference(*s.state, s.actor, NativeSourceCallbackConsiderNuclearWar)
	if err != nil {
		return err
	}
	if err := ValidateNativeSourceCallbackReference(*s.state, ref, ref.Callback, s.actor); err != nil {
		return err
	}
	trial, err := s.cloneTrial()
	if err != nil {
		return err
	}
	player, _ := playerByIDValue(*trial.state, s.actor)
	if player.Controller == ControllerAI {
		row := nativeDiplomaticParticipantFor(trial.state, s.actor)
		// ComputeNuclearLaunchTarget resets the real scalar. The admitted
		// branch has no target: Target either exits on count0 or executes
		// ClearOrders with every actual nuclear army's head proved empty.
		// No unknown orders are silently discarded and no target is assigned.
		row.Nuclear.Target = -1
		row.Nuclear.LastConsideration = &ref
	}
	if err := enterNativeSourceCallback(trial.state, NativeSourceCallbackBeginScheduler); err != nil {
		return err
	}
	if err := s.check(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}
