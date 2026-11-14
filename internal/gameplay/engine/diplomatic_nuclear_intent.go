package engine

import (
	"context"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const NativeDiplomaticNuclearIntentVersion = "ctp2-source-diplomatic-nuclear-intent-v1"

// One latest attempt per peer is a bounded diagnostic and replay highwater, NOT
// lifetime launch history. Real outcomes belong to the immutable owner journal.
// Only the actual SetDiplomaticState phase can create an attempt.
type NativeDiplomaticNuclearAttempt struct {
	Version         string                          `json:"version"`
	PlayerID        string                          `json:"player_id"`
	TargetPlayerID  string                          `json:"target_player_id"`
	PhaseGeneration uint64                          `json:"phase_generation"`
	Threat          NativeDiplomaticThreatReference `json:"threat"`
	CreatedTurn     int                             `json:"created_turn"`
	Status          string                          `json:"status"`
	EndedTurn       *int                            `json:"ended_turn"`
	Intent          *NativeDiplomaticNuclearIntent  `json:"intent"`
}

type NativeDiplomaticNuclearIntent struct {
	GameID       int64                           `json:"game_id"`
	RulesHash    string                          `json:"rules_hash"`
	CatalogHash  string                          `json:"catalog_hash"`
	Request      NativeNuclearAttackRequest      `json:"request"`
	UnitTypeID   string                          `json:"unit_type_id"`
	ArmyID       string                          `json:"army_id"`
	Members      []NativeDiplomaticNuclearMember `json:"members"`
	TargetTypeID string                          `json:"target_type_id"`
}
type NativeDiplomaticNuclearMember struct {
	UnitID string `json:"unit_id"`
	TypeID string `json:"type_id"`
}

func (a *NativeDiplomaticNuclearAttempt) UnmarshalJSON(raw []byte) error {
	var v NativeDiplomaticNuclearAttempt
	if err := decodeDiplomaticNullableObject(raw, map[string]any{"version": &v.Version, "player_id": &v.PlayerID, "target_player_id": &v.TargetPlayerID, "phase_generation": &v.PhaseGeneration, "threat": &v.Threat, "created_turn": &v.CreatedTurn, "status": &v.Status, "ended_turn": &v.EndedTurn, "intent": &v.Intent}, nil, map[string]bool{"ended_turn": true, "intent": true}); err != nil {
		return err
	}
	*a = v
	return nil
}
func (a *NativeDiplomaticNuclearIntent) UnmarshalJSON(raw []byte) error {
	type plain NativeDiplomaticNuclearIntent
	var v plain
	if err := decodeNativeGenesisObject(raw, &v); err != nil {
		return err
	}
	*a = NativeDiplomaticNuclearIntent(v)
	return nil
}
func (a *NativeDiplomaticNuclearMember) UnmarshalJSON(raw []byte) error {
	var v NativeDiplomaticNuclearMember
	if err := decodeDiplomaticRequiredObject(raw, map[string]any{"unit_id": &v.UnitID, "type_id": &v.TypeID}); err != nil {
		return err
	}
	*a = v
	return nil
}
func cloneNativeNuclearAttempt(a NativeDiplomaticNuclearAttempt) NativeDiplomaticNuclearAttempt {
	if a.EndedTurn != nil {
		v := *a.EndedTurn
		a.EndedTurn = &v
	}
	if a.Intent != nil {
		v := *a.Intent
		v.Members = append([]NativeDiplomaticNuclearMember{}, v.Members...)
		a.Intent = &v
	}
	return a
}
func nativeOwnNuclearWeapons(s State, actor string) bool {
	for _, u := range s.Units {
		if u.OwnerID == actor && hasEffect(u.Effects, EffectNuclearAttack) {
			return true
		}
	}
	return false
}
func nativePhaseHasWarThreat(refs []NativeDiplomaticThreatReference) bool {
	for _, ref := range refs {
		if ref.Kind == "declare-war" {
			return true
		}
	}
	return false
}

func nativeDisclosedNuclearTarget(s State, actor, target, cityID string) *City {
	visible := MovementSight(s, actor, true)
	for _, city := range s.Cities {
		if city.ID == cityID && city.OwnerID == target && visible[city.TileID] {
			v := city
			return &v
		}
	}
	return nil
}

// Validate required shared physics BEFORE compound RNG, not by executing and
// discarding an ordinary nuke (which would inspect hidden immunity/outcomes).
func prepareNativeDestroyPhysics(ctx context.Context, s State, actor, target string, refs []NativeDiplomaticThreatReference) (*NativeNuclearAttackPreflight, error) {
	for _, ref := range refs {
		if ref.Kind != "destroy-city" {
			continue
		}
		d := nativeDirection(s.DiplomaticProtocol, actor, target, false)
		t := oldestNativeActiveThreat(d, "destroy-city")
		if t == nil || !nativeOwnNuclearWeapons(s, actor) || !playersAtWar(s, actor, target) && !nativePhaseHasWarThreat(refs) || nativeDisclosedNuclearTarget(s, actor, target, t.Detail.CityID) == nil {
			return nil, nil
		}
		if _, err := SourceActorUnitRoster(s, actor); err != nil {
			return nil, err
		}
		return PrepareNativeNuclearAttack(ctx, s, actor)
	}
	return nil, nil
}
func nativeNuclearAttemptSlot(p *DiplomaticParticipantPolicy, target string) int {
	for n, a := range p.NuclearAttempts {
		if a.TargetPlayerID == target {
			return n
		}
	}
	return -1
}
func validateNativeDestroyAttemptCapacity(p *DiplomaticParticipantPolicy, target string, phase uint64) error {
	n := nativeNuclearAttemptSlot(p, target)
	if n < 0 {
		if len(p.NuclearAttempts) >= rules.OriginalMaxPlayers-1 {
			return fmt.Errorf("native nuclear attempt peer capacity exhausted")
		}
		return nil
	}
	old := p.NuclearAttempts[n]
	if old.PhaseGeneration >= phase || old.Status == "pending" {
		return fmt.Errorf("native nuclear attempt pending/replayed phase")
	}
	return nil
}

func selectNativeDestroyIntent(ctx context.Context, s State, actor string, city City, frame *NativeNuclearAttackPreflight) *NativeDiplomaticNuclearIntent {
	if frame == nil {
		return nil
	}
	roster, err := SourceActorUnitRoster(s, actor)
	if err != nil {
		return nil
	}
	// Source strict '<' keeps the first actual player-list tie, not lexical IDs
	// or whichever farther weapon happens to have enough current resources.
	closest := ""
	distance := float64(99999)
	target, ok := tileByID(s, city.TileID)
	if !ok {
		return nil
	}
	for _, id := range roster {
		u, ok := unitByID(s, id)
		if !ok || !hasEffect(u.Effects, EffectNuclearAttack) {
			continue
		}
		position := u
		seen := map[string]bool{}
		for position.TransportID != "" {
			if seen[position.ID] {
				return nil
			}
			seen[position.ID] = true
			position, ok = unitByID(s, position.TransportID)
			if !ok {
				return nil
			}
		}
		if position.InSpace {
			return nil
		} // missing current source position cannot rank.
		tile, ok := tileByID(s, position.TileID)
		if !ok {
			return nil
		}
		dx, dy := s.TileDelta(target, tile)
		d := float64(dx)*float64(dx) + float64(dy)*float64(dy)
		if d < distance {
			distance = d
			closest = u.ID
		}
	}
	if closest == "" {
		return nil
	}
	request := NativeNuclearAttackRequest{UnitID: closest, TargetCityID: city.ID, TargetTileID: city.TileID}
	if err := frame.Check(ctx, request); err != nil {
		return nil
	}
	u, _ := unitByID(s, closest)
	members := []NativeDiplomaticNuclearMember{{UnitID: u.ID, TypeID: u.TypeID}}
	if u.ArmyID != "" {
		army, ok := armyByID(&s, u.ArmyID)
		if !ok {
			return nil
		}
		members = nil
		for _, id := range army.UnitIDs {
			member, ok := unitByID(s, id)
			if !ok {
				return nil
			}
			members = append(members, NativeDiplomaticNuclearMember{UnitID: id, TypeID: member.TypeID})
		}
	}
	p := s.DiplomaticProtocol
	return &NativeDiplomaticNuclearIntent{GameID: p.GameID, RulesHash: p.RulesHash, CatalogHash: p.CatalogHash, Request: request, UnitTypeID: u.TypeID, ArmyID: u.ArmyID, Members: members, TargetTypeID: city.TypeID}
}
func applyNativeDestroyAttempt(ctx context.Context, s *State, actor, target string, phase uint64, ref NativeDiplomaticThreatReference, frame *NativeNuclearAttackPreflight) (NativeDiplomaticNuclearAttempt, error) {
	p := nativeParticipantPolicy(s, actor)
	a := NativeDiplomaticNuclearAttempt{Version: NativeDiplomaticNuclearIntentVersion, PlayerID: actor, TargetPlayerID: target, PhaseGeneration: phase, Threat: ref, CreatedTurn: s.Phase.Turn, Status: "not-at-war"}
	if playersAtWar(*s, actor, target) {
		a.Status = "no-own-weapons"
		if nativeOwnNuclearWeapons(*s, actor) {
			a.Status = "target-unavailable"
			t := oldestNativeActiveThreat(nativeDirection(s.DiplomaticProtocol, actor, target, false), "destroy-city")
			city := nativeDisclosedNuclearTarget(*s, actor, target, t.Detail.CityID)
			if city != nil {
				a.Status = "decision-unavailable"
				if p.HasLaunchedNukes != nil && !*p.HasLaunchedNukes {
					execute, err := nativeFollowThroughRoll(s, *p.ThreatFollowThrough)
					if err != nil {
						return a, err
					}
					a.Status = "chance-declined"
					if execute {
						a.Status = "resources-unavailable"
						// Earlier actual war/embargo effects are already canonical here. Never
						// borrow the pre-compound permission snapshot after changing diplomacy.
						current, err := PrepareNativeNuclearAttack(ctx, *s, actor)
						if err != nil && ctx != nil && ctx.Err() != nil {
							return a, ctx.Err()
						}
						if frame != nil && err == nil {
							a.Intent = selectNativeDestroyIntent(ctx, *s, actor, *city, current)
						}
						if a.Intent != nil {
							a.Status = "pending"
						}
					}
				}
			}
		}
	}
	if a.Status != "pending" {
		round := s.Phase.Turn
		a.EndedTurn = &round
	}
	n := nativeNuclearAttemptSlot(p, target)
	if n < 0 {
		p.NuclearAttempts = append(p.NuclearAttempts, a)
	} else {
		p.NuclearAttempts[n] = a
	}
	return cloneNativeNuclearAttempt(a), nil
}
func validateNativeNuclearAttempt(a NativeDiplomaticNuclearAttempt, turn int) error {
	if a.Version != NativeDiplomaticNuclearIntentVersion || a.PlayerID == "" || a.TargetPlayerID == "" || a.PlayerID == a.TargetPlayerID || a.PhaseGeneration == 0 || a.CreatedTurn < 1 || a.CreatedTurn > turn || a.Threat.FromPlayerID != a.PlayerID || a.Threat.ToPlayerID != a.TargetPlayerID || a.Threat.Kind != "destroy-city" || a.Threat.Generation == 0 || a.Threat.ProposalID == "" || a.Threat.ID != a.Threat.ProposalID+":threat:destroy-city" || a.Threat.CreatedTurn < 1 || a.Threat.CreatedTurn > a.CreatedTurn {
		return fmt.Errorf("invalid native nuclear attempt birth")
	}
	switch a.Status {
	case "pending":
		if a.Intent == nil || a.EndedTurn != nil {
			return fmt.Errorf("pending nuclear attempt lacks actual intent")
		}
	case "not-at-war", "no-own-weapons", "target-unavailable", "decision-unavailable", "chance-declined", "resources-unavailable":
		if a.Intent != nil || a.EndedTurn == nil {
			return fmt.Errorf("no-intent nuclear decision fabricated flight")
		}
	case "cancelled", "rejected", "launched", "fizzle", "crashed":
		if a.Intent == nil || a.EndedTurn == nil {
			return fmt.Errorf("nuclear outcome lacks original physical intent")
		}
	default:
		return fmt.Errorf("unknown nuclear attempt status")
	}
	if a.EndedTurn != nil && (*a.EndedTurn < a.CreatedTurn || *a.EndedTurn > turn) {
		return fmt.Errorf("invalid nuclear attempt end")
	}
	if i := a.Intent; i != nil {
		if i.GameID < 1 || !aiHashValid(i.RulesHash) || !aiHashValid(i.CatalogHash) || i.Request.UnitID == "" || i.Request.TargetCityID == "" || i.Request.TargetTileID == "" || i.UnitTypeID == "" || len(i.Members) < 1 || len(i.Members) > maxArmySize {
			return fmt.Errorf("invalid immutable nuclear physical intent")
		}
		seen := map[string]bool{}
		found := false
		for _, m := range i.Members {
			if m.UnitID == "" || m.TypeID == "" || seen[m.UnitID] {
				return fmt.Errorf("duplicate/invalid nuclear cohort")
			}
			seen[m.UnitID] = true
			if m.UnitID == i.Request.UnitID {
				found = m.TypeID == i.UnitTypeID
			}
		}
		if !found || i.ArmyID == "" && len(i.Members) != 1 {
			return fmt.Errorf("nuclear cohort lost actual weapon")
		}
	}
	return nil
}
func validateNativeNuclearAttempts(s State, p DiplomaticParticipantPolicy) error {
	if len(p.NuclearAttempts) > rules.OriginalMaxPlayers-1 {
		return fmt.Errorf("native nuclear attempt peer capacity exceeded")
	}
	seen := map[string]bool{}
	for _, a := range p.NuclearAttempts {
		if err := validateNativeNuclearAttempt(a, s.Phase.Turn); err != nil {
			return err
		}
		if seen[a.TargetPlayerID] || a.PlayerID != p.PlayerID || p.PolicyPhase == nil || a.PhaseGeneration > p.PolicyPhase.Generation {
			return fmt.Errorf("native nuclear attempt changed phase/owner")
		}
		seen[a.TargetPlayerID] = true
		if i := a.Intent; i != nil && (i.GameID != s.DiplomaticProtocol.GameID || i.RulesHash != s.Rules.ContentHash || i.CatalogHash != s.DiplomaticProtocol.CatalogHash) {
			return fmt.Errorf("nuclear intent changed admitted pins")
		}
		if a.Status == "pending" && !nativeNuclearIntentReferencesCurrent(s, a) {
			return fmt.Errorf("pending nuclear references lost real lifetime invalidation")
		}
	}
	return nil
}
func nativeNuclearIntentReferencesCurrent(s State, a NativeDiplomaticNuclearAttempt) bool {
	i := a.Intent
	if i == nil {
		return false
	}
	city, known := cityByID(s, i.Request.TargetCityID)
	if !known || city.OwnerID != a.TargetPlayerID || city.TileID != i.Request.TargetTileID || city.TypeID != i.TargetTypeID {
		return false
	}
	for _, m := range i.Members {
		u, known := unitByID(s, m.UnitID)
		if !known || u.OwnerID != a.PlayerID || u.TypeID != m.TypeID || u.InSpace || u.TransportID != "" || u.ArmyID != i.ArmyID {
			return false
		}
	}
	if i.ArmyID != "" {
		army, known := armyByID(&s, i.ArmyID)
		if !known || len(army.UnitIDs) != len(i.Members) {
			return false
		}
		for n, id := range army.UnitIDs {
			if id != i.Members[n].UnitID {
				return false
			}
		}
	}
	return true
}

// These callbacks are ordinary lifetime authority. They run at the actual
// mutation, BEFORE an ID can be reused, independently of AI history/observation.
func cancelNativeNuclearAttempts(s *State, match func(NativeDiplomaticNuclearAttempt) bool) {
	if s == nil || s.DiplomaticProtocol == nil {
		return
	}
	for n := range s.DiplomaticProtocol.Policies {
		p := &s.DiplomaticProtocol.Policies[n]
		for j := range p.NuclearAttempts {
			a := &p.NuclearAttempts[j]
			if a.Status != "pending" || !match(*a) || executingNativeNuclearAttempt(*s, *a) {
				continue
			}
			round := s.Phase.Turn
			a.Status = "cancelled"
			a.EndedTurn = &round
			recordNativeNuclearOutcome(s, *a)
		}
	}
}
func invalidateNativeNuclearUnit(s *State, id string) {
	cancelNativeNuclearAttempts(s, func(a NativeDiplomaticNuclearAttempt) bool {
		for _, m := range a.Intent.Members {
			if m.UnitID == id {
				return true
			}
		}
		return false
	})
}
func invalidateNativeNuclearCity(s *State, id string) {
	cancelNativeNuclearAttempts(s, func(a NativeDiplomaticNuclearAttempt) bool { return a.Intent.Request.TargetCityID == id })
}
func invalidateNativeNuclearArmy(s *State, id string) {
	if id == "" {
		return
	}
	cancelNativeNuclearAttempts(s, func(a NativeDiplomaticNuclearAttempt) bool { return a.Intent.ArmyID == id })
}

// Actual NukeCityUnit/PlantNukeUnit-equivalent source callback. Protected
// CheckSpecialUnitMove and approach crashes never reach this callback. It must
// run before detonation/removal, not infer history from the final snapshot.
func recordNativeDiplomaticNuclearLaunch(s *State, actor string) {
	if s.NativeSourcePreflight {
		return
	}
	p := nativeParticipantPolicy(s, actor)
	if p == nil || p.HasLaunchedNukes == nil {
		return
	}
	launched := true
	p.HasLaunchedNukes = &launched
}
