package engine

import (
	"context"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const nativeCityFederalFlagsVersion = "ctp2-source-city-federal-flags-v1"

type NativeCityFederalFlags struct {
	Version   string `json:"version"`
	Military  bool   `json:"military"`
	Materials bool   `json:"materials"`
}

func (p *NativeCityFederalFlags) UnmarshalJSON(raw []byte) error {
	type plain NativeCityFederalFlags
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	if next.Version != nativeCityFederalFlagsVersion {
		return ErrNativeEconomyUnavailable
	}
	*p = NativeCityFederalFlags(next)
	return nil
}

const nativeSourceCityCollectionVersion = "ctp2-source-city-collected-resources-v1"

// Actual CollectResources terrain totals retained across the real production
// and later city events. This is not a forecast, completion flag or permission.
type NativeSourceCityCollection struct {
	Version    string                        `json:"version"`
	CityID     string                        `json:"city_id"`
	OwnerID    string                        `json:"owner_id"`
	Food       int64                         `json:"food"`
	Production int64                         `json:"production"`
	Gold       int64                         `json:"gold"`
	Callback   NativeSourceCallbackReference `json:"callback"`
}

func (p *NativeSourceCityCollection) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceCityCollection
	var next plain
	if err := decodeNativeEconomyCache(raw, &next); err != nil {
		return err
	}
	if next.Version != nativeSourceCityCollectionVersion || next.CityID == "" || next.OwnerID == "" {
		return ErrNativeEconomyUnavailable
	}
	for _, n := range []int64{next.Food, next.Production, next.Gold} {
		if n < math.MinInt32 || n > math.MaxInt32 {
			return ErrNativeEconomyUnavailable
		}
	}
	*p = NativeSourceCityCollection(next)
	return nil
}
func validateNativeSourceCityCollection(state State, city City, r *rules.RuntimeRules) error {
	read := participantValidationRead{state: &state, runtime: r}
	return read.validateNativeSourceCityCollection(city)
}

func (read *participantValidationRead) validateNativeSourceCityCollection(city City) error {
	state, r := *read.state, read.runtime
	if city.NativeEconomy == nil {
		return nil
	}
	if city.NativeEconomy.Federal != nil && (r == nil || r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || city.NativeEconomy.Federal.Version != nativeCityFederalFlagsVersion) {
		return ErrNativeEconomyUnavailable
	}
	if city.NativeEconomy.SourceCollection == nil {
		return nil
	}
	p := city.NativeEconomy.SourceCollection
	ref := p.Callback
	if r == nil || r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || p.Version != nativeSourceCityCollectionVersion || p.CityID != city.ID || p.OwnerID != city.OwnerID || ref.Actor != p.OwnerID || ref.EventActor != ref.Actor || ref.EventKind != NativeSourceEventBeginProduction || ref.Callback != NativeSourceCallbackBeginProduction || ref.Version != rules.NativeSourceEventsVersion || ref.RulesHash != state.Rules.ContentHash || ref.FrameStage != NativeSourceStageCallback || ref.FrameTurn < city.NativeEconomy.CreatedTurn || ref.FrameTurn > state.Phase.Turn || ref.PlayerRound < 1 || ref.EventSerial == 0 || ref.FrameGeneration == 0 || ref.ParticipantInvocation == 0 || ref.SubjectID != "" {
		return fmt.Errorf("unbound source collected resources")
	}
	for _, n := range []int64{p.Food, p.Production, p.Gold} {
		if n < math.MinInt32 || n > math.MaxInt32 {
			return ErrNativeEconomyUnavailable
		}
	}
	cursor, err := read.cursor(ref.Actor)
	if err != nil {
		return err
	}
	if cursor == nil || cursor.SourceRound == nil || ref.PlayerRound > *cursor.SourceRound {
		return ErrNativeSourceFrameUnavailable
	}
	return validateNativeAllCitiesReferenceHistory(state.NativeSourceTurn, r, cursor, &ref)
}

func nativeSourceProductionCityInputs(s State, event NativeSourceEvent, r *rules.RuntimeRules) error {
	if event.Kind != NativeSourceEventBeginProduction || !nativeMaterialEnabled(r) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	ids, err := nativePipelineCityOrder(s, event.Actor)
	if err != nil {
		return err
	}
	if len(ids) != 0 {
		if !nativePipeline(r) || !nativeCityInfectionEnabled(r) {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		n := nationForID(&s, nationForPlayer(s, event.Actor))
		if n == nil || n.NativeEconomy == nil || n.NativeEconomy.CapitalIdentity == nil || n.PublicWorksPercent == nil || *n.PublicWorksPercent < 0 || *n.PublicWorksPercent > 100 {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		if err := validateNativePlayerCapital(s, *n, r); err != nil {
			return err
		}
	}
	for _, id := range ids {
		city, ok := cityByID(s, id)
		if !ok || city.NativeEconomy == nil || city.NativeEconomy.SourcePreProduction == nil || city.NativeEconomy.Federal == nil || !city.NativeEconomy.Federal.Military || !city.NativeEconomy.Federal.Materials {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		if city.NativeEconomy.Infection == nil {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		if err := validateNativeCityEconomy(s, *city, r); err != nil {
			return err
		}
		prior := city.NativeEconomy.SourcePreProduction.Callback
		center, ok := tileByID(s, city.TileID)
		if !ok || center.InfluenceCityID != city.ID || prior.Actor != event.Actor || prior.PlayerRound != event.PlayerRound || prior.FrameTurn != event.Turn || prior.EventSerial >= event.Serial {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	return nil
}

func collectNativeSourceProduction(ctx context.Context, s *State, r *rules.RuntimeRules, actor string, ref NativeSourceCallbackReference, ids []string, scope productionWriteScope) error {
	if err := ValidateNativeSourceCallbackReference(*s, ref, NativeSourceCallbackBeginProduction, actor); err != nil {
		return err
	}
	if s.NativeSourceTurn == nil || s.NativeSourceTurn.Events == nil || s.NativeSourceTurn.Events.Current == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if err := nativeSourceProductionCityInputs(*s, *s.NativeSourceTurn.Events.Current, r); err != nil {
		return err
	}
	n := nationForID(s, nationForPlayer(*s, actor))
	if n == nil || n.NativeEconomy == nil || n.NativeEconomy.CapitalIdentity == nil || n.PublicWorksPercent == nil || *n.PublicWorksPercent < 0 || *n.PublicWorksPercent > 100 || n.PublicWorks < 0 || n.PublicWorks > math.MaxInt32 || n.FranchiseProduction < 0 || n.FranchiseProduction > math.MaxInt32 {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	for _, id := range ids {
		city, ok := cityByID(*s, id)
		if !ok || city.OwnerID != actor || city.NativeEconomy == nil || city.NativeEconomy.SourcePreProduction == nil || city.NativeEconomy.Federal == nil || !city.NativeEconomy.Federal.Military || !city.NativeEconomy.Federal.Materials {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		if err := validateNativeCityEconomy(*s, *city, r); err != nil {
			return err
		}
		prior := city.NativeEconomy.SourcePreProduction.Callback
		if prior.Actor != actor || prior.FrameTurn != ref.FrameTurn || prior.PlayerRound != ref.PlayerRound || prior.ParticipantInvocation != ref.ParticipantInvocation || prior.EventSerial >= ref.EventSerial {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		if city.NativeEconomy.SourceCollection != nil && city.NativeEconomy.SourceCollection.Callback.EventSerial == ref.EventSerial {
			return fmt.Errorf("source city collection replayed")
		}
	}
	inspector, err := newNativeEconomicInspectorContext(ctx, *s, r, nil)
	if err != nil {
		return err
	}
	c := &nativeAnnualContext{actor: actor, state: s, inspector: inspector, ctx: ctx}
	if err = c.collectProductionAndPayWithScope(ids, scope); err != nil {
		return err
	}
	for _, id := range ids {
		if err = ctx.Err(); err != nil {
			return err
		}
		city, _ := cityByID(*s, id)
		basis := c.collected[id]
		city.NativeEconomy.SourceCollection = &NativeSourceCityCollection{Version: nativeSourceCityCollectionVersion, CityID: id, OwnerID: actor, Food: int64(basis.Food), Production: int64(basis.Production), Gold: int64(basis.Gold), Callback: ref}
		// PayFederalProduction computes materials AFTER military payment and uses
		// source double multiplication/truncation+epsilon, not a ceil percentage.
		paid := math.Trunc(float64(city.Yields.Production)*float64(*n.PublicWorksPercent)/100 + 0.000001)
		if paid < math.MinInt32 || paid > math.MaxInt32 || int64(n.PublicWorks)+int64(paid) > math.MaxInt32 || int64(n.PublicWorks)+int64(paid) < math.MinInt32 {
			return fmt.Errorf("source federal materials overflow")
		}
		city.Yields.Production -= int(paid)
		n.PublicWorks += int(paid)
		city.NativeEconomy.NetProduction = city.Yields.Production
		if err = validateNativeSourceCityCollection(*s, *city, r); err != nil {
			return err
		}
	}
	n.FranchiseProduction = 0
	n.NativeEconomy.SourceProduction = &NativeSourceProductionState{Version: NativeSourceProductionVersion, TotalProduction: int32(c.totalProduction), Callback: ref}
	return nil
}
