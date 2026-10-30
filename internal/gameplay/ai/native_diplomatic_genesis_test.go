package ai

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func sourceGenesisFixture(t *testing.T, ownIndex int, personality string) (engine.State, *rules.OriginalAIProgram, ControllerInput) {
	t.Helper()
	p := persistentDiplomacyProgram(t)
	s, _ := observedResearchStopsFixture(t)
	s.Cities = nil
	s.Diplomacy = nil
	s.Proposals = nil
	s.AIControl.Players = nil
	r, err := rules.CompileRuntime(s.Rules.Definitions, s.Rules.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	r.PlayerIndexVersion = rules.OriginalPlayerIndexVersion
	r.NativePersonalities, err = rules.ImportNativeCivilizationPersonalities([]byte("CIV {\n CIV_PERSONALITY_MALE "+personality+"\n CIV_PERSONALITY_FEMALE "+personality+"\n}"), p)
	if err != nil {
		t.Fatal(err)
	}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	s.Rules.Definitions = raw
	s.Rules.ContentHash = hash
	s.AIControl.RulesHash = hash
	s.AIControl.CatalogHash = p.ContentHash()
	for n := range s.Players {
		index := 2
		if s.Players[n].ID == "own" {
			index = ownIndex
		}
		s.Players[n].NativeIndex = &index
	}
	for n := range s.Nations {
		s.Nations[n].CivilizationID = "CIV"
	}
	if ownIndex == 0 {
		for n := range s.Players {
			if s.Players[n].ID == "own" {
				old := s.Players[n].NationID
				s.Players[n].NationID = "nation-barbarian"
				for k := range s.Nations {
					if s.Nations[k].ID == old {
						s.Nations[k].ID = "nation-barbarian"
					}
				}
			}
		}
	}

	for _, player := range s.Players {
		if err := engine.InitializeNativePlayerIdentity(&s, player.ID, rules.NativeGenderMale, p); err != nil {
			t.Fatal(err)
		}
	}
	if err := engine.InitializeNativeDiplomaticGenesis(&s, p); err != nil {
		t.Fatal(err)
	}
	return s, p, ownedRallyPassInput(t, s)
}
func TestNativeDiplomaticSourceGenesisActualRoleAndPersonalityGuardsIndependent(t *testing.T) {
	ctx := context.Background()
	for _, test := range []struct {
		index       int
		personality string
	}{{0, "P"}, {1, "P0"}, {1, "P"}} {
		t.Run(test.personality+string(rune('0'+test.index)), func(t *testing.T) {
			_, p, in := sourceGenesisFixture(t, test.index, test.personality)
			g, err := PrepareNativeDiplomaticSourceGenesis(ctx, in, p)
			if err != nil {
				t.Fatal(err)
			}
			if g.Birth().Political != (test.index != 0) || g.Snapshot().PersonalityID != test.personality || g.Snapshot().Cursor != (DiplomaticHistoryCursor{ActorOrdinal: -1}) {
				t.Fatal("source role/ordinal/genesis conflated", g.Birth())
			}
			admitted, err := AdmitNativeDiplomaticSourceGenesis(ctx, in, p)
			if err != nil || admitted.diplomaticAdmission == nil || admitted.diplomaticAdmission.genesis == nil {
				t.Fatal("actual source admission missing", err)
			}
			g, err = AdvanceNativeDiplomaticGenesisAttributes(ctx, in, p, g, newDiplomaticAttributesBoundary(in))
			if err != nil {
				t.Fatal(err)
			}
			if !g.Snapshot().NeedsStrategy || g.Snapshot().CacheGeneration != 1 {
				t.Fatal("own0 or ordinal0 silently skipped actual source phase")
			}
			retained := g.Snapshot().Strategy
			g, err = FinishNativeDiplomaticGenesisTurn(ctx, in, p, g, newDiplomaticStrategyBoundary(in, retained))
			if err != nil {
				t.Fatal(err)
			}
			if g.Snapshot().AttributesPending || g.Snapshot().NeedsStrategy {
				t.Fatal("source phase not complete")
			}
			missing := in
			missing.Projection.OwnDiplomaticGenesis = nil
			if _, err := PrepareNativeDiplomaticSourceGenesis(ctx, missing, p); err == nil {
				t.Fatal("missing canonical baseline backfilled")
			}
		})
	}
}
