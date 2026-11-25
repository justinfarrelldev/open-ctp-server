package engine

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const BattlePresentationVersion = "ctp2-battle-presentation-v1"
const BattleVisibilityVersion = "ctp2-battle-participants-v1"
const MaxBattlePresentationEventBytes = 64 << 20

// The complete durable envelope, including all queued battles/observations,
// must fit the reader's bound. Refuse atomically; never silently truncate combat.
func admitBattlePresentationEvent(event Event) error {
	raw, err := json.Marshal(event)
	if err != nil {
		return err
	}
	if len(raw) > MaxBattlePresentationEventBytes {
		return fmt.Errorf("battle presentation durable event exceeds supported byte bound")
	}
	return nil
}

// A game-scoped, post-resolution record. Participant tokens are battle-local,
// never canonical unit/army IDs. This visibility grant is limited to the battle
// participants; ordinary foreign unit projections retain their existing privacy.
type BattlePresentation struct {
	Version           string                    `json:"version"`
	Mode              string                    `json:"mode"`
	VisibilityVersion string                    `json:"visibility_version"`
	ID                string                    `json:"id"`
	AttackerPlayerID  string                    `json:"attacker_player_id"`
	DefenderPlayerID  string                    `json:"defender_player_id"`
	TargetTileID      string                    `json:"target_tile_id"`
	TerrainID         string                    `json:"terrain_id,omitempty"`
	Participants      []BattleParticipant       `json:"participants"`
	Events            []BattlePresentationEvent `json:"events"`
	Outcome           string                    `json:"outcome"`
	WinnerSide        string                    `json:"winner_side,omitempty"`
}
type BattleParticipant struct {
	Token  string `json:"token"`
	Side   string `json:"side"`
	TypeID string `json:"type_id,omitempty"` // absent is UNKNOWN, never a guessed sprite
}
type BattleHealth struct {
	Current float64 `json:"current"`
	Maximum float64 `json:"maximum"`
}
type BattlePresentationEvent struct {
	ID     string        `json:"id"`
	Batch  int           `json:"batch"`
	Kind   string        `json:"kind"`
	Token  string        `json:"token,omitempty"`
	Reason string        `json:"reason,omitempty"`
	Column *int          `json:"column,omitempty"`
	Row    *int          `json:"row,omitempty"`
	Facing *int          `json:"facing,omitempty"`
	Health *BattleHealth `json:"health,omitempty"`
}

// Internal trace only: canonical IDs/HP never cross the adapter boundary.
// Source-style attack/effect coalescing is per actor and published batch; every
// actual death and post-round placement is retained. No random draw is recorded.
type cellCombatTraceEvent struct {
	kind, id, reason         string
	batch, column, row, side int
	hp                       float64
}
type cellCombatTrace struct {
	mode                    string
	events                  []cellCombatTraceEvent
	attacked, exploded      map[string]bool
	batch, roundsSinceBatch int
}

const maxCellPresentationEvents = 1 << 18

func (trace *cellCombatTrace) append(event cellCombatTraceEvent) error {
	if len(trace.events) >= maxCellPresentationEvents {
		return fmt.Errorf("battle presentation exceeds supported record bound")
	}
	event.batch = trace.batch
	trace.events = append(trace.events, event)
	return nil
}
func (battle *cellCombatBattle) enablePresentation() error {
	battle.trace = &cellCombatTrace{mode: "field", attacked: map[string]bool{}, exploded: map[string]bool{}}
	return battle.recordPlacement()
}
func (battle *cellCombatBattle) recordPlacement() error {
	if battle.trace == nil {
		return nil
	}
	for side, field := range []*cellCombatField{battle.attackers, battle.defenders} {
		for x := 0; x < cellCombatWidth; x++ {
			for y := 0; y < cellCombatHeight; y++ {
				unit := field.slots[x][y]
				if !unit.active() {
					continue
				}
				if err := battle.trace.append(cellCombatTraceEvent{kind: "placement", id: unit.id, side: side, column: x, row: y, hp: unit.hp}); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
func (battle *cellCombatBattle) recordAttack(unit *cellCombatMember) error {
	if battle.trace == nil || battle.trace.attacked[unit.id] {
		return nil
	}
	if err := battle.trace.append(cellCombatTraceEvent{kind: "attack", id: unit.id}); err != nil {
		return err
	}
	battle.trace.attacked[unit.id] = true
	return nil
}
func (battle *cellCombatBattle) recordHit(unit *cellCombatMember) error {
	if battle.trace == nil {
		return nil
	}
	if !unit.active() {
		return battle.trace.append(cellCombatTraceEvent{kind: "death", id: unit.id, hp: 0})
	}
	if !unit.explodes || battle.trace.exploded[unit.id] {
		return nil
	}
	if err := battle.trace.append(cellCombatTraceEvent{kind: "effect", id: unit.id, hp: unit.hp}); err != nil {
		return err
	}
	battle.trace.exploded[unit.id] = true
	return nil
}
func (battle *cellCombatBattle) finishPresentationRound(died bool) {
	if battle.trace == nil {
		return
	}
	battle.trace.roundsSinceBatch++
	// Fixed transport policy: source-style coalescing across up to two rounds,
	// flushing deaths/completion promptly. It is not client-controlled battle speed.
	if died || battle.done() || battle.trace.roundsSinceBatch >= 2 {
		battle.trace.batch++
		battle.trace.roundsSinceBatch = 0
		clear(battle.trace.attacked)
		clear(battle.trace.exploded)
	}
}

// Outcome presentation asks whether a force actually still lives, not whether
// its HP reaches the stricter reward/capture threshold.
func cellCombatAnyLivingMember(state State, field *cellCombatField, owner string) bool {
	for _, member := range field.members {
		if unit, ok := unitByID(state, member.id); ok && unit.OwnerID == owner && unitCurrentHealth(*unit) > 0 {
			return true
		}
	}
	return false
}

type cellPresentationActor struct {
	token, side string
	maximum     float64
}

type cellPresentationBinding struct {
	record *BattlePresentation
	actors map[string]cellPresentationActor
}

// Capture owned scalar appearance/scenery before RNG and root-replacing deaths.
func bindBattlePresentation(state State, command Command, target *preparedArmyCombatTarget, runtime *rules.RuntimeRules) (*cellPresentationBinding, error) {
	hash := sha256.New()
	var length [8]byte
	binary.BigEndian.PutUint64(length[:], uint64(state.Revision+1))
	hash.Write(length[:])
	for _, field := range []string{BattlePresentationVersion, state.Rules.ContentHash, command.ID, command.ActorPlayerID, target.tileID} {
		binary.BigEndian.PutUint64(length[:], uint64(len(field)))
		hash.Write(length[:])
		hash.Write([]byte(field))
	}
	id := "battle:" + hex.EncodeToString(hash.Sum(nil))
	p := &BattlePresentation{Version: BattlePresentationVersion, VisibilityVersion: BattleVisibilityVersion, ID: id, AttackerPlayerID: command.ActorPlayerID, DefenderPlayerID: target.defenderOwner, TargetTileID: target.tileID}
	if tile, ok := tileByID(state, target.tileID); ok {
		p.TerrainID = tile.Terrain
	}
	actors := map[string]cellPresentationActor{}
	for side, units := range [][]*Unit{target.attackerUnits, target.defenderUnits} {
		label := "attacker"
		if side == 1 {
			label = "defender"
		}
		for n, unit := range units {
			token := fmt.Sprintf("%s:%d", label, n)
			// Battle::PositionUnit uses DB MaxHP, NOT readiness-scaled max or
			// the canonical ceiling mirror. Missing public type/max stays unknown.
			maximum := float64(0)
			typeID := ""
			if runtime != nil {
				if definition, known := runtime.Unit(unit.TypeID); known {
					typeID = definition.ID
					if definition.Health > 0 {
						maximum = float64(definition.Health)
					}
				}
			}
			actors[unit.ID] = cellPresentationActor{token, label, maximum}
			p.Participants = append(p.Participants, BattleParticipant{Token: token, Side: label, TypeID: typeID})
		}
	}
	return &cellPresentationBinding{record: p, actors: actors}, nil
}

func (binding *cellPresentationBinding) finish(battle *cellCombatBattle, outcome string) (*BattlePresentation, error) {
	if battle.trace == nil {
		return nil, fmt.Errorf("actual battle trace unavailable")
	}
	p, actors := binding.record, binding.actors
	p.Mode, p.Outcome = battle.trace.mode, outcome
	id := p.ID
	for n, event := range battle.trace.events {
		actor, known := actors[event.id]
		if !known {
			return nil, fmt.Errorf("unbound presentation participant")
		}
		e := BattlePresentationEvent{ID: fmt.Sprintf("%s:event:%d", id, n), Batch: event.batch, Kind: event.kind, Token: actor.token, Reason: event.reason}
		if event.kind == "placement" {
			x, y := event.column, event.row
			facing := 1
			if actor.side == "defender" {
				facing = 5
			}
			e.Column, e.Row, e.Facing = &x, &y, &facing
		}
		if (event.kind == "placement" || event.kind == "effect" || event.kind == "death" || event.kind == "aftermath-death") && actor.maximum > 0 {
			if event.hp < 0 || math.IsNaN(event.hp) || math.IsInf(event.hp, 0) {
				return nil, fmt.Errorf("invalid presentation health")
			}
			e.Health = &BattleHealth{Current: event.hp, Maximum: actor.maximum}
		}
		p.Events = append(p.Events, e)
	}
	reason := "resolved"
	if battle.trace.mode == "overrun" {
		reason = "overrun"
	} else if battle.stalemate {
		reason = "stalemate"
	} else if battle.retreated {
		reason = "retreated"
	}
	p.Events = append(p.Events, BattlePresentationEvent{ID: fmt.Sprintf("%s:event:%d", id, len(p.Events)), Batch: battle.trace.batch, Kind: "completion", Reason: reason})
	return p, nil
}
