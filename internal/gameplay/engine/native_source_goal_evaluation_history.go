package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"

// An earlier no-agent city evaluation remains historical data when genuinely
// later CreatedArmy callbacks add agents. This does not rank that goal NOW or
// allow the positive-agent scheduler writer to reuse unavailable inputs.
// The enclosing validator independently checks all births, agents and clocks.
func nativeSourceCityEvaluationPrecedesCurrentAgents(ref NativeSourceCallbackReference, work *NativeSourceSchedulerWork) bool {
	if work == nil {
		return false
	}
	if work.TotalAgents == 0 && len(work.Squads) == 0 && len(work.NewSquads) == 0 {
		return true
	}
	births := make(map[string]NativeSourceCallbackReference, len(work.SquadBirths))
	for _, birth := range work.SquadBirths {
		if birth.Callback != nil {
			births[birth.ArmyID] = *birth.Callback
		}
	}
	seen := false
	for _, squads := range [][]retail.AllocationSquad{work.Squads, work.NewSquads} {
		for _, squad := range squads {
			for _, agent := range squad.Agents {
				birth, known := births[agent.ID]
				if !known || birth.Actor != ref.Actor || birth.NativeIdentityHash != ref.NativeIdentityHash || birth.RulesHash != ref.RulesHash || birth.ProgramHash != ref.ProgramHash || birth.FrameGeneration <= ref.FrameGeneration || birth.PlayerRound < ref.PlayerRound || birth.ParticipantInvocation < ref.ParticipantInvocation {
					return false
				}
				seen = true
			}
		}
	}
	return seen
}
