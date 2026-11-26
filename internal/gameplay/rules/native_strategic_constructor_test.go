package rules

import "testing"

func TestNativeStrategicConstructorUsesSingleSourcePersonalityBranchOrder(t *testing.T) {
	for _, tc := range []struct {
		personality OriginalAIStrategicPersonality
		want        string
	}{
		{OriginalAIStrategicPersonality{Barbarian: true, Scientist: true}, "STRATEGY_BARBARIAN"},
		{OriginalAIStrategicPersonality{Scientist: true, Military: true}, "STRATEGY_SCIENTIST_DEFAULT"},
		{OriginalAIStrategicPersonality{Military: true, Economic: true}, "STRATEGY_MILITARIST_DEFAULT"},
		{OriginalAIStrategicPersonality{Economic: true, Ecotopian: true}, "STRATEGY_ECONOMIC_DEFAULT"},
		{OriginalAIStrategicPersonality{Ecotopian: true, Diplomatic: true}, "STRATEGY_ECOTOPIAN_DEFAULT"},
		{OriginalAIStrategicPersonality{Diplomatic: true}, "STRATEGY_DIPLOMATIC_DEFAULT"},
		{OriginalAIStrategicPersonality{}, "STRATEGY_DEFAULT"},
	} {
		if got := InitialStrategicBase(tc.personality); got != tc.want {
			t.Fatalf("source InitStrategicState branch=%s want%s", got, tc.want)
		}
	}
}

func TestNativeStrategicConstructorCompilesActualRecordAndRetainedDefaults(t *testing.T) {
	input := originalAIInputFixture()
	input.Files["personalities.txt"] = []byte(`P0 { Discovery:Scientist } P1 { Discovery:Diplomatic Discovery:Military Trustworthiness:Chaotic Alignment:Evil Expansion:Maximum Exploration:Wide Conquest:Agressive }`)
	input.Files["strategies.txt"] = []byte(`STRATEGY_BARBARIAN { SciencePercent 30 } STRATEGY_MILITARIST_DEFAULT { SciencePercent 70 PublicWorksReserve 75 }`)
	catalog, err := CompileOriginalAI(input)
	if err != nil {
		t.Fatal(err)
	}
	program, err := NewOriginalAIProgram(catalog)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ id, base string }{{"P0", "STRATEGY_BARBARIAN"}, {"P1", "STRATEGY_MILITARIST_DEFAULT"}} {
		initial, err := program.InitialStrategicPolicy(tc.id)
		if err != nil || initial.Base != tc.base || len(initial.Overlays) != 0 {
			t.Fatal("not actual constructor-retained source", initial, err)
		}
	}
	if n := testing.AllocsPerRun(100, func() {
		initial, err := program.InitialStrategicPolicy("P1")
		if err != nil || initial.Overlays == nil || cap(initial.Overlays) != 0 {
			t.Fatal("invalid mutable birth policy")
		}
	}); n != 0 {
		t.Fatalf("immutable birth policy recompiled: %.0f allocations", n)
	}
	alias, err := program.InitialStrategicPolicy("p1")
	if err != nil || alias.Base != "STRATEGY_MILITARIST_DEFAULT" {
		t.Fatal(alias, err)
	}
	indexed, _ := program.Record("Personality", "P1")
	personality := OriginalStrategicPersonality(indexed)
	if personality.Barbarian || !personality.Military || !personality.Diplomatic || !personality.Chaotic || !personality.Evil || !personality.ExpansionMaximum || !personality.ExplorationWide || !personality.Aggressive {
		t.Fatal("native bit predicates collapsed", personality)
	}
	if _, err := program.InitialStrategicPolicy("missing"); err == nil {
		t.Fatal("invented unavailable source personality")
	}
}
