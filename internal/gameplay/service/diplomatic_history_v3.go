package service

import (
	"context"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/store"
)

func admitActorDiplomaticFactV3(raw []byte, actor string, ordinal, turn int) (engine.AIDiplomaticObservation, error) {
	return admitDiplomaticFact(raw, actor, ordinal, turn, engine.ValidateAIDiplomaticObservationV3)
}
func (g *AIGateway) DiplomaticObservationHistoryV3(ctx context.Context, gameID int64, actor string, through int64, after ai.DiplomaticHistoryCursor, limit int) (ai.DiplomaticHistoryPage, error) {
	version := ""
	family := actorHistoryFamily[engine.AIDiplomaticObservation]{schema: engine.AIDiplomaticObservationVersion3, gap: ai.ErrDiplomaticHistoryGap, admit: func(raw []byte, actor string, ordinal, turn int) (engine.AIDiplomaticObservation, error) {
		f, err := admitActorDiplomaticFactV3(raw, actor, ordinal, turn)
		if err != nil {
			return f, err
		}
		return f, engine.ValidateInitialCompoundEvidenceCapability(f, version)
	},
		authorize: func(s engine.State) error {
			runtime, err := rules.CompileRuntime(s.Rules.Definitions, s.Rules.ContentHash)
			if err != nil {
				return err
			}
			version = runtime.NativeInitialCompoundVersion
			if s.AIControl == nil || s.AIControl.DiplomaticHistoryVersion != engine.AIDiplomaticObservationVersion3 || s.DiplomaticProtocol == nil || s.DiplomaticProtocol.Version != rules.OriginalDiplomaticCommandsVersion {
				return fmt.Errorf("actual native V3 history unavailable")
			}
			identity, err := engine.OwnNativePlayerIdentity(s, actor)
			if err != nil {
				return err
			}
			if identity == nil {
				return fmt.Errorf("actual native history owner identity unavailable")
			}
			hash, err := engine.NativePlayerIdentityHash(*identity)
			if err != nil {
				return err
			}
			for _, policy := range s.DiplomaticProtocol.Policies {
				if policy.PlayerID == actor && policy.NativeIdentityHash == hash {
					return nil
				}
			}
			return fmt.Errorf("native history policy/actual owner binding unavailable")
		}, window: func(ctx context.Context, id int64, actor string, start, end, seq int64, ord, bound int) ([]store.AIObservationWindowRow, error) {
			return g.service.store.AIDiplomaticWindow(ctx, id, actor, start, end, seq, ord, bound)
		}}
	result, err := readActorHistory(ctx, g, gameID, actor, through, actorHistoryCursor{Sequence: after.Sequence, ActorOrdinal: after.ActorOrdinal}, limit, family)
	if err != nil {
		return ai.DiplomaticHistoryPage{}, err
	}
	page := ai.DiplomaticHistoryPage{Schema: ai.NativeDiplomaticHistoryPageVersion, GameID: result.Scope.GameID, PlayerID: actor, RulesHash: result.Scope.RulesHash, CatalogHash: result.Scope.CatalogHash, ThroughSequence: through, From: after, Next: ai.DiplomaticHistoryCursor{Sequence: result.Next.Sequence, ActorOrdinal: result.Next.ActorOrdinal}, Complete: result.Complete, Diplomacy: []ai.DiplomaticHistoryEntry{}}
	for _, entry := range result.Entries {
		page.Diplomacy = append(page.Diplomacy, ai.DiplomaticHistoryEntry{Sequence: entry.Sequence, Revision: entry.Revision, Observation: entry.Observation})
	}
	return page, nil
}
