package engine

import (
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Actual m_frontWhenBuilt binding plus actual CreateUnit result/child serials.
// This is retained event data, NEVER execution authority or a body factory.
type NativeSourceUnitBuild struct {
	Producer          NativeSourceCallbackReference `json:"producer"`
	CreateSerial      uint64                        `json:"create_serial"`
	EntryID           string                        `json:"entry_id"`
	UnitTypeID        string                        `json:"unit_type_id"`
	Cost              int                           `json:"cost"`
	UnitID            string                        `json:"unit_id"`
	ArmyID            string                        `json:"army_id"`
	CreatedArmySerial uint64                        `json:"created_army_serial"`
	ZeroSerials       [2]uint64                     `json:"zero_serials"`
	ZerosConsumed     uint8                         `json:"zeros_consumed"`
	Completed         bool                          `json:"completed"`
}

func (p *NativeSourceUnitBuild) UnmarshalJSON(raw []byte) error {
	var next NativeSourceUnitBuild
	var zeros []uint64
	if err := decodeDiplomaticRequiredObject(raw, map[string]any{"producer": &next.Producer, "create_serial": &next.CreateSerial, "entry_id": &next.EntryID, "unit_type_id": &next.UnitTypeID, "cost": &next.Cost, "unit_id": &next.UnitID, "army_id": &next.ArmyID, "created_army_serial": &next.CreatedArmySerial, "zero_serials": &zeros, "zeros_consumed": &next.ZerosConsumed, "completed": &next.Completed}); err != nil {
		return fmt.Errorf("%w: production record: %v", ErrNativeSourceFrameUnavailable, err)
	}
	if len(zeros) != 2 {
		return ErrNativeSourceFrameUnavailable
	}
	copy(next.ZeroSerials[:], zeros)
	if next.CreateSerial == 0 || !physicalBodyToken(next.EntryID) || !physicalBodyToken(next.UnitTypeID) || next.Cost < 1 || next.Cost > math.MaxInt32 || next.ZerosConsumed > 3 {
		return ErrNativeSourceFrameUnavailable
	}
	*p = NativeSourceUnitBuild(next)
	return nil
}
func validateNativeSourceUnitBuild(state State, city City, r *rules.RuntimeRules) error {
	b := city.NativeEconomy.TurnState.UnitBuild
	if b == nil {
		return nil
	}
	h := state.NativeSourceTurn
	ref := b.Producer
	if h == nil || h.Events == nil || ref.Actor != city.OwnerID || ref.EventActor != ref.Actor || ref.SubjectID != "" || ref.EventKind != NativeSourceEventBuildFront || ref.Callback != NativeSourceCallbackBuildFront || ref.CallbackOrdinal != 0 || ref.MatchCycle != 0 || ref.Version != rules.NativeSourceEventsVersion || ref.RulesHash != state.Rules.ContentHash || ref.FrameStage != NativeSourceStageCallback || ref.FrameTurn < city.NativeEconomy.CreatedTurn || ref.FrameTurn > state.Phase.Turn || ref.PlayerRound < 1 || ref.EventSerial == 0 || ref.FrameGeneration == 0 || ref.FrameGeneration > h.Generation || b.CreateSerial <= ref.EventSerial || b.CreateSerial >= h.Events.NextSerial || !physicalBodyToken(b.EntryID) || !physicalBodyToken(b.UnitTypeID) || b.Cost < 1 || b.Cost > math.MaxInt32 || b.ZerosConsumed > 3 {
		return ErrNativeSourceFrameUnavailable
	}
	cursor, err := nativeParticipantCursorFor(state, ref.Actor, r)
	if err != nil {
		return err
	}
	if cursor == nil || cursor.SourceRound == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if err = validateNativeAllCitiesReferenceHistory(h, r, cursor, &ref); err != nil {
		return err
	}
	definition, known := r.Unit(b.UnitTypeID)
	if !known {
		return ErrNativeSourceFrameUnavailable
	}
	if b.Completed {
		if !nativeSourceCompletedUnitBirthValid(b, runtimeUnitDefinitionHasEffect(definition, EffectIsTrader), h.Events.NextSerial) {
			return ErrNativeSourceFrameUnavailable
		}
		for n, serial := range b.ZeroSerials {
			pending := false
			for _, e := range h.Events.Queue {
				if e.Serial == serial && e.Kind == NativeSourceEventZeroProduction && e.Actor == city.OwnerID && e.SubjectID == city.ID && e.PlayerRound == ref.PlayerRound && e.Turn == ref.FrameTurn {
					pending = true
				}
			}
			if e := h.Events.Current; e != nil && e.Serial == serial && e.Kind == NativeSourceEventZeroProduction && e.Actor == city.OwnerID && e.SubjectID == city.ID && e.PlayerRound == ref.PlayerRound && e.Turn == ref.FrameTurn {
				pending = true
			}
			if (b.ZerosConsumed&(1<<n) == 0) != pending {
				return ErrNativeSourceFrameUnavailable
			}
		}
	}
	if !b.Completed {
		if b.UnitID != "" && (h.Events.Current == nil || h.Events.Current.Serial != b.CreateSerial || h.Events.Current.Kind != NativeSourceEventCreateUnit) {
			return ErrNativeSourceFrameUnavailable
		}
		if len(city.Queue) == 0 || city.Queue[0].EntryID != b.EntryID || city.Queue[0].ID != b.UnitTypeID || city.Queue[0].Cost != b.Cost || city.Queue[0].Kind != ProductionUnit {
			return fmt.Errorf("source production front lost actual node")
		}
		if b.UnitID == "" {
			found := false
			for _, e := range append(append([]NativeSourceEvent{}, h.Events.Queue...), nativeCurrentEventSlice(h.Events.Current)...) {
				if e.Serial == b.CreateSerial && e.Kind == NativeSourceEventCreateUnit && e.SubjectID == city.ID && e.Actor == city.OwnerID {
					found = true
				}
			}
			if !found {
				return ErrNativeSourceFrameUnavailable
			}
		}
	}
	return nil
}

func nativeSourceCompletedUnitBirthValid(b *NativeSourceUnitBuild, trader bool, nextSerial uint64) bool {
	if !physicalBodyToken(b.UnitID) || b.ZerosConsumed == 2 || b.ZeroSerials[0] <= b.CreateSerial || b.ZeroSerials[1] <= b.ZeroSerials[0] || b.ZeroSerials[1] >= nextSerial {
		return false
	}
	if trader {
		return b.ArmyID == "" && b.CreatedArmySerial == 0
	}
	return physicalBodyToken(b.ArmyID) && b.CreatedArmySerial > b.CreateSerial && b.CreatedArmySerial < b.ZeroSerials[0]
}

func nativeCurrentEventSlice(e *NativeSourceEvent) []NativeSourceEvent {
	if e == nil {
		return nil
	}
	return []NativeSourceEvent{*e}
}

func nativeSourceFundedUnitInputs(state State, event NativeSourceEvent, r *rules.RuntimeRules) error {
	c, known := cityByID(state, event.SubjectID)
	if !known || c.OwnerID != event.Actor || c.NativeEconomy == nil || c.NativeEconomy.TurnState == nil || c.NativeEconomy.TurnState.LastBegin == nil || len(c.Queue) == 0 || c.PaidRush != nil || c.NativeEconomy.TurnState.PendingAIRush != nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if b := c.NativeEconomy.TurnState.BuildingBuild; b != nil && (!b.Completed || !b.ZeroConsumed) {
		return ErrNativeSourceFrameUnavailable
	}
	head := c.Queue[0]
	if head.Kind != ProductionUnit || head.Cost < 1 || head.Cost > math.MaxInt32 || c.StoredProduction < head.Cost || c.StoredProduction > math.MaxInt32 || !physicalBodyToken(head.EntryID) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	d, known := r.Unit(head.ID)
	if !known || d.SourceIndex < 1 || d.TransportCapacity != 0 || d.MaxFuel != 0 || d.NativeBegin == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if !nativeSourceScriptsExcludeEvent(r, "CreateUnit") || !nativeSourceScriptsExcludeEvent(r, "ZeroProduction") || !nativeSourceUnitCompletionMessagesClosed(r) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if runtimeUnitDefinitionHasEffect(d, EffectIsTrader) {
		if !nativeTradeEnabled(r) || !nativeSourceTraderBirthCellAvailable(state, c.TileID, event.Actor) || runtimeUnitDefinitionHasEffect(d, EffectBuildingRemovesPopulation) {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		return nativeTradeHeader(state, r)
	}
	if d.Domain != DomainLand || !nativeSourcePlayerScriptsExclude(r, "CreatedArmy") || stackCount(state, c.TileID) >= maxArmySize || !nativeSourceFundedUnitVisionClosed(state, event.Actor, c.TileID, r) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if runtimeUnitDefinitionHasEffect(d, EffectBuildingRemovesPopulation) {
		if d.NativeSettlement == nil || !d.NativeSettlement.Land || r.NativeEconomy == nil || len(r.NativeEconomy.Sizes) == 0 || r.NativeGoods == nil {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		candidate := *c // The payment only changes scalars.
		if err := payNativeSettlerPopulation(&candidate, r.Constants.CityGrowthCoefficient); err != nil {
			return err
		}
		oldIndex := nativeSizeIndex(r.NativeEconomy, c.Population)
		nextIndex := nativeSizeIndex(r.NativeEconomy, candidate.Population)
		if c.NativeEconomy.Size == nil && (oldIndex != nextIndex || nextIndex == 0) {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	return nil
}

// The released constructor excludes traders from the occupied-stack limit,
// but still refuses a city cell containing foreign map units.
func nativeSourceTraderBirthCellAvailable(state State, tileID, owner string) bool {
	ids, err := SourceCellUnitRoster(state, tileID)
	if err != nil {
		return false
	}
	for _, id := range ids {
		u, known := unitByID(state, id)
		if !known || u.OwnerID != owner {
			return false
		}
	}
	return true
}

// FinishCreatingUnit subtracts accumulated food and removes one worker before
// queue finalization. Do not port the robot exemption or let a build kill its
// own city. Removing an assigned specialist needs the separate source order.
func payNativeSettlerPopulation(c *City, foodCost int) error {
	if c == nil || c.Population < 2 || c.Population > math.MaxInt16 || c.StoredFood < 0 || c.StoredFood > math.MaxInt32 || foodCost <= 0 || foodCost > math.MaxInt32 {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	workers := c.Population
	for _, count := range c.Specialists {
		if count < 0 || count >= workers {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		workers -= count
	}
	c.Population--
	c.StoredFood = max(0, c.StoredFood-foodCost)
	return nil
}

func (s *nativeSourceResolutionSession) queueNativeSourceUnitBuild(ref NativeSourceCallbackReference, city *City) error {
	current := *s.state.NativeSourceTurn.Events.Current
	if err := nativeSourceFundedUnitInputs(*s.state, current, s.runtime); err != nil {
		return err
	}
	if city.NativeEconomy.TurnState.UnitBuild != nil && !city.NativeEconomy.TurnState.UnitBuild.Completed {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	head := city.Queue[0]
	d, _ := s.runtime.Unit(head.ID)
	b := &NativeSourceUnitBuild{Producer: ref, CreateSerial: s.state.NativeSourceTurn.Events.NextSerial, EntryID: head.EntryID, UnitTypeID: head.ID, Cost: head.Cost}
	city.NativeEconomy.TurnState.UnitBuild = b
	return s.insert(nativeSourceAfterCurrent, NativeSourceEvent{Kind: NativeSourceEventCreateUnit, Actor: s.actor, SubjectID: city.ID, UnitSourceIndex: d.SourceIndex})
}
