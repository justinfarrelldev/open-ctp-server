package ai

import (
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

// The real SetDiplomaticState callback owns this peer and freezes its source
// threat phase. This is a proposal only; locked execution rederives the same
// body/work after original CAS. Caller references/cached phases are no authority.
func planNativeSourceFollowThrough(in ControllerInput) (bool, *Candidate, error) {
	ref := in.SourceCallback
	if ref == nil || ref.Callback != engine.NativeSourceCallbackDiplomaticSelect || ref.EventKind != engine.NativeSourceEventNextDiplomaticState || ref.SubjectID == "" || ref.Actor != in.Projection.ViewerPlayerID || in.Projection.Diplomacy == nil || in.Projection.Diplomacy.NativeProtocol == nil {
		return false, nil, nil
	}
	protocol := in.Projection.Diplomacy.NativeProtocol
	phase := protocol.PolicyPhase
	if phase == nil || phase.Source == nil || phase.PlayerID != ref.Actor || phase.Turn != ref.FrameTurn || phase.Source.PlayerRound != ref.PlayerRound || phase.Source.Actor != ref.Actor || phase.Source.RulesHash != ref.RulesHash || phase.Source.ProgramHash != ref.ProgramHash || phase.Source.NativeIdentityHash != ref.NativeIdentityHash || phase.Source.EventSerial > ref.EventSerial || phase.Source.EventKind != engine.NativeSourceEventNextDiplomaticState || phase.Source.Callback != engine.NativeSourceCallbackDiplomaticSelect || phase.Source.Version != ref.Version || phase.Source.FrameTurn != ref.FrameTurn || phase.Source.FrameGeneration > ref.FrameGeneration {
		return false, nil, nil
	}
	if in.NativeWarDeclaration {
		raw, err := json.Marshal(map[string]any{"target_player_id": ref.SubjectID, "at_war": true})
		return true, &Candidate{Type: engine.CommandSetWar, Payload: raw}, err
	}
	for _, target := range phase.ConsumedTargets {
		if target == ref.SubjectID {
			return true, nil, nil
		}
	}
	threats := []engine.NativeDiplomaticThreatReference{}
	for _, threat := range phase.Eligible {
		if threat.ToPlayerID == ref.SubjectID {
			threats = append(threats, threat)
		}
	}
	if len(threats) == 0 {
		return true, nil, nil
	}
	raw, err := json.Marshal(struct {
		Target     string                                   `json:"target_player_id"`
		Generation uint64                                   `json:"phase_generation"`
		Threats    []engine.NativeDiplomaticThreatReference `json:"threats"`
	}{ref.SubjectID, phase.Generation, threats})
	if err != nil {
		return false, nil, err
	}
	return true, &Candidate{Type: engine.CommandDiplomaticFollowThrough, Payload: raw}, nil
}
