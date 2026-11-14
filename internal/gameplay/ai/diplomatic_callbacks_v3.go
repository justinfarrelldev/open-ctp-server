package ai

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Own callback coefficients only. ExecuteThreat initializes its local outputs
// to zero before optional getters, whereas GetViolationRegardCost does NOT.
// Therefore an absent rejection coefficient stays unavailable, not guessed0.
// This V3-only source closure leaves old V1/V2 checkpoints byte-compatible.
type NativeDiplomaticRejectionCost struct {
	Term   string `json:"term"`
	Regard *int64 `json:"regard"`
}
type NativeDiplomaticCallbackPolicy struct {
	HasPactTrustBonus int64                           `json:"has_pact_trust_bonus,omitempty"`
	Rejections        []NativeDiplomaticRejectionCost `json:"rejections"`
	WarRegard         int64                           `json:"war_regard"`
	WarTrust          int64                           `json:"war_trust"`
	EmbargoRegard     int64                           `json:"embargo_regard"`
	EmbargoTrust      int64                           `json:"embargo_trust"`
	NukeRegard        int64                           `json:"nuke_regard"`
	NukeTrust         int64                           `json:"nuke_trust"`
}
type NativeDiplomaticCallbackSource struct {
	Default NativeDiplomaticCallbackPolicy `json:"default"`
	Friend  NativeDiplomaticCallbackPolicy `json:"friend"`
	Provoke NativeDiplomaticCallbackPolicy `json:"provoke"`
}

func nativeDiplomaticProposalTerm(id string) string {
	switch strings.ToUpper(id) {
	case "PROPOSAL_TREATY_PEACE":
		return "peace"
	case "PROPOSAL_TREATY_CEASEFIRE":
		return "ceasefire"
	case "PROPOSAL_TREATY_TRADE_PACT":
		return "trade"
	case "PROPOSAL_TREATY_RESEARCH_PACT":
		return "research-pact"
	case "PROPOSAL_TREATY_POLLUTION_PACT":
		return "pollution-pact"
	case "PROPOSAL_TREATY_MILITARY_PACT":
		return "military-pact"
	case "PROPOSAL_TREATY_ALLIANCE":
		return "alliance"
	case "PROPOSAL_OFFER_MAP":
		return "offer-map"
	case "PROPOSAL_REQUEST_MAP":
		return "request-map"
	case "PROPOSAL_OFFER_GIVE_GOLD":
		return "offer-give-gold"
	case "PROPOSAL_REQUEST_GIVE_GOLD":
		return "request-give-gold"
	case "PROPOSAL_OFFER_GIVE_ADVANCE":
		return "offer-give-advance"
	case "PROPOSAL_REQUEST_GIVE_ADVANCE":
		return "request-give-advance"
	case "PROPOSAL_OFFER_STOP_RESEARCH":
		return "offer-stop-research"
	case "PROPOSAL_REQUEST_STOP_RESEARCH":
		return "request-stop-research"
	default:
		return ""
	}
}
func compileNativeDiplomaticCallbacks(ctx context.Context, p *rules.OriginalAIProgram) (NativeDiplomaticCallbackSource, error) {
	var result NativeDiplomaticCallbackSource
	if ctx == nil || p == nil {
		return result, fmt.Errorf("native own callbacks require pinned source/context")
	}
	for _, item := range []struct {
		id   string
		dest *NativeDiplomaticCallbackPolicy
	}{{"DIPLOMACY_DEFAULT", &result.Default}, {"DIPLOMACY_MAKE_FRIEND", &result.Friend}, {"DIPLOMACY_PROVOKE_WAR", &result.Provoke}} {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		policy, err := p.Diplomacy(item.id)
		if err != nil {
			return result, err
		}
		item.dest.Rejections = []NativeDiplomaticRejectionCost{}
		for _, element := range policy.Elements("ProposalElement") {
			term := nativeDiplomaticProposalTerm(element.FirstValue("Proposal"))
			if term == "" {
				continue
			}
			row := NativeDiplomaticRejectionCost{Term: term}
			if raw := element.FirstValue("ViolationRegardCost"); raw != "" {
				value, err := strconv.ParseInt(raw, 10, 32)
				if err != nil {
					return result, err
				}
				row.Regard = &value
			}
			item.dest.Rejections = append(item.dest.Rejections, row)
		}
		for _, field := range []struct {
			key  string
			dest *int64
		}{{"HasPactTrustBonus", &item.dest.HasPactTrustBonus}, {"PreemptiveAttackRegardCost", &item.dest.WarRegard}, {"PreemptiveAttackTrustCost", &item.dest.WarTrust}, {"EmbargoTradeRegardCost", &item.dest.EmbargoRegard}, {"FollowThroughTrustBonus", &item.dest.EmbargoTrust}, {"NukeCityRegardCost", &item.dest.NukeRegard}, {"UsedNukesTrustCost", &item.dest.NukeTrust}} {
			if raw, present := policy.Scalar(field.key); present {
				value, err := strconv.ParseInt(raw, 10, 32)
				if err != nil {
					return result, err
				}
				*field.dest = value
			}
		}
	}
	return result, nil
}
func (s NativeDiplomaticCallbackSource) state(id string) (NativeDiplomaticCallbackPolicy, error) {
	switch id {
	case "DIPLOMACY_DEFAULT":
		return s.Default, nil
	case "DIPLOMACY_MAKE_FRIEND":
		return s.Friend, nil
	case "DIPLOMACY_PROVOKE_WAR":
		return s.Provoke, nil
	}
	return NativeDiplomaticCallbackPolicy{}, fmt.Errorf("unsupported native own callback state")
}
func applyNativeOwnNegotiationCallback(ctx context.Context, s *NativeDiplomaticState, peer *PersistentDiplomaticPeer, f engine.AIDiplomaticObservation) error {
	e := f.Native.Negotiation
	senderRejection := e.Stage == "sender-rejected" && f.PlayerID == f.FromPlayerID
	receiverThreat := e.Stage == "threat-rejected" && f.PlayerID == f.ToPlayerID
	if !senderRejection && !receiverThreat {
		return nil
	}
	policy, err := s.Callbacks.state(peer.DiplomacyState)
	if err != nil {
		return err
	}
	var delta int64
	explanation := "REGARD_EVENT_NEGATIVE_SENDER_DIPLOMACY_RESULT"
	if senderRejection {
		var cost *int64
		for _, row := range policy.Rejections {
			if row.Term == f.Term {
				cost = row.Regard
				break
			}
		}
		if cost == nil {
			peer.RegardComplete = false
			return nil
		}
		delta = *cost / 3 // signed native integer division, not floating round/floor
		if delta > 0 {
			return nil
		}
	} else {
		explanation = "REGARD_EVENT_NEGATIVE_RECEIVER_DIPLOMACY_RESULT"
		if e.Threat == nil {
			return fmt.Errorf("native threat callback lacks actual threat")
		}
		var trust int64
		switch e.Threat.Kind {
		case "declare-war":
			delta = policy.WarRegard
			trust = policy.WarTrust / 2
		case "trade-embargo":
			delta = policy.EmbargoRegard
			trust = -policy.EmbargoTrust / 2
		case "destroy-city":
			delta = policy.NukeRegard
			trust = policy.NukeTrust / 2
		default:
			return fmt.Errorf("unsupported native own threat callback")
		}
		peer.Trust, err = retail.ApplyDiplomaticTrustChange(peer.Trust, trust)
		if err != nil {
			return err
		}
	}
	event, err := retail.NewDiplomaticRegardEvent(int64(f.Turn), delta, 0, explanation)
	if err != nil {
		return err
	}
	peer.Influences, err = addSummarizedRegard(peer.Influences, retail.RegardDiplomacy, event)
	return err
}
