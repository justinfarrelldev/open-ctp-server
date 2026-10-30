package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
)

type actorCityHistoryWire struct {
	ActorOrdinal *int64          `json:"actor_ordinal"`
	Observation  json.RawMessage `json:"observation"`
}

func decodeCityHistoryJSON(raw []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("trailing private history JSON")
	}
	return nil
}
func admitActorCityFact(raw json.RawMessage, actor string, ordinal int, turn int, foundingVersion ...string) (engine.AICityObservation, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return engine.AICityObservation{}, fmt.Errorf("invalid owned city history object")
	}
	if _, global := fields["ordinal"]; global {
		return engine.AICityObservation{}, fmt.Errorf("canonical global ordinal crossed actor projection")
	}
	for _, key := range []string{"turn", "kind", "player_id", "city_id", "tile_id", "position_known", "x", "y", "population"} {
		if _, present := fields[key]; !present {
			return engine.AICityObservation{}, fmt.Errorf("missing owned city history field %s", key)
		}
	}
	for _, value := range fields {
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return engine.AICityObservation{}, fmt.Errorf("null owned city history field")
		}
	}
	var fact engine.AICityObservation
	if err := decodeCityHistoryJSON(raw, &fact); err != nil {
		return engine.AICityObservation{}, err
	}
	if fact.PlayerID != actor || strings.TrimSpace(fact.CityID) == "" || strings.TrimSpace(fact.TileID) == "" || fact.Turn < 0 || fact.Turn > turn || fact.Population < 0 || int64(fact.Population) > math.MaxInt32 || fact.PreviousPopulation < 0 || int64(fact.PreviousPopulation) > math.MaxInt32 {
		return engine.AICityObservation{}, fmt.Errorf("foreign/invalid owned city history fact")
	}
	switch fact.Kind {
	case engine.AICityCreated, engine.AICityCaptured:
		if fact.PreviousPopulation != 0 {
			return engine.AICityObservation{}, fmt.Errorf("invalid acquired-city previous population")
		}
	case engine.AICityLost:
		if fact.PreviousPopulation != fact.Population {
			return engine.AICityObservation{}, fmt.Errorf("invalid lost-city population")
		}
	case engine.AICityPopulationChanged:
		if fact.Population == fact.PreviousPopulation {
			return engine.AICityObservation{}, fmt.Errorf("unchanged city population history")
		}
	default:
		return engine.AICityObservation{}, fmt.Errorf("unknown owned city history kind")
	}
	if !fact.PositionKnown && (fact.X != 0 || fact.Y != 0) {
		return engine.AICityObservation{}, fmt.Errorf("unknown history geometry supplied coordinates")
	}
	if fact.Founding != nil {
		if len(foundingVersion) != 1 || foundingVersion[0] != rules.OriginalFoundingHistoryVersion || fact.Kind != engine.AICityCreated || fact.PreviousPopulation != 0 {
			return engine.AICityObservation{}, fmt.Errorf("unbound/unrelated founding history evidence")
		}
		if err := fact.Founding.Validate(); err != nil {
			return engine.AICityObservation{}, err
		}
	}
	fact.Ordinal = ordinal
	return fact, nil
}
func validateCityHistoryWindow(rows []store.AIObservationWindowRow, start, through, revision int64) error {
	if len(rows) == 0 {
		return ai.ErrCityHistoryGap
	}
	previousRevision := int64(0)
	for index, row := range rows {
		if row.Sequence != start+int64(index) || row.Sequence > through {
			return ai.ErrCityHistoryGap
		}
		if row.EventSequence != strconv.FormatInt(row.Sequence, 10) || row.Revision < 1 || row.Revision < previousRevision || row.Revision > revision {
			return fmt.Errorf("invalid city history event metadata")
		}
		previousRevision = row.Revision
	}
	if len(rows) < store.MaxAIObservationWindowRows && rows[len(rows)-1].Sequence != through {
		return ai.ErrCityHistoryGap
	}
	return nil
}

type admittedCityHistorySegment struct {
	Facts           []engine.AICityObservation
	ParentExhausted bool
}

func admitCityHistoryRow(row store.AIObservationWindowRow, scope ai.CityHistoryPage, turn, limit int, foundingVersion ...string) (admittedCityHistorySegment, error) {
	if !row.RecipientsValid {
		return admittedCityHistorySegment{}, fmt.Errorf("private city history recipient scope is malformed")
	}
	if row.ActorCount < 0 || row.ActorCount > math.MaxInt32 {
		return admittedCityHistorySegment{}, fmt.Errorf("invalid own city-history count")
	}
	switch row.BatchKind {
	case "", "null":
		if row.ActorCount != 0 || row.CitiesKind != "" {
			return admittedCityHistorySegment{}, fmt.Errorf("invalid absent private city-history batch")
		}
	case "object":
		if row.CitiesKind != "array" {
			return admittedCityHistorySegment{}, fmt.Errorf("invalid private city-history batch shape")
		}
	default:
		return admittedCityHistorySegment{}, fmt.Errorf("invalid private city-history batch kind")
	}
	if row.ActorCount > 0 && (row.Schema != engine.AIObservationVersion || row.GameID != strconv.FormatInt(scope.GameID, 10) || row.RulesHash != scope.RulesHash || row.CatalogHash != scope.CatalogHash) {
		return admittedCityHistorySegment{}, fmt.Errorf("private city history identity/version mismatch")
	}
	first := int64(0)
	if row.Sequence == scope.From.Sequence && scope.From.ActorOrdinal >= 0 {
		if int64(scope.From.ActorOrdinal) >= row.ActorCount {
			return admittedCityHistorySegment{}, fmt.Errorf("private city history cursor exceeds own entries")
		}
		first = int64(scope.From.ActorOrdinal) + 1
	}
	var entries []actorCityHistoryWire
	if err := decodeCityHistoryJSON(row.EntriesJSON, &entries); err != nil || entries == nil {
		return admittedCityHistorySegment{}, fmt.Errorf("invalid private city history entries")
	}
	if int64(len(entries)) != min(row.ActorCount-first, int64(limit+1)) {
		return admittedCityHistorySegment{}, fmt.Errorf("private city history entry prefix is incomplete")
	}
	segment := admittedCityHistorySegment{Facts: make([]engine.AICityObservation, len(entries)), ParentExhausted: first+int64(len(entries)) == row.ActorCount}
	for index, entry := range entries {
		if entry.ActorOrdinal == nil || *entry.ActorOrdinal != first+int64(index) {
			return admittedCityHistorySegment{}, fmt.Errorf("invalid private actor-relative city ordinal")
		}
		fact, err := admitActorCityFact(entry.Observation, scope.PlayerID, int(*entry.ActorOrdinal), turn, foundingVersion...)
		if err != nil {
			return admittedCityHistorySegment{}, err
		}
		segment.Facts[index] = fact
	}
	return segment, nil
}

// CityObservationHistory returns only actor-filtered, actor-renumbered own city
// facts through an explicit fixed snapshot frontier. A gap/retention loss is an
// error, never a falsely complete resync. It does not advance private work; the
// complete driver must atomically persist consumption with an ordinary command.
func (g *AIGateway) CityObservationHistory(ctx context.Context, gameID int64, playerID string, through int64, after ai.CityHistoryCursor, limit int) (ai.CityHistoryPage, error) {
	if ctx == nil {
		return ai.CityHistoryPage{}, fmt.Errorf("city history requires context")
	}
	if err := ctx.Err(); err != nil {
		return ai.CityHistoryPage{}, err
	}
	if through < 0 || after.Sequence < 0 || after.Sequence > through || after.ActorOrdinal < -1 || int64(after.ActorOrdinal) > math.MaxInt32 || after.Sequence == 0 && after.ActorOrdinal != -1 || limit < 1 || limit > store.MaxAIObservationPageEntries {
		return ai.CityHistoryPage{}, commandError(400, "invalid private city-history cursor/window")
	}
	state, err := g.readAIState(ctx, gameID, playerID)
	if err != nil {
		return ai.CityHistoryPage{}, err
	}
	player, known := statePlayer(state, playerID)
	if !known || player.Controller != engine.ControllerAI || player.Lifecycle != engine.PlayerActive {
		return ai.CityHistoryPage{}, commandError(403, "private city history requires its active server-controlled actor")
	}
	if state.Terminal.Ended {
		return ai.CityHistoryPage{}, ai.ErrTerminal
	}
	if state.AIControl == nil || state.AIControl.Version != engine.AIControllerVersion {
		return ai.CityHistoryPage{}, commandError(422, "private city history policy is unsupported")
	}
	if through > state.EventSequence {
		return ai.CityHistoryPage{}, commandError(409, "private city history frontier is in the future")
	}
	result := ai.CityHistoryPage{Schema: ai.CityHistoryPageVersion, GameID: gameID, PlayerID: player.ID, RulesHash: state.Rules.ContentHash, CatalogHash: state.AIControl.CatalogHash, ThroughSequence: through, From: after, Next: after, Cities: []ai.CityHistoryEntry{}}
	if after.Sequence == through && after.ActorOrdinal == -1 {
		result.Complete = true
		return result, nil
	}
	start := after.Sequence
	if after.ActorOrdinal == -1 {
		start++
	}
	rows, err := g.service.store.AIObservationWindow(ctx, gameID, player.ID, start, through, after.Sequence, after.ActorOrdinal, limit)
	if err != nil {
		return ai.CityHistoryPage{}, err
	}
	if err := validateCityHistoryWindow(rows, start, through, state.Revision); err != nil {
		return ai.CityHistoryPage{}, err
	}
	// Old history reads never required an executable runtime. Inspect ONLY the
	// additive profile first; legacy/empty profiles keep that admission contract.
	var profile struct {
		FoundingHistoryVersion rules.FoundingHistoryProfile `json:"founding_history_version"`
	}
	if err := json.Unmarshal(state.Rules.Definitions, &profile); err != nil {
		return ai.CityHistoryPage{}, err
	}
	if profile.FoundingHistoryVersion != "" {
		if _, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash); err != nil {
			return ai.CityHistoryPage{}, err
		}
	}
	for _, row := range rows {
		if err := ctx.Err(); err != nil {
			return ai.CityHistoryPage{}, err
		}
		segment, err := admitCityHistoryRow(row, result, state.Phase.Turn, limit, string(profile.FoundingHistoryVersion))
		if err != nil {
			return ai.CityHistoryPage{}, err
		}
		for _, fact := range segment.Facts {
			if len(result.Cities) == limit {
				result.Complete = false
				return result, nil
			}
			result.Cities = append(result.Cities, ai.CityHistoryEntry{Sequence: row.Sequence, Revision: row.Revision, Observation: fact})
			result.Next = ai.CityHistoryCursor{Sequence: row.Sequence, ActorOrdinal: fact.Ordinal}
		}
		if !segment.ParentExhausted {
			return result, nil
		}
		result.Next = ai.CityHistoryCursor{Sequence: row.Sequence, ActorOrdinal: -1}
	}
	result.Complete = result.Next.Sequence == through && result.Next.ActorOrdinal == -1
	return result, nil
}
