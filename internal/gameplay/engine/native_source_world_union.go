package engine

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const CommandResolveWorldUnion = "resolve-world-union"
const nativeWorldUnionVictory = "diplomatic_world_union"

const nativeDiplomaticWorldUnionVersion = "ctp2-source-diplomatic-world-union-v1"

type NativeDiplomaticWorldUnion struct {
	Version         string                         `json:"version"`
	CompletionRound int32                          `json:"completion_round"`
	LastCheck       *NativeSourceCallbackReference `json:"last_check,omitempty"`
}

func (p *NativeDiplomaticWorldUnion) UnmarshalJSON(raw []byte) error {
	type plain NativeDiplomaticWorldUnion
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeDiplomaticWorldUnion(next)
	return nil
}
func cloneNativeDiplomaticWorldUnion(p *NativeDiplomaticWorldUnion) *NativeDiplomaticWorldUnion {
	if p == nil {
		return nil
	}
	out := *p
	out.LastCheck = copyMapValue(p.LastCheck)
	return &out
}
func validateNativeDiplomaticWorldUnion(s State, row NativeDiplomaticParticipant, runtime *rules.RuntimeRules) error {
	p := row.WorldUnion
	if p == nil {
		return nil
	}
	if runtime == nil || runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion {
		return ErrNativeSourceFrameUnavailable
	}
	if p.Version != nativeDiplomaticWorldUnionVersion || p.CompletionRound < -1 || p.CompletionRound == 0 {
		return fmt.Errorf("invalid source World Union clock")
	}
	if p.LastCheck == nil {
		if p.CompletionRound != -1 {
			return fmt.Errorf("World Union clock has no actual writer")
		}
		return nil
	}
	// Same retained Begin reference integrity as the preceding agreement check,
	// with its own immutable callback identity. This is never execution authority.
	return validateNativeSourceBeginCheck(s, row, p.LastCheck, NativeSourceCallbackDiplomatWorldUnion, runtime)
}

// Shared ordinary victory accounting, NOT an AI-intelligence supplier. It does
// not return/project foreign populations, city lists, technology or land facts.
// Every city sum comes from actual physical source arrays; missing history is
// unavailable rather than rebuilt by sorting/censusing canonical city objects.
func nativeWorldUnionMechanicalCoverage(ctx context.Context, s State, actor string) (string, float64, error) {
	if ctx == nil {
		return "", 0, ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return "", 0, err
	}
	return nativeWorldUnionCoverage(ctx, s, actor, func(id string) (int64, error) {
		cities, err := SourceActorCityRoster(s, id)
		if err != nil {
			return 0, err
		}
		population := int64(0)
		seen := map[string]bool{}
		for _, cityID := range cities {
			if err := ctx.Err(); err != nil {
				return 0, err
			}
			city, exists := cityByID(s, cityID)
			if !exists || city == nil || city.OwnerID != id || seen[cityID] || city.Population < 0 || int64(city.Population) > math.MaxInt32-population {
				return 0, ErrNativeEconomyUnavailable
			}
			seen[cityID] = true
			population += int64(city.Population)
		}
		return population, nil
	})
}

// Numeric section accepts an explicit ordinary population getter; only the
// owning callback's mechanical adapter above binds actual physical history.
func nativeWorldUnionCoverage(ctx context.Context, s State, actor string, populationFor func(string) (int64, error)) (string, float64, error) {
	if ctx == nil || populationFor == nil {
		return "", 0, ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return "", 0, err
	}
	own, exists := playerByIDValue(s, actor)
	if !exists || own.NativeIndex == nil {
		return "", 0, ErrNativeDiplomaticParticipantUnavailable
	}
	cohort, err := nativeDiplomaticParticipantCohort(s)
	if err != nil {
		return "", 0, err
	}
	if s.DiplomaticProtocol == nil {
		return "", 0, ErrNativeDiplomaticParticipantUnavailable
	}
	allies := map[string]bool{actor: true}
	for _, p := range cohort {
		if p.Lifecycle == PlayerActive && p.ID != actor && *own.NativeIndex > 0 && *p.NativeIndex > 0 && NativeDiplomaticPactActive(s, actor, p.ID, "alliance") {
			allies[p.ID] = true
		}
	}
	if len(allies) <= 1 {
		return "", 0, nil
	}
	populations := map[string]int64{}
	world := int64(0)
	for _, p := range cohort {
		if err := ctx.Err(); err != nil {
			return "", 0, err
		}
		if p.Lifecycle != PlayerActive {
			continue
		}
		population, err := populationFor(p.ID)
		if err != nil {
			return "", 0, err
		}
		if population < 0 || population > math.MaxInt32 {
			return "", 0, ErrNativeEconomyUnavailable
		}
		populations[p.ID] = population
		if populations[p.ID] > math.MaxInt32-world {
			return "", 0, fmt.Errorf("source World Union world-population overflow")
		}
		world += populations[p.ID]
	}
	leader := actor
	largest := populations[actor]
	total := int64(0)
	for _, p := range cohort {
		if !allies[p.ID] {
			continue
		}
		if populations[p.ID] > math.MaxInt32-total {
			return "", 0, fmt.Errorf("source alliance population overflow")
		}
		total += populations[p.ID]
		// Controller-neutral ordinary policy: never exclude a larger ally because
		// it is a robot. Preserve the strict comparison/source-order tie behavior.
		if populations[p.ID] > largest {
			leader, largest = p.ID, populations[p.ID]
		}
	}
	if world == 0 {
		return leader, 0, nil
	}
	return leader, float64(total) / float64(world), nil
}

func (session *nativeSourceResolutionSession) checkWorldUnion() (bool, error) {
	if err := session.check(); err != nil {
		return false, err
	}
	s := session.state
	row := nativeDiplomaticParticipantFor(s, session.actor)
	if row == nil || row.WorldUnion == nil || session.runtime.NativeWorldUnion == nil {
		return false, nil
	}
	ref, err := CurrentNativeSourceCallbackReference(*s, session.actor, NativeSourceCallbackDiplomatWorldUnion)
	if err != nil {
		return false, err
	}
	if err := validateNativeDiplomaticParticipants(*s); err != nil {
		return false, err
	}
	if row.LastAgreementCheck == nil {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	prior := row.LastAgreementCheck
	if prior.Actor != ref.Actor || prior.EventActor != ref.EventActor || prior.EventSerial != ref.EventSerial || prior.PlayerRound != ref.PlayerRound || prior.ParticipantInvocation != ref.ParticipantInvocation || prior.FrameGeneration == math.MaxUint64 || prior.FrameGeneration+1 != ref.FrameGeneration {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	if row.WorldUnion.LastCheck != nil && *row.WorldUnion.LastCheck == ref {
		return false, fmt.Errorf("source World Union already checked")
	}
	if err := rules.ValidateNativeWorldUnion(session.runtime.NativeWorldUnion); err != nil {
		return false, err
	}
	var object *rules.NativeWorldUnionObject
	for n := range session.runtime.NativeWorldUnion.Objects {
		if session.runtime.NativeWorldUnion.Objects[n].ID == "ENDGAME_WORLD_UNION" {
			object = &session.runtime.NativeWorldUnion.Objects[n]
			break
		}
	}
	qualified := false
	if object != nil && object.MinCoverage != nil {
		leader, coverage, err := nativeWorldUnionMechanicalCoverage(session.ctx, *s, session.actor)
		if errors.Is(err, ErrNativeEconomyUnavailable) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		qualified = leader == session.actor && coverage >= *object.MinCoverage
	}
	var duration *int32
	if object != nil {
		duration = object.TurnsToActivate
	}
	next, won, err := advanceNativeWorldUnionClock(row.WorldUnion.CompletionRound, ref.PlayerRound, qualified, duration)
	if err != nil {
		return false, err
	}
	candidate := cloneStateForNormalization(*s)
	target := nativeDiplomaticParticipantFor(&candidate, session.actor).WorldUnion
	target.CompletionRound = next
	target.LastCheck = copyMapValue(&ref)
	if won {
		endGame(&candidate, session.actor, nativeWorldUnionVictory)
		if err := finishNativeWorldUnionFrontier(&candidate, ref); err != nil {
			return false, err
		}
	} else if err := enterNativeSourceCallback(&candidate, NativeSourceCallbackBeginRoads); err != nil {
		return false, err
	}
	if err := validateNativeDiplomaticParticipants(candidate); err != nil {
		return false, err
	}
	if err := session.ctx.Err(); err != nil {
		return false, err
	}
	*s = candidate
	return true, nil
}

// BeginTurn ended the game inline. Later FIFO entries were never dispatched:
// distinguish terminal cancellation from ordinary consumption in the serial ledger.
func finishNativeWorldUnionFrontier(s *State, ref NativeSourceCallbackReference) error {
	h := s.NativeSourceTurn
	if h == nil || h.Events == nil || h.Events.Combat != nil || h.Events.Founding != nil || h.Director == nil || h.Director.Held != nil || h.Director.End != nil || h.Events.Pause != "" || h.Events.Current == nil || h.Events.Current.Serial != ref.EventSerial || h.Generation == math.MaxUint64 || h.Events.Consumed == math.MaxUint64 {
		return ErrNativeSourceFrameUnavailable
	}
	h.Events.Consumed++
	h.Events.Current = nil // This BeginTurn really entered its winning callback.
	return cancelNativeTerminalFrontier(s)
}

func validateNativeWorldUnionTerminal(s State, r *rules.RuntimeRules) error {
	if r == nil || r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || s.Terminal.Reason != nativeWorldUnionVictory {
		return nil
	}
	winner := s.Terminal.WinningPlayerID
	h := s.NativeSourceTurn
	if !s.Terminal.Ended || !s.Phase.ResolutionLocked || s.Policy.Deadline != nil || len(s.Deadlines) != 0 || h == nil || h.Events == nil || h.Events.Current != nil || len(h.Events.Queue) != 0 || h.Stage != NativeSourceStageDispatch || h.Events.SelectedActor != winner || s.Victory != (VictoryState{WinnerNationID: nationForPlayer(s, winner), Reason: nativeWorldUnionVictory}) {
		return ErrNativeSourceFrameUnavailable
	}
	row := nativeDiplomaticParticipantFor(&s, winner)
	if row == nil || row.WorldUnion == nil || row.WorldUnion.LastCheck == nil || row.LastAgreementCheck == nil {
		return ErrNativeSourceFrameUnavailable
	}
	ref := row.WorldUnion.LastCheck
	prior := row.LastAgreementCheck
	if row.WorldUnion.CompletionRound <= 0 || row.WorldUnion.CompletionRound > ref.PlayerRound || ref.FrameTurn != s.Phase.Turn || ref.FrameGeneration != h.Generation-1 || prior.EventSerial != ref.EventSerial || prior.FrameGeneration != ref.FrameGeneration-1 || prior.PlayerRound != ref.PlayerRound || prior.ParticipantInvocation != ref.ParticipantInvocation {
		return ErrNativeSourceFrameUnavailable
	}
	leader, coverage, err := nativeWorldUnionMechanicalCoverage(context.Background(), s, winner)
	if err != nil {
		return err
	}
	if r.NativeWorldUnion != nil && leader == winner {
		for _, o := range r.NativeWorldUnion.Objects {
			if o.ID == "ENDGAME_WORLD_UNION" && o.MinCoverage != nil && coverage >= *o.MinCoverage {
				return nil
			}
		}
	}
	return ErrNativeSourceFrameUnavailable
}
