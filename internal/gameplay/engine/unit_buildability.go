package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

const PlayerUnitBuildabilityVersion = "ctp2-owned-player-unit-buildability-v1"

type PlayerUnitBuildDecision struct {
	ID       string `json:"id"`
	Known    bool   `json:"known"`
	CanBuild bool   `json:"can_build"`
}

// This is player-level DB eligibility, NOT city permission, costs, queue space,
// or a grant to execute. Canonical callers may publish only to PlayerID.
type PlayerUnitBuildability struct {
	Schema    string                    `json:"schema"`
	PlayerID  string                    `json:"player_id"`
	RulesHash string                    `json:"rules_hash"`
	Revision  int64                     `json:"revision"`
	Turn      int                       `json:"turn"`
	Units     []PlayerUnitBuildDecision `json:"units"`
}

type playerUnitBuildFacts struct {
	known                                    bool
	advances                                 map[string]bool
	government                               string
	ownSlaves, ownSlaver, ownNoSlaves        bool
	nukesBanned, slaveryBanned, parksEnabled bool
}

// Prepare once for a whole readonly catalog, append, or atomic queue edit. It
// reads no foreign army roster, history, city economics or private advances.
func preparePlayerUnitBuildFacts(state State, runtime *rules.RuntimeRules, actor string) *playerUnitBuildFacts {
	if runtime == nil || runtime.UnitBuildPolicyVersion != rules.OriginalUnitBuildPolicyVersion || actor == "" {
		return nil
	}
	facts := &playerUnitBuildFacts{}
	playerKnown := false
	for _, player := range state.Players {
		if player.ID == actor {
			playerKnown = true
			break
		}
	}
	nation := nationForID(&state, nationForPlayer(state, actor))
	if !playerKnown || nation == nil {
		return facts
	}
	facts.government = nation.GovernmentID
	facts.advances = make(map[string]bool, len(nation.Advances))
	for _, id := range nation.Advances {
		facts.advances[id] = true
	}
	for _, definition := range runtime.Units {
		if definition.Buildability == nil {
			return facts
		}
	}
	for _, unit := range state.Units {
		if unit.OwnerID != actor {
			continue
		}
		definition, known := runtime.Unit(unit.TypeID)
		if !known || definition.Buildability == nil {
			return facts
		}
		flags := definition.Buildability
		facts.ownNoSlaves = facts.ownNoSlaves || flags.NoSlaves
		facts.ownSlaver = facts.ownSlaver || flags.SlaveRaids || flags.SettlerSlaveRaids
	}
	for _, city := range state.Cities {
		if city.OwnerID == actor && city.Specialists["POP_SLAVE"] > 0 {
			facts.ownSlaves = true
		}
	}
	facts.nukesBanned = NuclearAttacksEliminated(state, actor)
	facts.slaveryBanned = anyActiveWonderEffect(state, EffectFreeSlaves) || anyActiveWonderEffect(state, EffectProhibitSlavers)
	facts.parksEnabled = anyActiveWonderEffect(state, EffectEnableParkRangers)
	facts.known = true
	return facts
}
func (facts *playerUnitBuildFacts) decide(unit rules.RuntimeUnitDefinition) PlayerUnitBuildDecision {
	result := PlayerUnitBuildDecision{ID: unit.ID}
	if facts == nil || !facts.known || unit.Buildability == nil {
		return result
	}
	result.Known = true
	for _, advance := range unit.Prerequisites {
		if !facts.advances[advance] {
			return result
		}
	}
	for _, advance := range unit.ObsoleteBy {
		if facts.advances[advance] {
			return result
		}
	}
	flags := unit.Buildability
	if flags.Excluded || flags.CantBuild {
		return result
	}
	governments := unitRequiredGovernmentIDs(unit)
	if len(governments) > 0 {
		if facts.government == "" {
			result.Known = false
			return result
		}
		if !containsString(governments, facts.government) {
			return result
		}
	}
	if flags.NuclearAttack && facts.nukesBanned {
		return result
	}
	if (flags.SlaveRaids || flags.SettlerSlaveRaids || flags.SlaveUprising) && facts.slaveryBanned {
		return result
	}
	if (flags.SlaveRaids || flags.SettlerSlaveRaids) && facts.ownNoSlaves {
		return result
	}
	// Correct the native one-way NoSlaves/settler-raider PRETEST. No universal
	// post-gift/completion ownership-invariant claim is made (see AI-050).
	if flags.NoSlaves && (facts.ownSlaves || facts.ownSlaver) {
		return result
	}
	if flags.CreateParks && !facts.parksEnabled {
		return result
	}
	result.CanBuild = true
	return result
}

// The Inspector already owns one immutable rules/state revision. Keep lazy
// owner-only derived facts there, not in gameplay authority or cross-turn work.
// A lock permits concurrent readonly catalog/quote requests on that snapshot.
func (i *Inspector) playerBuildFactsFor(actor string) *playerUnitBuildFacts {
	if i == nil || i.runtime == nil || i.runtime.UnitBuildPolicyVersion != rules.OriginalUnitBuildPolicyVersion {
		return nil
	}
	i.playerBuildMu.Lock()
	defer i.playerBuildMu.Unlock()
	if facts, present := i.playerBuild[actor]; present {
		return facts
	}
	facts := preparePlayerUnitBuildFacts(i.state, i.runtime, actor)
	// Arbitrary unknown actor strings must not grow this snapshot cache.
	if facts == nil || facts.advances == nil {
		return facts
	}
	if i.playerBuild == nil {
		i.playerBuild = make(map[string]*playerUnitBuildFacts)
	}
	i.playerBuild[actor] = facts
	return facts
}

func (i *Inspector) PlayerUnitBuildability(actor string) *PlayerUnitBuildability {
	if i == nil {
		return nil
	}
	facts := i.playerBuildFactsFor(actor)
	if facts == nil || !facts.known {
		return nil
	}
	result := &PlayerUnitBuildability{Schema: PlayerUnitBuildabilityVersion, PlayerID: actor, RulesHash: i.state.Rules.ContentHash, Revision: i.state.Revision, Turn: i.state.Phase.Turn, Units: []PlayerUnitBuildDecision{}}
	for _, unit := range i.runtime.Units {
		result.Units = append(result.Units, facts.decide(unit))
	}
	return result
}
