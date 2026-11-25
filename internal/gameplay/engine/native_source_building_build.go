package engine

import (
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Actual BuildFrontBuilding/m_frontWhenBuilt and its one ZeroProduction child.
// This is retained data, never a callback/factory or command permission token.
type NativeSourceBuildingBuild struct {
	Producer            NativeSourceCallbackReference `json:"producer"`
	CreateSerial        uint64                        `json:"create_serial"`
	EntryID             string                        `json:"entry_id"`
	BuildingID          string                        `json:"building_id"`
	BuildingSourceIndex int32                         `json:"building_source_index"`
	Cost                int                           `json:"cost"`
	Completed           bool                          `json:"completed"`
	ZeroSerial          uint64                        `json:"zero_serial"`
	ZeroConsumed        bool                          `json:"zero_consumed"`
}

func (p *NativeSourceBuildingBuild) UnmarshalJSON(raw []byte) error {
	var next NativeSourceBuildingBuild
	if err := decodeDiplomaticRequiredObject(raw, map[string]any{"producer": &next.Producer, "create_serial": &next.CreateSerial, "entry_id": &next.EntryID, "building_id": &next.BuildingID, "building_source_index": &next.BuildingSourceIndex, "cost": &next.Cost, "completed": &next.Completed, "zero_serial": &next.ZeroSerial, "zero_consumed": &next.ZeroConsumed}); err != nil {
		return fmt.Errorf("%w: building production: %v", ErrNativeSourceFrameUnavailable, err)
	}
	if next.CreateSerial == 0 || !physicalBodyToken(next.EntryID) || !physicalBodyToken(next.BuildingID) || next.BuildingSourceIndex < 1 || next.BuildingSourceIndex > 64 || next.Cost < 1 || next.Cost > math.MaxInt32 {
		return ErrNativeSourceFrameUnavailable
	}
	*p = next
	return nil
}

func nativeSourceBuildingEventPending(s State, city City, serial uint64, kind NativeSourceEventKind, ref NativeSourceCallbackReference) bool {
	for _, e := range append(append([]NativeSourceEvent{}, s.NativeSourceTurn.Events.Queue...), nativeCurrentEventSlice(s.NativeSourceTurn.Events.Current)...) {
		if e.Serial == serial && e.Kind == kind && e.Actor == city.OwnerID && e.SubjectID == city.ID && e.PlayerRound == ref.PlayerRound && e.Turn == ref.FrameTurn {
			return true
		}
	}
	return false
}

func validateNativeSourceBuildingBuild(s State, city City, r *rules.RuntimeRules) error {
	b := city.NativeEconomy.TurnState.BuildingBuild
	if b == nil {
		return nil
	}
	h := s.NativeSourceTurn
	ref := b.Producer
	if h == nil || h.Events == nil || ref.Actor != city.OwnerID || ref.EventActor != ref.Actor || ref.SubjectID != "" || ref.EventKind != NativeSourceEventBuildFront || ref.Callback != NativeSourceCallbackBuildFront || ref.CallbackOrdinal != 0 || ref.MatchCycle != 0 || ref.Version != rules.NativeSourceEventsVersion || ref.RulesHash != s.Rules.ContentHash || ref.FrameStage != NativeSourceStageCallback || ref.FrameTurn < city.NativeEconomy.CreatedTurn || ref.FrameTurn > s.Phase.Turn || ref.PlayerRound < 1 || ref.EventSerial == 0 || ref.FrameGeneration == 0 || ref.FrameGeneration > h.Generation || b.CreateSerial <= ref.EventSerial || b.CreateSerial >= h.Events.NextSerial || !physicalBodyToken(b.EntryID) || !physicalBodyToken(b.BuildingID) || b.Cost < 1 || b.Cost > math.MaxInt32 {
		return ErrNativeSourceFrameUnavailable
	}
	cursor, err := nativeParticipantCursorFor(s, ref.Actor, r)
	if err != nil {
		return err
	}
	if cursor == nil || cursor.SourceRound == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if err = validateNativeAllCitiesReferenceHistory(h, r, cursor, &ref); err != nil {
		return err
	}
	d, known := r.ProductionDefinition(b.BuildingID)
	if !known || d.Kind != ProductionBuilding || d.OriginalDefense == nil || d.OriginalDefense.SourceIndex != int(b.BuildingSourceIndex) {
		return ErrNativeSourceFrameUnavailable
	}
	if !b.Completed {
		if b.ZeroSerial != 0 || b.ZeroConsumed || len(city.Queue) == 0 || city.Queue[0].EntryID != b.EntryID || city.Queue[0].ID != b.BuildingID || city.Queue[0].Kind != ProductionBuilding || city.Queue[0].Cost != b.Cost || !nativeSourceBuildingEventPending(s, city, b.CreateSerial, NativeSourceEventCreateBuilding, ref) {
			return ErrNativeSourceFrameUnavailable
		}
	} else {
		if b.ZeroSerial <= b.CreateSerial || b.ZeroSerial >= h.Events.NextSerial || nativeSourceBuildingEventPending(s, city, b.CreateSerial, NativeSourceEventCreateBuilding, ref) || (!b.ZeroConsumed) != nativeSourceBuildingEventPending(s, city, b.ZeroSerial, NativeSourceEventZeroProduction, ref) {
			return ErrNativeSourceFrameUnavailable
		}
		// A later genuine sale/capture may remove the building. A consumed
		// historical completion is not repaired or invalidated from a census.
		if !b.ZeroConsumed && !cityHasBuilding(city, b.BuildingID) {
			return ErrNativeSourceFrameUnavailable
		}
	}
	return nil
}

func nativeSourceFundedBuildingInputs(s State, e NativeSourceEvent, r *rules.RuntimeRules) error {
	if r == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	city, known := cityByID(s, e.SubjectID)
	if !known || city.OwnerID != e.Actor || city.NativeEconomy == nil || city.NativeEconomy.TurnState == nil || city.NativeEconomy.TurnState.LastBegin == nil || len(city.Queue) == 0 || city.PaidRush != nil || city.NativeEconomy.TurnState.PendingAIRush != nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if b := city.NativeEconomy.TurnState.UnitBuild; b != nil && (!b.Completed || b.ZerosConsumed != 3) {
		return ErrNativeSourceFrameUnavailable
	}
	head := city.Queue[0]
	if head.Kind != ProductionBuilding || head.Cost < 1 || head.Cost > math.MaxInt32 || city.StoredProduction < head.Cost || city.StoredProduction > math.MaxInt32 || !physicalBodyToken(head.EntryID) || cityHasBuilding(*city, head.ID) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	d, known := r.ProductionDefinition(head.ID)
	if !known || d.Kind != ProductionBuilding || d.OriginalDefense == nil || d.OriginalDefense.SourceIndex < 1 || d.OriginalDefense.SourceIndex > 64 || runtimeProductionHasEffect(d, EffectCapitol) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	// FinishBuildFront has no immediate side effect for a following building.
	// Wonder/mode/probe-start branches are not silently treated as empty here.
	if len(city.Queue) > 1 && city.Queue[1].Kind != ProductionBuilding {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if err := rules.ValidateNativeBuildingProduction(r.NativeBuildingProduction); err != nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	for _, id := range r.NativeBuildingProduction.FeatBuildingIDs {
		if id == head.ID {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	if !nativeSourceScriptsExcludeEvent(r, "CreateBuilding") || !nativeSourceScriptsExcludeEvent(r, "ZeroProduction") || !nativeSourcePresentationMessagesClosed(r, map[string][]string{
		"38buildingbuilt":           nativeSourceSLICTokens(`Text(ID_BUILDING_BUILT);Duration(1);MessageType("NEW_BUILDING");EyePoint(city[0],city[0].owner,'OpenProductionCallback');`),
		"38buildingbuiltqueueempty": nativeSourceSLICTokens(`Text(ID_BUILDING_BUILT_QUEUE_EMPTY);Duration(1);MessageType("WASTING_WORK");EyePoint(city[0],city[0].owner,'OpenProductionCallback');`),
	}) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	// Completion must not silently execute/skip the Gaia message branches or a
	// satellite-consumption/capitol writer. Static bindings and actual controller
	// counters, not a current building census, establish their closed branch.
	n := nationForID(&s, nationForPlayer(s, e.Actor))
	if n == nil || n.NativeEconomy == nil || n.NativeEconomy.RulesHash != s.Rules.ContentHash || n.NativeEconomy.Gaia == nil || validateNativeGaiaControllerState(n.NativeEconomy.Gaia) != nil || !nativeGaiaProfileEnabled(r) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	seen := 0
	for _, o := range r.NativeWorldUnion.Objects {
		if o.Gaia == nil {
			continue
		}
		if o.Gaia.BuildingID == head.ID {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		switch o.ID {
		case "ENDGAME_GAIA_COMPUTER":
			if n.NativeEconomy.Gaia.Mainframes >= o.Gaia.MinNeeded {
				return ErrNativeSourceTurnCallbacksUnavailable
			}
			seen++
		case "ENDGAME_POWER_SATELLITE":
			if n.NativeEconomy.Gaia.Satellites >= o.Gaia.MinNeeded || n.NativeEconomy.Gaia.Satellites >= o.Gaia.MaxNeeded {
				return ErrNativeSourceTurnCallbacksUnavailable
			}
			seen++
		}
	}
	if seen != 2 {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	return nil
}

func (s *nativeSourceResolutionSession) queueNativeSourceBuildingBuild(ref NativeSourceCallbackReference, city *City) error {
	if err := nativeSourceFundedBuildingInputs(*s.state, *s.state.NativeSourceTurn.Events.Current, s.runtime); err != nil {
		return err
	}
	if old := city.NativeEconomy.TurnState.BuildingBuild; old != nil && (!old.Completed || !old.ZeroConsumed) {
		return ErrNativeSourceFrameUnavailable
	}
	head := city.Queue[0]
	d, _ := s.runtime.ProductionDefinition(head.ID)
	b := &NativeSourceBuildingBuild{Producer: ref, CreateSerial: s.state.NativeSourceTurn.Events.NextSerial, EntryID: head.EntryID, BuildingID: head.ID, BuildingSourceIndex: int32(d.OriginalDefense.SourceIndex), Cost: head.Cost}
	city.NativeEconomy.TurnState.BuildingBuild = b
	return s.insert(nativeSourceAfterCurrent, NativeSourceEvent{Kind: NativeSourceEventCreateBuilding, Actor: s.actor, SubjectID: city.ID, BuildingSourceIndex: int(b.BuildingSourceIndex)})
}
