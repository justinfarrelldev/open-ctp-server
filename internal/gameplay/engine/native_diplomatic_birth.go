package engine

import (
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func newNativeDiplomaticParticipant(player Player, cursor *NativeParticipantCursor, peers []string, r *rules.RuntimeRules) (NativeDiplomaticParticipant, error) {
	core, err := diplomacy.NewParticipantCore(peers)
	if err != nil {
		return NativeDiplomaticParticipant{}, err
	}
	row := NativeDiplomaticParticipant{PlayerRequests: &NativeDiplomaticPlayerRequests{}, PlayerID: player.ID, NationID: player.NationID, NativeIdentityHash: cursor.NativeIdentityHash, BirthTurn: cursor.Genesis.Turn, BirthRevision: cursor.Genesis.Revision, BirthSequence: cursor.Genesis.Sequence, Turn: cursor.Turn, Invocation: cursor.Invocation, Core: core}
	if cursor.SourceRound != nil {
		row.Greetings = newNativeDiplomaticGreetings(peers)
		row.Hotwar = newNativeDiplomaticHotwarHistory()
		if r.NativeColdwarHistoryVersion == rules.NativeColdwarHistoryVersion {
			row.Coldwar = newNativeDiplomaticColdwarHistory()
		}
		row.WorldUnion = &NativeDiplomaticWorldUnion{Version: nativeDiplomaticWorldUnionVersion, CompletionRound: -1}
		row.Self, err = newNativeDiplomaticSelf(player.ID)
		if err != nil {
			return NativeDiplomaticParticipant{}, err
		}
		row.Nuclear = &NativeSourceNuclearState{Target: -1}
		row.BeginCaches = newNativeDiplomaticBeginCaches()
		row.PolicyCandidates = newNativeDiplomaticPolicyCandidates()
		// Only genuine source-event birth has a known empty original list.
		// Old snapshots/profiles are never hydrated from their current routes.
		row.Piracy = &NativeDiplomaticPiracyHistory{Version: NativeDiplomaticPiracyVersion, Events: []NativeDiplomaticPiracyEvent{}}
	}
	return row, nil
}

// Called ONLY inside genuine identity birth after its country cursor and
// protocol enrollment. No exported snapshot hydration path exists. Source
// ResizeAll/InitForeigner creates the new slot, not a reset of existing peers.
func initializeBornNativeDiplomaticParticipant(s *State, actor string, runtime *rules.RuntimeRules) error {
	if !nativeDiplomaticParticipantSelected(runtime) {
		return nil
	}
	if s.NativeSourceTurn == nil && s.NativeDiplomacy == nil {
		// Initial construction still precedes the once-only all-participant baseline.
		return nil
	}
	if s.NativeSourcePreflight || s.NativeDiplomacy == nil || nativeDiplomaticParticipantFor(s, actor) != nil {
		return ErrNativeDiplomaticParticipantUnavailable
	}
	player, known := playerByIDValue(*s, actor)
	if !known {
		return ErrNativeDiplomaticParticipantUnavailable
	}
	cursor, err := nativeParticipantCursorFor(*s, actor, runtime)
	if err != nil || cursor == nil || cursor.Genesis.Turn != s.Phase.Turn || cursor.Genesis.Revision != s.Revision || cursor.Genesis.Sequence != s.EventSequence || cursor.Phase != NativeParticipantPhaseBegin || cursor.Invocation != 1 || cursor.Pending != nil {
		return ErrNativeDiplomaticParticipantUnavailable
	}
	if runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion && (cursor.SourceRound == nil || *cursor.SourceRound != 0) {
		return ErrNativeSourceFrameUnavailable
	}
	// Validate the original known cohort BEFORE extending it. Removing exactly the
	// newly born player here cannot repair an incomplete old canonical baseline.
	before := *s
	before.Players = make([]Player, 0, len(s.Players)-1)
	for _, other := range s.Players {
		if other.ID != actor {
			before.Players = append(before.Players, other)
		}
	}
	if err := validateNativeDiplomaticParticipants(before); err != nil {
		return err
	}
	cohort, err := nativeDiplomaticParticipantCohort(*s)
	if err != nil {
		return err
	}
	peers := make([]string, 0, len(cohort)-1)
	for _, other := range cohort {
		if other.ID != actor {
			peers = append(peers, other.ID)
		}
	}
	born, err := newNativeDiplomaticParticipant(player, cursor, peers, runtime)
	if err != nil {
		return err
	}
	next := cloneNativeDiplomacyState(s.NativeDiplomacy)
	next.Wars, err = extendBornNativeDiplomaticWars(*s, next.Wars, actor)
	if err != nil {
		return err
	}
	actors := make([]NativeDiplomaticParticipant, 0, len(cohort))
	freshPeer, err := diplomacy.NewParticipantCore([]string{actor})
	if err != nil {
		return err
	}
	for _, other := range cohort {
		if other.ID == actor {
			actors = append(actors, born)
			continue
		}
		var existing *NativeDiplomaticParticipant
		for n := range next.Actors {
			if next.Actors[n].PlayerID == other.ID {
				existing = &next.Actors[n]
				break
			}
		}
		if existing == nil {
			return fmt.Errorf("late diplomatic birth lost existing actor")
		}
		oldGreetings := existing.Greetings
		if oldGreetings != nil {
			existing.Greetings = newNativeDiplomaticGreetings(nil)
		}
		oldPeers := existing.Core.Peers
		existing.Core.Peers = make([]diplomacy.ParticipantPeer, 0, len(cohort)-1)
		at := 0
		for _, peer := range cohort {
			if peer.ID == other.ID {
				continue
			}
			if peer.ID == actor {
				existing.Core.Peers = append(existing.Core.Peers, freshPeer.Peers[0])
				if existing.Greetings != nil {
					existing.Greetings.Peers = append(existing.Greetings.Peers, NativeDiplomaticGreetingPeer{PlayerID: actor})
				}
				continue
			}
			if at >= len(oldPeers) || oldPeers[at].PlayerID != peer.ID {
				return fmt.Errorf("late diplomatic birth rebound existing peer order")
			}
			existing.Core.Peers = append(existing.Core.Peers, oldPeers[at])
			if existing.Greetings != nil {
				existing.Greetings.Peers = append(existing.Greetings.Peers, oldGreetings.Peers[at])
			}
			at++
		}
		// Each actor owns its own peer children, including the constructor -1 pointer.
		actors = append(actors, cloneNativeDiplomaticParticipant(*existing))
	}
	next.Actors = actors
	trial := *s
	trial.NativeDiplomacy = next
	if err := validateNativeDiplomaticParticipants(trial); err != nil {
		return err
	}
	s.NativeDiplomacy = next
	return nil
}
