package engine

import (
	"encoding/json"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// The ordinary directional generation, not the country turn, owns initiative.
func nativeReplyActor(n *DiplomaticNegotiation) string {
	if n == nil {
		return ""
	}
	switch n.Stage {
	case diplomaticAwaitSender:
		if n.Proposal.Counter != nil {
			return n.Proposal.FromPlayerID
		}
	case diplomaticReceiverRejected:
		if nativeReceiverRejected(n, n.Proposal.ToPlayerID) {
			return n.Proposal.FromPlayerID
		}
	case diplomaticThreatPending:
		if n.Proposal.Threat != nil {
			return n.Proposal.ToPlayerID
		}
	case diplomaticAwaitReceiver:
		if n.Proposal.Counter == nil && n.Proposal.Threat == nil {
			return n.Proposal.ToPlayerID
		}
	}
	return ""
}

func nativeReplyKind(kind string) bool {
	return kind == CommandRespondAgreement || kind == CommandCounterAgreement || kind == CommandRespondThreat || kind == CommandThreatenAgreement
}

func nativeReplyAllowed(n *DiplomaticNegotiation, actor, kind string, raw json.RawMessage) bool {
	if actor == "" || n == nil || nativeReplyActor(n) != actor {
		return false
	}
	var id string
	var accept bool
	switch kind {
	case CommandCounterAgreement:
		var second DiplomaticTerm
		if n.Stage != diplomaticAwaitReceiver || n.Proposal.InitialSecond != nil || decodeDiplomaticRequiredObject(raw, map[string]any{"proposal_id": &id, "second": &second}) != nil || ValidateNativeDiplomaticTermShape(second) != nil {
			return false
		}
	case CommandThreatenAgreement:
		var detail DiplomaticThreatDetail
		if (n.Stage != diplomaticAwaitSender && n.Stage != diplomaticReceiverRejected) || n.Proposal.InitialSecond != nil || decodeDiplomaticRequiredObject(raw, map[string]any{"proposal_id": &id, "threat": &detail}) != nil || !validDiplomaticThreatKind(detail.Kind) {
			return false
		}
	case CommandRespondAgreement, CommandRespondThreat:
		if (kind == CommandRespondThreat) != (n.Stage == diplomaticThreatPending) || decodeDiplomaticRequiredObject(raw, map[string]any{"proposal_id": &id, "accept": &accept}) != nil || n.Stage == diplomaticReceiverRejected && accept {
			return false
		}
	default:
		return false
	}
	return id == n.Proposal.ID
}

// Bind every answer to its particular initiative; a counter and a later reply
// to a threat can share both the recipient and the original Shown serial.
func (task NativeSourceProposalResponseTask) OrdinaryBody() (string, json.RawMessage, error) {
	kind := task.Action
	if kind == "" {
		kind = CommandRespondAgreement
	}
	fields := map[string]any{"proposal_id": task.ProposalID}
	switch kind {
	case CommandRespondAgreement, CommandRespondThreat:
		fields["accept"] = task.Accept
	case CommandCounterAgreement:
		fields["second"] = DiplomaticTerm{Kind: task.Term}
	case CommandThreatenAgreement:
		fields["threat"] = DiplomaticThreatDetail{Kind: task.Term, CityID: task.CityID}
	default:
		return "", nil, fmt.Errorf("invalid negotiation reply action")
	}
	raw, err := sortedSourceBody(fields)
	return kind, raw, err
}

func nativeFairNegotiationReply(s State, n *DiplomaticNegotiation, task *NativeSourceProposalResponseTask, program *rules.OriginalAIProgram) bool {
	actor := task.ReceiverID
	other := n.Proposal.FromPlayerID
	if actor == other {
		other = n.Proposal.ToPlayerID
	}
	row := nativeDiplomaticParticipantFor(&s, actor)
	if row == nil {
		return false
	}
	peer := diplomacy.ParticipantPeerFor(&row.Core, other)
	if peer == nil {
		return false
	}
	if _, err := program.Diplomacy(peer.PolicyID); err != nil {
		return false
	}
	friendly := peer.RegardComplete && peer.Regard.Effective >= diplomacy.DiplomaticNeutralRegard
	hostile := peer.WarDesire.Known && peer.WarDesire.Value || peer.RegardComplete && peer.Regard.Effective <= diplomacy.DiplomaticColdwarRegard
	switch n.Stage {
	case diplomaticAwaitReceiver:
		a, b, known := nativeSourceProposalResponsePriorities(program, peer.PolicyID, nativeSourceOfferTermRecord(n.Proposal.Kind))
		task.Accept = known && friendly && !hostile && a >= b
		if task.Accept && !nativeReplyCanPromise(s, actor, n.Proposal) {
			task.Accept = false
			return true
		}
		if n.Proposal.InitialSecond == nil && !hostile {
			switch n.Proposal.Kind {
			case "request-end-embargo":
				if nativeDiplomaticEmbargo(s, actor, other) && nativeDiplomaticEmbargo(s, other, actor) {
					task.Action, task.Term, task.Accept = CommandCounterAgreement, "offer-end-embargo", false
					return true
				}
			case "peace":
				if peer.LastIncursion != nil && s.DiplomaticProtocol.Commitments != nil && row.BeginCaches != nil && row.BeginCaches.LastReset != nil && *peer.LastIncursion == int64(row.BeginCaches.LastReset.PlayerRound) {
					task.Action, task.Term, task.Accept = CommandCounterAgreement, "offer-withdraw-troops", false
					return true
				}
			}
		}
		if !task.Accept && n.Proposal.InitialSecond == nil && !hostile && !playersAtWar(s, actor, other) && n.Proposal.Kind != "peace" && !NativeDiplomaticPactActive(s, actor, other, "peace") {
			task.Action, task.Term = CommandCounterAgreement, "peace"
		}
	case diplomaticAwaitSender, diplomaticReceiverRejected:
		if hostile && n.Proposal.InitialSecond == nil && nativeActiveThreatCount(s.DiplomaticProtocol, actor) < NativeDiplomaticActiveThreatCapacity {
			task.Action, task.Term = CommandThreatenAgreement, "trade-embargo"
			if peer.WarDesire.Known && peer.WarDesire.Value && !playersAtWar(s, actor, other) {
				task.Term = "declare-war"
			} else if playersAtWar(s, actor, other) && nativeOwnNuclearWeapons(s, actor) {
				r, err := runtimeRulesForState(s)
				if err == nil && r != nil && r.NativeNuclearAttack != nil {
					for _, seen := range s.Fog {
						if seen.PlayerID == actor && seen.CityOwnerID == other && seen.CityID != "" && (task.CityID == "" || seen.CityID < task.CityID) {
							task.CityID = seen.CityID
						}
					}
					if task.CityID != "" {
						task.Term = "destroy-city"
					}
				}
			}
		} else if n.Stage == diplomaticAwaitSender && n.Proposal.Counter != nil {
			second := n.Proposal.Counter.Second
			accept, reject, known := nativeSourceProposalResponsePriorities(program, peer.PolicyID, nativeSourceOfferTermRecord(second.Kind))
			task.Accept = friendly && known && accept >= reject

		}
	case diplomaticThreatPending:
		task.Action = CommandRespondThreat
		task.Accept = friendly && !hostile
		if nation := nationForID(&s, row.NationID); nation != nil && nation.NativeParticipant != nil && nation.NativeParticipant.MapAnalysis != nil {
			analysis := nation.NativeParticipant.MapAnalysis
			for _, risk := range analysis.PeerRisks {
				if risk.PlayerID == other && risk.Percent != nil && *risk.Percent >= 50 {
					task.Accept = true
				}
			}
			if n.Proposal.Threat.Kind == "destroy-city" {
				for _, total := range analysis.PeerTotals {
					if total.PlayerID == other && total.ObservedNuclearWeapons != nil && *total.ObservedNuclearWeapons > 0 {
						task.Accept = true
					}
				}
			}
		}
	default:
		return false
	}
	if task.Accept && !nativeReplyCanPromise(s, actor, n.Proposal) {
		task.Accept = false
	}
	return true
}

func nativeChangedNegotiationTerminal(n *DiplomaticNegotiation, turn int) bool {
	if n == nil || n.ResolvedTurn == nil || *n.ResolvedTurn != turn || n.ResponseAccept == nil {
		return false
	}
	p := n.Proposal
	if p.Counter != nil {
		return n.ResponsePlayerID == p.FromPlayerID && ((n.Stage == diplomaticAccepted && *n.ResponseAccept) || (n.Stage == diplomaticSenderRejected && !*n.ResponseAccept))
	}
	return p.Threat != nil && n.ResponsePlayerID == p.ToPlayerID && ((n.Stage == diplomaticThreatAccepted && *n.ResponseAccept) || (n.Stage == diplomaticThreatRejected && !*n.ResponseAccept))
}

// Ordinary human proposals do not create a robot sender traversal. Consume
// one published message at a time at a quiescent dispatch boundary of either
// party. A human can therefore negotiate without passing the country turn.
func nativeOrdinaryInbox(s State) *DiplomaticNegotiation {
	actor := nativeSourceActiveProposalSender(s)
	if actor == "" || s.Phase.ResolutionLocked || s.DiplomaticProtocol == nil || s.NativeSourceTurn.Events.Current != nil || s.NativeSourceTurn.Events.Pause != "" {
		return nil
	}
	if _, c := nativeSourceResponseCycle(s, actor); c != nil {
		return nil
	}
	player, ok := playerByIDValue(s, actor)
	if !ok || player.Lifecycle != PlayerActive {
		return nil
	}
	var next *DiplomaticNegotiation
	for _, d := range s.DiplomaticProtocol.Directions {
		n := d.Latest
		if n == nil || n.Proposal.FromPlayerID != actor && n.Proposal.ToPlayerID != actor || nativeReplyActor(n) == "" || d.Generation == 0 || n.Proposal.ProtocolGeneration != d.Generation {
			continue
		}
		receiver, ok := playerByIDValue(s, n.Proposal.ToPlayerID)
		if !ok || receiver.Controller != ControllerAI || receiver.Lifecycle != PlayerActive {
			continue
		}
		sender, ok := playerByIDValue(s, n.Proposal.FromPlayerID)
		if !ok || sender.Controller != ControllerHuman || sender.Lifecycle != PlayerActive {
			continue
		}
		if next == nil || n.Proposal.CreatedTurn < next.Proposal.CreatedTurn || n.Proposal.CreatedTurn == next.Proposal.CreatedTurn && n.Proposal.ID < next.Proposal.ID {
			next = n
		}
	}
	return next
}

// Never accept terms whose effect is not implemented, or promise resources
// from the observer's treasury/tech pool that the observer doesn't own.
func nativeReplyCanPromise(s State, actor string, p DiplomaticProposal) bool {
	terms, err := p.EffectiveOrderedTerms()
	if err != nil {
		return false
	}
	own := nationForID(&s, nationForPlayer(s, actor))
	gold := 0
	if own != nil {
		gold = own.Gold
	}
	for _, t := range terms {
		if nativeMapTerm(t.Kind) && (nativeMapRecipient(&s, p.FromPlayerID) == nil || nativeMapRecipient(&s, p.ToPlayerID) == nil) {
			return false
		}
		if nativeCommitmentTerm(t.Kind) && (s.DiplomaticProtocol == nil || s.DiplomaticProtocol.Commitments == nil) {
			return false
		}
		if validateNativeDiplomaticTerm(s, t) != nil {
			return false
		}

		giver, _ := nativeTermTransferParties(p, t)
		if giver != actor {
			continue
		}
		switch nativeCommitmentKind(t.Kind) {
		case "give-city":
			id := *t.Argument.CityID
			city, ok := cityByID(s, id)
			if !ok || city.OwnerID != actor || ownerCityCount(s, actor) <= 1 || (len(terms) == 1 && p.Threat == nil) {
				return false
			}
			for _, u := range s.Units {
				if u.OwnerID == actor && !u.InSpace && u.TileID == city.TileID {
					return false
				}
			}
		case "honor-military-agreement", "break-agreement", "declare-war":
			third := *t.Argument.PlayerID
			if validateDiplomaticTermReference(s, actor, p, t) != nil {
				return false
			}
			row := nativeDiplomaticParticipantFor(&s, actor)
			if row == nil {
				return false
			}
			peer := diplomacy.ParticipantPeerFor(&row.Core, third)
			if peer == nil || !(peer.WarDesire.Known && peer.WarDesire.Value || playersAtWar(s, actor, third)) {
				return false
			}
		}
		if nativeGoldTerm(t.Kind) {
			amount := *t.Argument.Gold
			if amount > gold {
				return false
			}
			gold -= amount
		}
		if nativeAdvanceTerm(t.Kind) && (own == nil || !containsString(own.Advances, t.AdvanceID)) {
			return false
		}
	}
	return true
}
