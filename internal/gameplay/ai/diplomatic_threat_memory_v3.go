package ai

import (
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

type NativeDiplomaticFollowThroughMemory struct {
	TargetPlayerID string                                       `json:"target_player_id"`
	Turn           int                                          `json:"turn"`
	Evidence       engine.NativeDiplomaticFollowThroughEvidence `json:"evidence"`
}

func nativeMemoryThreatSlot(d *NativeDiplomaticDirectionMemory, kind string, create bool) *engine.DiplomaticThreatSlot {
	for n := range d.OwnThreats {
		if d.OwnThreats[n].Kind == kind {
			return &d.OwnThreats[n]
		}
	}
	if !create {
		return nil
	}
	d.OwnThreats = append(d.OwnThreats, engine.DiplomaticThreatSlot{Kind: kind})
	return &d.OwnThreats[len(d.OwnThreats)-1]
}
func foldNativeOwnThreatMessage(d *NativeDiplomaticDirectionMemory, f engine.AIDiplomaticObservation) error {
	e := f.Native.Negotiation
	if e.Threat == nil {
		return nil
	}
	slot := nativeMemoryThreatSlot(d, e.Threat.Kind, e.Stage == "threat-pending")
	if slot == nil {
		return fmt.Errorf("own threat result lacks actual issued birth")
	}
	id := f.ProposalID + ":threat:" + e.Threat.Kind
	if e.Stage == "threat-pending" {
		if old := slot.Latest; old != nil {
			if old.Generation >= e.Generation {
				return fmt.Errorf("own threat replay/supersession reused generation")
			}
			if old.EndedTurn != nil {
				slot.Previous = old
			}
		}
		slot.Latest = &engine.DiplomaticThreatState{ID: id, ProposalID: f.ProposalID, Generation: e.Generation, FromPlayerID: f.FromPlayerID, ToPlayerID: f.ToPlayerID, ProposalCreatedTurn: f.CreatedTurn, CreatedTurn: f.Turn, Detail: *e.Threat, Status: "pending"}
		return nil
	}
	t := slot.Latest
	if t == nil || t.ID != id || t.Generation != e.Generation || t.Status != "pending" || t.Detail != *e.Threat {
		return fmt.Errorf("own threat acceptance/rejection changed actual birth")
	}
	if e.Stage == "threat-rejected" {
		t.Status = "active"
		d.OwnActiveThreats = append(d.OwnActiveThreats, *t)
	} else if e.Stage == "threat-accepted" {
		round := f.Turn
		t.EndedTurn = &round
		t.Status = "accepted"
	} else {
		return fmt.Errorf("unexpected own threat message stage")
	}
	return nil
}
func foldNativeOwnFollowThrough(s *NativeDiplomaticState, f engine.AIDiplomaticObservation) error {
	e := f.Native.FollowThrough
	d := nativeMemoryDirection(s, f.FromPlayerID, f.ToPlayerID)
	if f.PlayerID != s.Core.Identity.PlayerID || f.FromPlayerID != f.PlayerID || d == nil {
		return fmt.Errorf("foreign/unbound own native follow-through receipt")
	}
	for _, ref := range e.Threats {
		t := oldestNativeMemoryThreat(d, ref.Kind)
		if t == nil {
			return fmt.Errorf("native follow-through lacks actual owned oldest issued threat")
		}
		if t.ID != ref.ID || t.ProposalID != ref.ProposalID || t.Generation != ref.Generation || t.CreatedTurn != ref.CreatedTurn || t.Status != "active" {
			return fmt.Errorf("native follow-through borrowed stale/other threat birth")
		}
	}
	for _, id := range e.Removed {
		found := false
		for n := range d.OwnActiveThreats {
			if d.OwnActiveThreats[n].ID != id {
				continue
			}
			closed := d.OwnActiveThreats[n]
			round := f.Turn
			closed.EndedTurn = &round
			closed.Status = "followed-through"
			slot := nativeMemoryThreatSlot(d, closed.Detail.Kind, true)
			if slot.Latest != nil && slot.Latest.ID == id {
				slot.Latest = &closed
			} else {
				slot.Previous = &closed
			}
			d.OwnActiveThreats = append(d.OwnActiveThreats[:n], d.OwnActiveThreats[n+1:]...)
			found = true
			break
		}
		if !found {
			return fmt.Errorf("native follow-through removal borrowed unknown active threat")
		}
	}

	for n, last := range s.FollowThrough {
		if last.TargetPlayerID == f.ToPlayerID {
			if e.PhaseGeneration <= last.Evidence.PhaseGeneration {
				return fmt.Errorf("native follow-through retried/regressed actual phase")
			}
			s.FollowThrough[n] = NativeDiplomaticFollowThroughMemory{TargetPlayerID: f.ToPlayerID, Turn: f.Turn, Evidence: *e}
			return nil
		}
	}
	if len(s.FollowThrough) >= 31 {
		return fmt.Errorf("native follow-through peer bound exceeded")
	}
	s.FollowThrough = append(s.FollowThrough, NativeDiplomaticFollowThroughMemory{TargetPlayerID: f.ToPlayerID, Turn: f.Turn, Evidence: *e})
	return nil
}

func oldestNativeMemoryThreat(d *NativeDiplomaticDirectionMemory, kind string) *engine.DiplomaticThreatState {
	for n := range d.OwnActiveThreats {
		if d.OwnActiveThreats[n].Detail.Kind == kind {
			return &d.OwnActiveThreats[n]
		}
	}
	return nil
}
