package engine

import (
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const nativeTradeEventOutcomeVersion = "ctp2-source-trade-event-outcome-v1"
const maxNativeTradeEventOutcomes = 128

// Captured actual source-event results ONLY. A bounded/old absent suffix is NOT
// proof of complete prior lifecycle, a completed ordinary-command journal, or
// authority to replay bodies. For resolved handles PlayerID is the ACTUAL
// mechanical payer/owner (possibly changed after source-city capture). An
// unresolved/skipped handle remains attributed to its originating queue actor;
// it implies no actual payer/ownership or access to another player's results.
type NativeTradeEventOutcome struct {
	Version           string                        `json:"version"`
	PlayerID          string                        `json:"player_id"`
	Status            string                        `json:"status"`
	Reason            string                        `json:"reason"`
	RemovalCause      NativeRouteRemovalCause       `json:"removal_cause,omitempty"`
	RouteID           string                        `json:"route_id"`
	SourceCityID      string                        `json:"source_city_id"`
	DestinationCityID string                        `json:"destination_city_id"`
	GoodID            string                        `json:"good_id"`
	Callback          NativeSourceCallbackReference `json:"callback"`
}

func (p *NativeTradeEventOutcome) UnmarshalJSON(raw []byte) error {
	type plain NativeTradeEventOutcome
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeTradeEventOutcome(next)
	return nil
}

func validateNativeTradeEventOutcomes(s State, r *rules.RuntimeRules) error {
	read := participantValidationRead{state: &s, runtime: r}
	return read.validateNativeTradeEventOutcomes()
}

func (read *participantValidationRead) validateNativeTradeEventOutcomes() error {
	s, r := *read.state, read.runtime
	if s.NativeTradeRoutes == nil || len(s.NativeTradeRoutes.EventOutcomes) == 0 {
		return nil
	}
	if r == nil || r.NativeController == nil || r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || s.NativeSourceTurn == nil || s.NativeSourceTurn.Events == nil || len(s.NativeTradeRoutes.EventOutcomes) > maxNativeTradeEventOutcomes {
		return fmt.Errorf("invalid captured trade-event history")
	}
	seen := map[uint64]bool{}
	for _, out := range s.NativeTradeRoutes.EventOutcomes {
		ref := out.Callback
		if out.Version != nativeTradeEventOutcomeVersion {
			return fmt.Errorf("unsupported source trade outcome")
		}
		if _, known := playerByIDValue(s, out.PlayerID); !known {
			return ErrNativeSourceFrameUnavailable
		}
		if out.RouteID != "" {
			if _, err := nativeRouteIdentitySequence(out.RouteID); err != nil {
				return err
			}
		}
		for _, id := range []string{out.SourceCityID, out.DestinationCityID, out.GoodID} {
			if id != "" && !physicalBodyToken(id) {
				return fmt.Errorf("invalid captured trade identity")
			}
		}
		switch out.Status {
		case "created", "removed":
			if out.RouteID == "" || out.Reason != "" {
				return fmt.Errorf("trade success lacks actual route result")
			}
		case "skipped":
			if out.Reason != "route_absent" && out.Reason != "city_absent" {
				return fmt.Errorf("invalid source trade skip")
			}
		case "retargeted":
			if out.Reason != "retarget" {
				return fmt.Errorf("invalid retarget result")
			}
		case "rejected":
			switch out.Reason {
			case "source_unavailable", "destination_unavailable", "resource_unavailable", "route_cap", "no_path", "transport_capacity":
			default:
				return fmt.Errorf("invalid source trade rejection")
			}
		default:
			return fmt.Errorf("invalid source trade outcome status")
		}
		callback := NativeSourceCallbackKind("")
		switch ref.EventKind {
		case NativeSourceEventSendGood:
			callback = NativeSourceCallbackSendGood
		case NativeSourceEventKillTradeRoute:
			callback = NativeSourceCallbackKillTradeRoute
		default:
			return fmt.Errorf("trade result outside actual event family")
		}
		if ref.EventKind == NativeSourceEventSendGood {
			if out.RemovalCause != "" || out.Status == "removed" || out.Reason == "route_absent" || out.SourceCityID == "" || out.DestinationCityID == "" || out.GoodID == "" || out.SourceCityID == out.DestinationCityID {
				return fmt.Errorf("send outcome lacks matching mechanical family/arguments")
			}
		} else if (out.RemovalCause != NativeRouteRemovedSender && out.RemovalCause != NativeRouteRemovedRetarget) || out.RouteID == "" || out.Status != "removed" && !(out.Status == "skipped" && out.Reason == "route_absent") {
			return fmt.Errorf("cancel outcome outside actual removal family")
		}
		if out.Status == "created" || out.Status == "removed" || out.Status == "retargeted" {
			sequence, err := nativeRouteIdentitySequence(out.RouteID)
			if err != nil || sequence >= s.NativeTradeRoutes.NextRouteSequence {
				return fmt.Errorf("trade result route was never allocated")
			}
		}
		ordinal, known := nativeSourceCallbackOrdinal(ref.EventKind, ref.Callback)
		cursor, err := read.cursor(ref.Actor)
		if err != nil || cursor == nil || cursor.SourceRound == nil {
			return ErrNativeSourceFrameUnavailable
		}
		namespaceValid := ref.Version == rules.NativeSourceEventsVersion &&
			ref.RulesHash == s.Rules.ContentHash && ref.ProgramHash == r.NativeController.CatalogHash &&
			ref.NativeIdentityHash == cursor.NativeIdentityHash && ref.Actor == ref.EventActor
		familyValid := known && ref.Callback == callback && ref.CallbackOrdinal == ordinal &&
			ref.FrameStage == NativeSourceStageCallback && ref.MatchCycle == 0
		clockValid := ref.FrameTurn >= cursor.Genesis.Turn && ref.FrameTurn <= s.Phase.Turn &&
			ref.PlayerRound >= 0 && ref.PlayerRound <= *cursor.SourceRound &&
			ref.ParticipantInvocation > 0 && ref.ParticipantInvocation <= cursor.Invocation &&
			ref.EventSerial > 0 && ref.EventSerial < s.NativeSourceTurn.Events.NextSerial &&
			ref.FrameGeneration > 0 && ref.FrameGeneration <= s.NativeSourceTurn.Generation
		if !namespaceValid || !familyValid || !clockValid || seen[ref.EventSerial] {
			return fmt.Errorf("unbound actual trade-event outcome")
		}
		seen[ref.EventSerial] = true
	}
	return nil
}

// OwnNativeTradeEventOutcomes exposes resolved results for the ACTUAL payer,
// or skipped unresolved requests for their originating actor only. Nil remains
// unavailable/uncaptured, NOT known no earlier trade events; even a nonempty
// result is only the captured suffix, never complete historical KnownNone.
func OwnNativeTradeEventOutcomes(s State, actor string) ([]NativeTradeEventOutcome, error) {
	if s.NativeSourcePreflight {
		return nil, ErrNativeSourceFrameUnavailable
	}
	r, err := runtimeRulesForState(s)
	if err != nil {
		return nil, err
	}
	if _, known := playerByIDValue(s, actor); !known || s.NativeTradeRoutes == nil {
		return nil, ErrNativeEconomyUnavailable
	}
	if err := nativeTradeHeader(s, r); err != nil {
		return nil, err
	}
	if err := validateNativeTradeEventOutcomes(s, r); err != nil {
		return nil, err
	}
	if s.NativeTradeRoutes.EventOutcomes == nil {
		return nil, nil
	}
	out := []NativeTradeEventOutcome{}
	for _, row := range s.NativeTradeRoutes.EventOutcomes {
		if row.PlayerID == actor {
			out = append(out, row)
		}
	}
	return out, nil
}
