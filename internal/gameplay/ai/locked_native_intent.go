package ai

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

// ChooseLockedNativeIntent consumes only the engine's detached own input. It
// never constructs a factory admission or receives a world or query handle.
func ChooseLockedNativeIntent(data engine.LockedNativeDecisionInput) (engine.LockedNativeIntent, bool, error) {
	const ownContractVersion = 2
	ctx := context.Background()
	ref := &data.Callback
	actor := ref.Actor
	view := visibility.Projection{ViewerPlayerID: actor, Turn: data.Turn, Revision: data.Revision, OwnNativeIdentity: data.Identity, OwnNativeParticipant: &data.Cursor, OwnNativeDiplomaticParticipant: data.Diplomacy, Contract: &visibility.ContractProjection{Version: ownContractVersion}, Rules: &visibility.RulesProjection{ContentHash: ref.RulesHash}}
	in := ControllerInput{Projection: view, GameID: data.GameID, EventSequence: data.Sequence, Version: data.ControllerVersion, RulesHash: ref.RulesHash, CatalogHash: ref.ProgramHash, Work: data.OldWork, NativeProfile: rules.NativeParticipantLifecycleVersion, NativeSourceEventsVersion: ref.Version, NativeProgram: data.Program, SourceCallback: ref}
	var zero engine.LockedNativeIntent
	switch ref.Callback {
	case engine.NativeSourceCallbackGovernment:
		g := data.Government
		if g == nil {
			return zero, false, nil
		}
		in.Projection.Diplomacy = &visibility.DiplomacyProjection{GovernmentID: g.Current}
		in.Projection.Research = &visibility.ResearchProjection{Advances: g.Advances}
		in.Projection.Rules.Governments = g.Governments
		if g.ObservedCities > MaxGovernorInventoryObjects {
			return zero, false, nil
		}
		in.Projection.Cities = make([]visibility.CityProjection, 0, len(g.OwnCities))
		for _, city := range g.OwnCities {
			in.Projection.Cities = append(in.Projection.Cities, visibility.CityProjection{ID: city.ID, OwnerID: actor, Stale: city.Stale, Observed: data.Turn})
		}
		if data.MayAdvise {
			for _, gov := range g.Governments {
				if gov.ID != "" && gov.ID != g.Current && (gov.EnableAdvanceID == "" || slices.Contains(g.Advances, gov.EnableAdvanceID)) {
					in.Projection.LegalActions = append(in.Projection.LegalActions, lockedCountryAction(engine.CommandSetGovernment, actor, gov.ID, "government_id"))
				}
			}
		}
	case engine.NativeSourceCallbackResearch:
		r := data.Research
		if r == nil {
			return zero, false, nil
		}
		in.Projection.Rules.Advances = r.Rules.Advances
		in.Projection.Rules.ResearchCommandsVersion = r.Rules.ResearchCommandsVersion
		in.Projection.Rules.ResearchStopsVersion = r.Rules.ResearchStopsVersion
		in.Projection.Rules.PlayerIndexVersion = r.Rules.PlayerIndexVersion
		in.Projection.Diplomacy = &visibility.DiplomacyProjection{OwnResearchStops: r.Stops}
		in.Projection.Research = &visibility.ResearchProjection{TargetID: r.Target, NativeOffers: r.Offers, Available: r.Rules.Available}
		for _, p := range r.Players {
			in.Projection.Players = append(in.Projection.Players, visibility.PlayerIdentity{ID: p.ID, NativeIndex: p.Index, IsBarbarian: p.Barbarian})
		}
		native := r.Rules.ResearchCommandsVersion == rules.OriginalResearchCommandsVersion
		if data.MayAdvise && (native && r.Offers != nil || !native && r.Target == "") {
			for _, id := range r.Rules.Available {
				if !native || id != r.Target {
					in.Projection.LegalActions = append(in.Projection.LegalActions, lockedCountryAction(engine.CommandSetResearch, actor, id, "advance_id"))
				}
			}
		}
	case engine.NativeSourceCallbackPublicWorks, engine.NativeSourceCallbackScience:
		// Only a callback with an advertised owner form can propose a changed rate.
		policy, err := nativeParticipantPolicy(ctx, in, data.Program)
		if err != nil || !currentEarlyCountryCallback(ref, &data.Cursor, data.Turn, ref.RulesHash, ref.ProgramHash) || data.Cursor.Pending != nil {
			return zero, false, nil
		}
		phase := EarlyCadencePublicWorks
		required := engine.NativeParticipantPhasePublicWorks
		if ref.Callback == engine.NativeSourceCallbackScience {
			phase = EarlyCadenceScience
			required = engine.NativeParticipantPhaseScience
		}
		if data.Cursor.Phase != required || data.Fiscal == nil {
			return zero, false, nil
		}
		target, err := earlyFiscalTarget(data.Fiscal, actor, data.Revision, data.Turn, phase, policy)
		if err != nil {
			return zero, false, nil
		}
		if target.settled {
			return engine.LockedNativeIntent{Disposition: engine.NativeParticipantPolicyKnownNone}, true, nil
		}
		if !data.MayAdviseFiscalRate || target.desired == nil {
			return zero, false, nil
		}
		a, ok := visibility.NativeFiscalRateAction(actor, data.Fiscal, target.command, *target.desired)
		if !ok {
			return zero, false, nil
		}
		in.Projection.LegalActions = []visibility.ActionProjection{a}
		in.Projection.Diplomacy = &visibility.DiplomacyProjection{FiscalRates: data.Fiscal}
	case engine.NativeSourceCallbackBeginReadiness:
		in.Projection.Diplomacy = &visibility.DiplomacyProjection{Readiness: data.Readiness}
		if data.MayAdvise {
			for _, level := range []string{"alert", "peace", "war"} {
				if level != data.Readiness {
					in.Projection.LegalActions = append(in.Projection.LegalActions, visibility.ActionProjection{Command: engine.CommandSetReadiness, EntityID: actor, TargetID: level, Payload: []byte(`{"readiness":"` + level + `"}`)})
				}
			}
		}
	case engine.NativeSourceCallbackBeginSliders, engine.NativeSourceCallbackSliderSearch:
		if data.Social == nil || ref.Callback == engine.NativeSourceCallbackSliderSearch && data.SliderSearch == nil {
			return zero, false, nil
		}
		in.nativeSliderSelection = data.SliderSearch
		in.Projection.Diplomacy = &visibility.DiplomacyProjection{GovernmentID: data.GovernmentID, Workday: &data.Social.Workday, Wages: &data.Social.Wages, Rations: &data.Social.Rations}
		in.Projection.Rules.Governments = []rules.RuntimeGovernmentDefinition{{ID: data.GovernmentID, WorkdayExpectation: data.Expectations.Workday, WagesExpectation: data.Expectations.Wages, RationsExpectation: data.Expectations.Rations}}
		if data.ObservedCityID != "" {
			in.Projection.Cities = []visibility.CityProjection{{ID: data.ObservedCityID, OwnerID: actor}}
		}
		if data.MayAdvise {
			in.Projection.LegalActions = []visibility.ActionProjection{{Command: engine.CommandSetSocialPolicy, EntityID: actor, Fields: []string{"workday", "wages", "rations"}}}
		}
	case engine.NativeSourceCallbackMatchResources:
		if data.Matching == nil {
			return zero, false, nil
		}
		in.NativeMatchingTask = data.Matching
		in.Projection.Units = []visibility.UnitProjection{{ID: data.Matching.UnitID, OwnerID: actor}}
	case engine.NativeSourceCallbackPlayerEnd:
	default:
		return zero, false, nil
	}
	var step NativeParticipantStep
	var err error
	if data.Matching != nil {
		step, err = planNativeSourceMatchingTask(ctx, in, data.Program, data.Matching)
	} else {
		step, err = PlanNativeParticipant(ctx, in, data.Program)
	}
	if err != nil {
		return zero, true, err
	}
	intent := engine.LockedNativeIntent{Disposition: step.SourceDisposition}
	if step.SourceDisposition == engine.NativeParticipantPolicyProposeBody {
		payload, err := engine.NormalizeNativeSourceBodyPayload(step.Command.Type, step.Command.Payload)
		if err != nil {
			return zero, true, err
		}
		intent.Body = &engine.NativeParticipantPolicyBody{Type: step.Command.Type, CommandID: step.CommandID, Payload: payload, Work: step.Work}
	}
	return intent, true, nil
}

func lockedCountryAction(command, actor, target, field string) visibility.ActionProjection {
	payload, _ := json.Marshal(map[string]string{field: target})
	return visibility.ActionProjection{Command: command, EntityID: actor, TargetID: target, Payload: payload}
}
