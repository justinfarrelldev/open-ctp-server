package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const nativeEndEmbargoRecord = "PROPOSAL_REQUEST_END_EMBARGO"

// Foreigner::GetNewProposalTimeout uses the sender's most recent attempt of
// this term, not the last arbitrary Latest. Only a complete directional prefix
// can certify no attempt or an expired timeout.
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
	prefix, known := nativeSourceOfferPrefix(s, actor, receiver)
	if known && nativeSourceIncomingHistoryKnown(s, actor, receiver) {
		if len(prefix) == 0 {
			facts.EndEmbargoTimeout = diplomacy.DiplomaticKnown(false)
		} else if row := nativeDiplomaticParticipantFor(&s, actor); row != nil && row.Negotiations != nil {
			facts.EndEmbargoTimeout = nativeSourceProposalTimedOut(prefix, nativeEndEmbargoTerms, int64(row.Negotiations.Callback.PlayerRound), 20)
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
		if facts.SendPriorities == nil {
			facts.SendPriorities = make(map[string]*int64)
		}
		facts.SendPriorities[nativeEndEmbargoRecord] = priority
	}
	return nil
}
