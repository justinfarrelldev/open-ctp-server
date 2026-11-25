package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const nativeEndEmbargoRecord = "PROPOSAL_REQUEST_END_EMBARGO"

// Bind the first send to the actual directional protocol and selected policy.
// Foreigner::GetNewProposalTimeout is clear when there has never been an
// outgoing generation. A nonempty history is not an empty or expired history;
// later sends need the real source negotiation ring.
func populateNativeEndEmbargoFacts(s State, actor, receiver, policyID string, program *rules.OriginalAIProgram, facts *diplomacy.OriginalProposalAvailabilityFacts) error {
	if !facts.ReceiverEmbargo.Known || !facts.ReceiverEmbargo.Value || facts.ReceiverEmbargo.Estimated || !facts.AtWar.Known || facts.AtWar.Value || facts.AtWar.Estimated {
		return nil
	}
	if _, err := nativeProtocolParty(s, actor); err != nil {
		return err
	}
	if _, err := nativeProtocolParty(s, receiver); err != nil {
		return err
	}
	if d := nativeDirection(s.DiplomaticProtocol, actor, receiver, false); d == nil || (d.Generation == 0 && d.Latest == nil) {
		facts.EndEmbargoTimeout = diplomacy.DiplomaticKnown(false)
	} else if row := nativeDiplomaticParticipantFor(&s, actor); row != nil && row.EndEmbargoOutcome != nil && row.EndEmbargoOutcome.SubjectID == receiver && row.Negotiations != nil {
		// Actual sender continue history, not the compatibility logical
		// year of the proposal. Beyond the first 20-round window, repeated
		// sends still need their own joined generation and timeout ring.
		now, then := row.Negotiations.Callback.PlayerRound, row.EndEmbargoOutcome.PlayerRound
		if now < then {
			return ErrNativeSourceFrameUnavailable
		}
		if now-then <= 20 {
			facts.EndEmbargoTimeout = diplomacy.DiplomaticKnown(true)
		}
	}
	proposal, ok := program.Record("DiplomacyProposal", nativeEndEmbargoRecord)
	if !ok || proposal.Record.FirstValue("Type") != "REQUEST_END_EMBARGO" || proposal.Record.FirstValue("Category") != "Request" || proposal.Record.FirstValue("Class") != "Request" || len(proposal.Record.FieldsByKey("Arg1")) != 0 || len(proposal.Record.FieldsByKey("NoHotwar")) != 1 || len(proposal.Record.FieldsByKey("HasEmbargo")) != 1 {
		return nil
	}
	// InvalidNewProposal's remaining guards are not equivalent to checking
	// embargo and war. A catalog with any of these must join their actual
	// inputs before its SendPriority can be used.
	for _, guard := range []string{"Disabled", "HasAlly", "HasBorderIncursion", "IsPirating", "HasEmbassy", "HasHotwar", "HasPeaceTreaty", "HasAlliance", "HasNuclearWeapons", "HasBioWeapons", "HasNanoWeapons", "HasMilitaryAgreement", "HasPollutionAgreement", "HasPollution"} {
		if len(proposal.Record.FieldsByKey(guard)) != 0 {
			return nil
		}
	}
	policy, err := program.Diplomacy(policyID)
	if err != nil {
		return err
	}
	priority, err := nativePolicySendPriority(program, policy, nativeEndEmbargoRecord)
	if err != nil {
		return err
	}
	if priority != nil {
		facts.SendPriorities = map[string]*int64{nativeEndEmbargoRecord: priority}
	}
	return nil
}
