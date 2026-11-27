package engine

import (
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const nativeSourceWormholeVersion = "ctp2-source-wormhole-world-v1"

// Sole canonical portal-world history, initialized ONLY at real fresh source
// construction (gameinit1868: g_wormhole=NULL). Nil old state is UNKNOWN. This
// version has no portal creation/import operation: pre55 legacy archive/network
// world/CheckEnter/recovery mechanics remain unavailable, never implicit absent.
// A future positive producer must extend this SAME authority, not a second cache.
type NativeSourceWormholeState struct {
	Version  string `json:"version"`
	Presence string `json:"presence"`
}

func (p *NativeSourceWormholeState) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceWormholeState
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	if next.Version != nativeSourceWormholeVersion || next.Presence != "absent" {
		return ErrNativeWormholeUnavailable
	}
	*p = NativeSourceWormholeState(next)
	return nil
}
func validateNativeSourceWormhole(state State, runtime *rules.RuntimeRules) error {
	if state.NativeSourceTurn == nil || state.NativeSourceTurn.Wormhole == nil {
		return nil
	}
	p := state.NativeSourceTurn.Wormhole
	if runtime == nil || runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || p.Version != nativeSourceWormholeVersion || p.Presence != "absent" {
		return ErrNativeWormholeUnavailable
	}
	return nil
}

// PlayerEvent.cpp83/94: actual NULL wormhole handler and the unconditional
// EMPTY Patience handler. Numerical refs cannot grant an executing session.
func (s *nativeSourceResolutionSession) runEarlyPlayerEvent(read callbackInputRead, entered *NativeSourceTurnState) error {
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing || s.state.NativePhysicalOrderError != nil {
		return ErrNativeSourceFrameUnavailable
	}
	frontier := s.state.NativeSourceTurn.Events
	event := frontier.Current
	if event == nil || event.Actor != s.actor || frontier.SelectedActor != s.actor || frontier.Pause != "" {
		return ErrNativeSourceFrameUnavailable
	}
	var callback NativeSourceCallbackKind
	switch event.Kind {
	case NativeSourceEventWormholeTurn:
		callback = NativeSourceCallbackWormholeTurn
	case NativeSourceEventPlayerPatience:
		callback = NativeSourceCallbackPlayerPatience
	default:
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if _, err := read.reference(s, callback); err != nil {
		return err
	}
	if event.Kind == NativeSourceEventWormholeTurn && s.state.NativeSourceTurn.Wormhole == nil {
		return ErrNativeWormholeUnavailable
	}
	// No Move/probe/RNG/gameplay body is claimed for a legacy portal. This is the
	// source's genuine fresh NULL branch; Patience's body is literally empty.
	if err := s.pollContext(); err != nil {
		return err
	}
	if err := s.finishEmptyEnteredEvent(entered); err != nil {
		return fmt.Errorf("complete source early player event: %w", err)
	}
	return nil
}
