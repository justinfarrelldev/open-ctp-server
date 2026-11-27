package engine

import (
	"fmt"
	"math"
)

// AddNukePollution is ONE section of actual NukeCity/GetNuked. This does not
// certify MAD, kill lists, population tails or completion of the NukeCity event.
// Only the currently processing private session may publish this section.
func (s *nativeSourceResolutionSession) addNuclearPollution(centerID string) error {
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing || s.actor != s.state.NativeSourceTurn.Events.SelectedActor {
		return ErrNativeSourceFrameUnavailable
	}
	if s.state.NativePhysicalOrderError != nil {
		return s.state.NativePhysicalOrderError
	}
	ref, err := CurrentNativeSourceCallbackReference(*s.state, s.actor, NativeSourceCallbackNukeCity)
	if err != nil {
		return err
	}
	current := s.state.NativeSourceTurn.Events.Current
	if current.Kind != NativeSourceEventNukeCity || current.PlayerRound != ref.PlayerRound || s.nuclearPollutionApplied[current.Serial] {
		return ErrNativeSourceFrameUnavailable
	}
	city, known := cityByID(*s.state, current.SubjectID)
	if !known || city.TileID != centerID {
		return ErrNativeSourceFrameUnavailable
	}
	if !nativeWorldEcologyEnabled(s.runtime) || s.state.Pollution == nil || s.state.Pollution.Native == nil {
		return ErrNativeEconomyUnavailable
	}
	if err := validateNativeWorldEcologyCache(*s.state, s.runtime); err != nil {
		return err
	}
	plan, err := planNativeNuclearPollution(s.ctx, *s.state, centerID, s.runtime.NativeNuclearPollution)
	if err != nil {
		return err
	}
	pollution := s.state.Pollution.History[0] + int64(plan.pollution)
	if pollution < math.MinInt32 || pollution > math.MaxInt32 {
		return fmt.Errorf("source nuclear pollution history overflow")
	}
	events := make([]NativeSourceEvent, len(plan.insertionOrder))
	for n, id := range plan.insertionOrder {
		events[n] = NativeSourceEvent{Kind: NativeSourceEventKillTile, Actor: ref.Actor, SubjectID: id}
	}
	// Only the header is a staged queue trial. Do NOT replace the entire State,
	// Pollution/Native cache or RNG underneath the owning handler's borrowed refs.
	candidate := *s.state
	candidate.NativeSourceTurn = cloneNativeSourceTurn(s.state.NativeSourceTurn)
	queued := *s
	queued.state = &candidate
	if err := queued.insertBatch(nativeSourceAfterCurrent, events); err != nil {
		return err
	}
	if err := s.pollContext(); err != nil {
		return err
	}
	if s.nuclearPollutionApplied == nil {
		s.nuclearPollutionApplied = make(map[uint64]bool)
	}
	// No fallible calls after this commit point. Source changes ONLY history[0],
	// not LastPollutionLevel or any unrelated paid/yearly ecology snapshot.
	s.state.NativeSourceTurn = candidate.NativeSourceTurn
	s.state.Pollution.History[0] = pollution
	if plan.nextRNG != nil {
		*s.state.RetailRNG = *plan.nextRNG
	}
	s.nuclearPollutionApplied[current.Serial] = true
	return nil
}
