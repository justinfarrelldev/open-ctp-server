package ai

import (
	"context"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"strconv"
	"strings"
)

// The tiny immutable source closure permits program-free structural batch
// replay. Public planners recompile/compare it against the ACTUAL pinned cohort;
// it is never authority for foreign policy or an alternative rule catalog.
type DiplomaticViolationPolicySnapshot struct{ Regard, Trust *int64 }
type DiplomaticStatePolicySnapshot struct {
	PeaceViolation             DiplomaticViolationPolicySnapshot              `json:"peace_violation"`
	TradeViolation             DiplomaticViolationPolicySnapshot              `json:"trade_violation"`
	Decays                     [retail.RegardCategoryCount]retail.RegardDecay `json:"decays"`
	NoWarTrustBonus            *int64                                         `json:"no_war_trust_bonus"`
	FollowThroughTrustBonus    *int64                                         `json:"follow_through_trust_bonus"`
	PreemptiveAttackRegardCost *int64                                         `json:"preemptive_attack_regard_cost"`
	PreemptiveAttackTrustCost  *int64                                         `json:"preemptive_attack_trust_cost"`
}
type DiplomaticSourceSnapshot struct {
	CatalogHash string                        `json:"catalog_hash"`
	Traits      retail.DiplomaticPersonality  `json:"traits"`
	Default     DiplomaticStatePolicySnapshot `json:"default"`
	Friend      DiplomaticStatePolicySnapshot `json:"friend"`
	Provoke     DiplomaticStatePolicySnapshot `json:"provoke"`
}

func compileDiplomaticSourceSnapshot(ctx context.Context, p *rules.OriginalAIProgram, personality string) (DiplomaticSourceSnapshot, error) {
	if ctx == nil {
		return DiplomaticSourceSnapshot{}, fmt.Errorf("diplomatic source requires context")
	}
	if err := ctx.Err(); err != nil {
		return DiplomaticSourceSnapshot{}, err
	}
	_, traits, err := originalDiplomaticTraits(p, personality)
	if err != nil {
		return DiplomaticSourceSnapshot{}, err
	}
	result := DiplomaticSourceSnapshot{CatalogHash: p.ContentHash(), Traits: traits}
	for _, item := range []struct {
		id   string
		dest *DiplomaticStatePolicySnapshot
	}{{"DIPLOMACY_DEFAULT", &result.Default}, {"DIPLOMACY_MAKE_FRIEND", &result.Friend}, {"DIPLOMACY_PROVOKE_WAR", &result.Provoke}} {
		policy, err := p.Diplomacy(item.id)
		if err != nil {
			return DiplomaticSourceSnapshot{}, err
		}
		for _, slot := range []struct {
			id     string
			target *DiplomaticViolationPolicySnapshot
		}{{"PROPOSAL_TREATY_PEACE", &item.dest.PeaceViolation}, {"PROPOSAL_TREATY_TRADE_PACT", &item.dest.TradeViolation}} {
			for _, element := range policy.Elements("ProposalElement") {
				if !strings.EqualFold(element.FirstValue("Proposal"), slot.id) {
					continue
				}
				for _, field := range []struct {
					key    string
					target **int64
				}{{"ViolationRegardCost", &slot.target.Regard}, {"ViolationTrustCost", &slot.target.Trust}} {
					raw := element.FirstValue(field.key)
					if raw == "" {
						continue
					}
					value, err := strconv.ParseInt(raw, 10, 32)
					if err != nil {
						return DiplomaticSourceSnapshot{}, err
					}
					*field.target = &value
				}
			}
		}
		decays, err := OriginalDiplomaticRegardDecays(policy)
		if err != nil {
			return DiplomaticSourceSnapshot{}, err
		}
		for n, d := range decays {
			item.dest.Decays[n] = *d
		}
		for _, field := range []struct {
			key  string
			dest **int64
		}{{"NoWarTrustBonus", &item.dest.NoWarTrustBonus}, {"FollowThroughTrustBonus", &item.dest.FollowThroughTrustBonus}, {"PreemptiveAttackRegardCost", &item.dest.PreemptiveAttackRegardCost}, {"PreemptiveAttackTrustCost", &item.dest.PreemptiveAttackTrustCost}} {
			raw, present := policy.Scalar(field.key)
			if !present {
				continue
			}
			value, err := strconv.ParseInt(raw, 10, 32)
			if err != nil {
				return DiplomaticSourceSnapshot{}, err
			}
			*field.dest = &value
		}
	}
	return result, nil
}
func (s DiplomaticSourceSnapshot) state(id string) (DiplomaticStatePolicySnapshot, error) {
	switch id {
	case "DIPLOMACY_DEFAULT":
		return s.Default, nil
	case "DIPLOMACY_MAKE_FRIEND":
		return s.Friend, nil
	case "DIPLOMACY_PROVOKE_WAR":
		return s.Provoke, nil
	}
	return DiplomaticStatePolicySnapshot{}, fmt.Errorf("unsupported source diplomatic state")
}
func optionalDiplomaticValue(value *int64) int64 {
	if value == nil {
		return 0
	}
	return *value
}

type DiplomaticMotivationPolicySnapshot struct {
	MakeFriend   *int64 `json:"make_friend"`
	Gold         *int64 `json:"gold"`
	EnlistFriend *int64 `json:"enlist_friend"`
}

func compileDiplomaticMotivationPolicy(strategy *rules.OriginalAIEffectiveRecord) (DiplomaticMotivationPolicySnapshot, error) {
	var result DiplomaticMotivationPolicySnapshot
	for _, f := range []struct {
		key  string
		dest **int64
	}{{"DesireMakeFriend", &result.MakeFriend}, {"DesireGold", &result.Gold}, {"DesireEnlistFriend", &result.EnlistFriend}} {
		raw, known := strategy.Scalar(f.key)
		if !known {
			continue
		}
		value, err := strconv.ParseInt(raw, 10, 32)
		if err != nil {
			return result, err
		}
		*f.dest = &value
	}
	return result, nil
}
