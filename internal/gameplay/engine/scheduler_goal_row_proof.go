package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/topology"

// A successful FIFO slot comparison includes the scheduler header, slot shells
// (including field objectives), and both goal lists outside its dirty mask.
// Dirty work or a changed clock witness need not have changed either list.
func matchDirtySlotGoals(before, next State, dirty uint32) bool {
	if dirty == 0 {
		return true
	}
	for i, row := range next.NativeSourceTurn.Scheduler.Slots {
		if dirty&(1<<i) == 0 {
			continue
		}
		prev := before.NativeSourceTurn.Scheduler.Slots[i]
		if !sameSlotGoals(prev.Goals, row.Goals) || !sameSlotGoals(prev.NewGoals, row.NewGoals) {
			return false
		}
	}
	return true
}

// Retained only alongside the independently frozen, compared goal rows. The
// cold scan proved global uniqueness, order, count, geometry, definitions and
// origins together. No row (not even a prefix of one slot) can change on a hit.
// Capture live bounds by value, never a participant cursor or a mutable world.
type schedulerGoalRowProof struct {
	topology                             topology.Grid
	rulesHash, programHash               string
	nextSequence, nextSerial, generation uint64
	turn                                 int
	origins                              []schedulerGoalActor
}

type schedulerGoalActor struct {
	index           int
	actor, identity string
	genesisTurn     int
	round           int32
	invocation      uint64
}

func captureSchedulerGoalRowProof(read *participantValidationRead) *schedulerGoalRowProof {
	s := read.state
	h := s.NativeSourceTurn
	if h.Events == nil || s.Topology == nil {
		return nil
	}
	proof := schedulerGoalRowProof{
		topology: *s.Topology, rulesHash: s.Rules.ContentHash, programHash: read.program.ContentHash(),
		nextSequence: h.Scheduler.NextGoalSequence, nextSerial: h.Events.NextSerial,
		generation: h.Generation, turn: s.Phase.Turn,
	}
	for i, slot := range h.Scheduler.Slots {
		var actor string
		switch {
		case len(slot.Goals) > 0:
			actor = slot.Goals[0].Created.Actor
		case len(slot.NewGoals) > 0:
			actor = slot.NewGoals[0].Created.Actor
		case slot.FieldObjective != nil:
			actor = slot.FieldObjective.Created.Actor
		default:
			continue
		}
		// slotCertificateEligible excludes duplicate actors/indices. Every row
		// in this slot passed its actor join in the just-completed goal scan.
		c := read.actors[actor]
		if c == nil || c.SourceRound == nil {
			return nil
		}
		proof.origins = append(proof.origins, schedulerGoalActor{
			index: i, actor: actor, identity: c.NativeIdentityHash,
			genesisTurn: c.Genesis.Turn, round: *c.SourceRound, invocation: c.Invocation,
		})
	}
	if len(proof.origins) == 0 {
		return nil
	}
	return &proof
}

// Check every live creator in source order. On any miss the ordinary scan
// runs from row zero, so a later cursor failure cannot displace a row error.
func (p *schedulerGoalRowProof) matchesLiveInputs(read *participantValidationRead) bool {
	if p == nil {
		return false
	}
	s := read.state
	h := s.NativeSourceTurn
	if h.Events == nil || s.Topology == nil || *s.Topology != p.topology || s.Rules.ContentHash != p.rulesHash {
		return false
	}
	if h.Scheduler.NextGoalSequence < p.nextSequence || h.Events.NextSerial < p.nextSerial || h.Generation < p.generation || s.Phase.Turn < p.turn {
		return false
	}
	program, err := read.verifiedProgram()
	if err != nil || program.ContentHash() != p.programHash {
		return false
	}
	for _, o := range p.origins {
		player, ok := playerByIDValue(*s, o.actor)
		if !ok || player.NativeIndex == nil || *player.NativeIndex != o.index {
			return false
		}
		c, err := read.cursor(o.actor)
		if err != nil || c == nil || c.SourceRound == nil {
			return false
		}
		if c.NativeIdentityHash != o.identity || c.Genesis.Turn > o.genesisTurn || *c.SourceRound < o.round || c.Invocation < o.invocation {
			return false
		}
	}
	return true
}
