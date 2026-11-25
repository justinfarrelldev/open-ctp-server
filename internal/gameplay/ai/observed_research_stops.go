package ai

import (
	"context"
	"fmt"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Only the selected source path consumes source dates. Legacy policy keeps its
// historical logical-year clock, and old missing source starts stay UNKNOWN.
func observedResearchStopDuration(input ControllerInput, stop engine.ResearchStopAgreement) (int, bool, error) {
	if input.NativeSourceEventsVersion == "" {
		return input.Projection.Turn - stop.StartedTurn, true, nil
	}
	ref := input.SourceCallback
	if input.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || ref == nil || ref.Version != rules.NativeSourceEventsVersion || ref.Callback != engine.NativeSourceCallbackResearch || ref.Actor != input.Projection.ViewerPlayerID || ref.EventActor != ref.Actor || ref.FrameStage != engine.NativeSourceStageCallback || ref.FrameTurn != input.Projection.Turn || ref.RulesHash != input.RulesHash || ref.ProgramHash != input.CatalogHash || ref.PlayerRound < 1 || ref.FrameGeneration == 0 {
		return 0, false, fmt.Errorf("source research stop requires actual owned research clock")
	}
	if stop.SourceClock == nil {
		return 0, false, nil
	}
	clock := stop.SourceClock
	date := clock.Start
	if clock.Version != engine.NativeDiplomaticAgreementClockVersion || clock.End != nil || date.Round < 1 || date.Round > ref.PlayerRound || date.SelectedActor == "" || date.EventSerial == 0 || date.FrameGeneration == 0 || date.FrameGeneration > ref.FrameGeneration || date.Revision < 0 || date.Revision > input.Projection.Revision || date.Sequence < 0 || date.Sequence > input.EventSequence {
		return 0, false, fmt.Errorf("invalid source research stop date")
	}
	return int(ref.PlayerRound - date.Round), true, nil
}

// No lexical/snapshot ordering is substituted for native foreigner slots. When
// actual pinned political slots are known, their ascending source order wins.
// Otherwise all possible first matching predicates must agree; never invent a
// slot1 representative, lexical order or empty agreement history.
func observedResearchStopChoice(ctx context.Context, input ControllerInput, policy *OriginalResearchPolicy, facts []retail.ResearchAdvance) (choice string, known, needsOrder bool, err error) {
	p := input.Projection
	if p.Diplomacy == nil || p.Diplomacy.OwnResearchStops == nil {
		return "", false, false, nil
	}
	history := p.Diplomacy.OwnResearchStops
	if p.Rules.ResearchStopsVersion != rules.OriginalResearchStopsVersion || history.Version != rules.OriginalResearchStopsVersion || !history.Complete || history.PlayerID != p.ViewerPlayerID || history.Revision != p.Revision || history.Turn != p.Turn || len(history.Agreements) > rules.MaxResearchOfferAdvances {
		return "", false, false, fmt.Errorf("unbound/incomplete own research stop observation")
	}
	available := make(map[string]bool, len(facts))
	records := make(map[string]string, len(facts))
	for _, fact := range facts {
		key := strings.ToLower(fact.ID)
		records[key] = fact.ID
		available[key] = fact.Researchable
	}
	indices, err := observedNativePlayerIndices(input)
	if err != nil {
		return "", false, false, err
	}
	type outcome struct {
		blocks  bool
		known   bool
		partner string
	}
	byAdvance := map[string][]outcome{}
	seen := map[[2]string]bool{}
	for _, stop := range history.Agreements {
		if err := ctx.Err(); err != nil {
			return "", false, false, err
		}
		pair := [2]string{stop.ResearcherID, stop.PartnerID}
		if stop.Version != rules.OriginalResearchStopsVersion || !ownObservationID(stop.ResearcherID) || !ownObservationID(stop.PartnerID) || stop.ResearcherID == stop.PartnerID || stop.ResearcherID != p.ViewerPlayerID && stop.PartnerID != p.ViewerPlayerID || seen[pair] || records[strings.ToLower(stop.AdvanceID)] == "" || stop.StartedTurn < 0 || stop.StartedTurn > p.Turn || stop.EndedTurn != nil && (*stop.EndedTurn < stop.StartedTurn || *stop.EndedTurn > p.Turn) {
			return "", false, false, fmt.Errorf("invalid/foreign own research stop agreement")
		}
		seen[pair] = true
		if stop.ResearcherID != p.ViewerPlayerID || stop.EndedTurn != nil {
			continue
		}
		duration, known, err := observedResearchStopDuration(input, stop)
		if err != nil {
			return "", false, false, err
		}
		key := strings.ToLower(stop.AdvanceID)
		byAdvance[key] = append(byAdvance[key], outcome{blocks: known && retail.ResearchStopBlocks(policy.trust, duration), known: known, partner: stop.PartnerID})
	}
	for _, id := range policy.order {
		if err := ctx.Err(); err != nil {
			return "", false, false, err
		}
		key := strings.ToLower(id)
		if !available[key] {
			continue
		}
		outcomes := byAdvance[key]
		if len(outcomes) == 0 {
			return records[key], true, false, nil
		}
		first := outcomes[0]
		minimum := rules.OriginalMaxPlayers
		unknown := []outcome{}
		for _, candidate := range outcomes {
			index, present := indices[candidate.partner]
			if !present {
				unknown = append(unknown, candidate)
				continue
			}
			if index == 0 {
				return "", false, false, fmt.Errorf("neutral actor cannot be research-stop partner")
			}
			if index < minimum {
				minimum = index
				first = candidate
			}
		}
		occupied := [rules.OriginalMaxPlayers]bool{}
		for _, index := range indices {
			occupied[index] = true
		}
		firstFree := 1
		for firstFree < rules.OriginalMaxPlayers && occupied[firstFree] {
			firstFree++
		}
		blocks := first.blocks
		if !first.known && (minimum != rules.OriginalMaxPlayers || len(unknown) == 0) {
			return "", false, false, nil
		}
		if len(unknown) > 0 && firstFree < minimum {
			// Every unknown matching partner could occupy the earliest unused
			// positive slot; only those rows and the known minimum can be first.
			if minimum == rules.OriginalMaxPlayers {
				blocks = unknown[0].blocks
			}
			for _, candidate := range unknown {
				if !candidate.known {
					return "", false, false, nil
				}
				if candidate.blocks != blocks {
					return "", false, true, nil
				}
			}
		}
		if !blocks {
			return records[key], true, false, nil
		}
	}
	return "", true, false, nil
}
