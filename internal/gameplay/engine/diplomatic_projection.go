package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

type OwnNativeDiplomacyObservation struct {
	Commitments      []NativeDiplomaticCommitment      `json:"commitments,omitempty"`
	DirectedAdvances []NativeDirectedAdvanceDisclosure `json:"directed_advances,omitempty"`
	NuclearAttempts  []NativeDiplomaticNuclearAttempt  `json:"nuclear_attempts,omitempty"`
	PolicyPhase      *NativeDiplomaticPolicyPhase      `json:"policy_phase,omitempty"`
	Version          string                            `json:"version"`
	PlayerID         string                            `json:"player_id"`
	GameID           int64                             `json:"game_id"`
	Revision         int64                             `json:"revision"`
	Turn             int                               `json:"turn"`
	RulesHash        string                            `json:"rules_hash"`
	CatalogHash      string                            `json:"catalog_hash"`
	Directions       []OwnNativeDiplomaticDirection    `json:"directions"`
	Pacts            []DiplomaticPact                  `json:"pacts"`
}
type OwnNativeDiplomaticDirection struct {
	FromPlayerID string                 `json:"from_player_id"`
	ToPlayerID   string                 `json:"to_player_id"`
	Generation   uint64                 `json:"generation"`
	Latest       *DiplomaticNegotiation `json:"latest"`
	Embargo      bool                   `json:"embargo"`
	// Only the SENDER sees its active/closed follow-through promise store. A
	// receiver sees actual public message/effect state, never chance/attempts.
	OwnActiveThreats []DiplomaticThreatState `json:"own_active_threats,omitempty"`
	OwnThreats       []DiplomaticThreatSlot  `json:"own_threats,omitempty"`
}

func (i *Inspector) OwnNativeDiplomacy(owner string) *OwnNativeDiplomacyObservation {
	if i == nil || i.runtime == nil || i.runtime.DiplomaticCommandsVersion != rules.OriginalDiplomaticCommandsVersion || i.state.DiplomaticProtocol == nil {
		return nil
	}
	enrolled := false
	for _, policy := range i.state.DiplomaticProtocol.Policies {
		if policy.PlayerID == owner {
			enrolled = true
			break
		}
	}
	if !enrolled {
		return nil
	}
	p := i.state.DiplomaticProtocol
	result := &OwnNativeDiplomacyObservation{Version: p.Version, PlayerID: owner, GameID: p.GameID, Revision: i.state.Revision, Turn: i.state.Phase.Turn, RulesHash: p.RulesHash, CatalogHash: p.CatalogHash, Directions: []OwnNativeDiplomaticDirection{}, Pacts: []DiplomaticPact{}}
	result.Commitments, _ = OwnNativeDiplomaticCommitments(i.state, owner)
	result.DirectedAdvances = nativeDirectedAdvanceDisclosures(i.state, owner)
	for _, policy := range p.Policies {
		if policy.PlayerID == owner {
			result.PolicyPhase = cloneNativeDiplomaticPolicyPhase(policy.PolicyPhase)
			for _, attempt := range policy.NuclearAttempts {
				result.NuclearAttempts = append(result.NuclearAttempts, cloneNativeNuclearAttempt(attempt))
			}
			break
		}
	}
	for _, d := range p.Directions {
		if d.FromPlayerID != owner && d.ToPlayerID != owner {
			continue
		}
		v := OwnNativeDiplomaticDirection{FromPlayerID: d.FromPlayerID, ToPlayerID: d.ToPlayerID, Generation: d.Generation, Latest: cloneDiplomaticNegotiation(d.Latest), Embargo: d.Embargo}
		if d.FromPlayerID == owner {
			v.OwnActiveThreats = append([]DiplomaticThreatState{}, d.ActiveThreats...)
			v.OwnThreats = append([]DiplomaticThreatSlot{}, d.Threats...)
			for n := range v.OwnThreats {
				v.OwnThreats[n].Latest = cloneDiplomaticThreat(d.Threats[n].Latest)
				v.OwnThreats[n].Previous = cloneDiplomaticThreat(d.Threats[n].Previous)
			}
		}
		result.Directions = append(result.Directions, v)
	}
	for _, pact := range p.Pacts {
		if pact.A == owner || pact.B == owner {
			result.Pacts = append(result.Pacts, pact.Clone())
		}
	}
	return result
}
