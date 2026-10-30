package engine

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeDiplomaticGenesisRejectsPartialOrForeignCanonicalClosures(t *testing.T) {
	for _, kind := range []string{"empty-participants", "foreign-participant", "duplicate-participant", "missing-owner-entry", "unmapped-static"} {
		t.Run(kind, func(t *testing.T) {
			state, program := nativeIdentityFixture(t)
			for _, player := range state.Players {
				if err := InitializeNativePlayerIdentity(&state, player.ID, rules.NativeGenderMale, program); err != nil {
					t.Fatal(err)
				}
			}
			if err := InitializeNativeDiplomaticGenesis(&state, program); err != nil {
				t.Fatal(err)
			}
			g := state.NativeDiplomaticGenesis
			switch kind {
			case "empty-participants":
				g.Entries[0].Participants = []string{}
			case "foreign-participant":
				g.Entries[0].Participants = append(g.Entries[0].Participants, "not-a-participant")
			case "duplicate-participant":
				g.Entries[0].Participants = append(g.Entries[0].Participants, g.Entries[0].Participants[0])
			case "missing-owner-entry":
				g.Entries = g.Entries[:len(g.Entries)-1]
			case "unmapped-static":
				g.Sources = append(g.Sources, NativeDiplomaticStaticSource{PersonalityID: "NOT_MAPPED", Ordinal: 999})
			}
			if err := ValidateState(state); err == nil {
				t.Fatal("incomplete/foreign canonical source or birth closure accepted")
			}
		})
	}
}
