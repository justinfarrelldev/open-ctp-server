package rules

import (
	"fmt"
	"reflect"
	"sync"
	"testing"
)

func originalAIProgramFixture(t *testing.T) *OriginalAIProgram {
	t.Helper()
	input := originalAIInputFixture()
	for i := range input.References {
		if input.References[i].Kind == "Government" {
			input.References[i].IDs = []string{"GOVERNMENT_ROOT", "GOVERNMENT_SECOND", "GOVERNMENT_THIRD"}
		}
	}
	input.Files["Goals.txt"] = []byte("GOAL_ROOT { Execute ORDER_MOVE } GOAL_OTHER { Execute ORDER_MOVE }")
	input.Files["strategies.txt"] = []byte(`
STRATEGY_ROOT {
 Government GOVERNMENT_ROOT
 Government GOVERNMENT_SECOND
 SciencePercent 60 PublicWorksPercent 30 PublicWorksReserve 100
 Research ADVANCE_LIST_ROOT ImproveGrowthList IMPROVEMENT_LIST_ROOT
 SliderElement { Delta 3 Food }
 PopAssignmentElement { Specialists 0.5 ScientistPercent 0.5 Default }
 GoalElement { Goal GOAL_ROOT Priority 10 MaxEval 25 MaxExec 12 PerCity }
 GoalElement { Goal GOAL_OTHER Priority 20 MaxEval 3 MaxExec 1 }
 BuildListSequenceElement { Priority 10 BuildListSequence SEQUENCE_ROOT Default }
 Offensive { AttackMatch 1.5 DefenseMatch 2 RangedMatch 3 BombardMatch 4 ValueMatch 5 }
 NuclearFirstStrike:Enabled NuclearTargeting:Enabled
}
STRATEGY_CHILD {
 Inherit STRATEGY_ROOT
 Government GOVERNMENT_THIRD
 SciencePercent 0
 GoalElement { Goal GOAL_ROOT Priority 90 MaxEval 1.5 MaxExec 0.1 ExecPerCity }
 SliderElement { Delta -3 Gold }
 PopAssignmentElement { Specialists 0 ScientistPercent 0 Default }
 BuildListSequenceElement { Priority 99 BuildListSequence SEQUENCE_ROOT Top 0.2 ThreatenedCities }
 Offensive { AttackMatch 2 }
 NuclearTargeting:Disabled
}
STRATEGY_OVERLAY { PublicWorksPercent 0 GoalElement { Goal GOAL_OTHER Priority 70 } }
STRATEGY_GOVERNMENTS { Government GOVERNMENT_THIRD Government GOVERNMENT_ROOT Government GOVERNMENT_SECOND }
STRATEGY_NO_FLAGS {}
`)
	input.Files["diplomacyproposal.txt"] = []byte(`PROPOSAL_ROOT { Type "root" } PROPOSAL_OTHER { Type "other" }`)
	input.Files["diplomacy.txt"] = []byte(`
DIPLOMACY_ROOT {
 Threaten 10 WantMapTurns 20
 ScenarioEvent { PositiveDecay 0.1 NegativeDecay 0.2 }
 ProposalElement { Proposal PROPOSAL_ROOT SendPriority 10 AcceptPriority 20 SenderRegardResult 30 }
}
DIPLOMACY_CHILD {
 Inherit DIPLOMACY_ROOT Threaten 0
 ScenarioEvent { PositiveDecay 0.5 }
 ProposalElement { Proposal PROPOSAL_ROOT SendPriority 99 }
 ProposalElement { Proposal PROPOSAL_OTHER SendPriority 50 }
}
`)
	program, err := NewOriginalAIProgram(mustOriginalAI(t, input))
	if err != nil {
		t.Fatal(err)
	}
	return program
}

func TestOriginalAIProgramRecordCollectionOwnsNativeOrderAndFields(t *testing.T) {
	program := originalAIProgramFixture(t)
	records := program.Records("Goal")
	if len(records) != 2 || records[0].Ordinal != 0 || records[0].Record.ID != "GOAL_ROOT" || records[1].Ordinal != 1 || records[1].Record.ID != "GOAL_OTHER" {
		t.Fatalf("native record collection=%+v", records)
	}
	records[0].Record.Fields[0].Values[0] = "mutated"
	again := program.Records("Goal")
	if again[0].Record.FirstValue("Execute") != "ORDER_MOVE" {
		t.Fatal("record collection aliases immutable program")
	}
	var absent *OriginalAIProgram
	if absent.Records("Goal") != nil || program.Records("Unknown") != nil {
		t.Fatal("missing kind/program invented record collection")
	}
}

func TestOriginalAIProgramIndexedRecordOwnsNativeOrdinalAndFields(t *testing.T) {
	program := originalAIProgramFixture(t)
	record, known := program.Record("Goal", "goal_other")
	if !known || record.Ordinal != 1 || record.Record.FirstValue("Execute") != "ORDER_MOVE" {
		t.Fatalf("indexed source record=%+v %v", record, known)
	}
	record.Record.Fields[0].Values[0] = "corrupted"
	again, _ := program.Record("Goal", "GOAL_OTHER")
	if again.Record.FirstValue("Execute") != "ORDER_MOVE" {
		t.Fatal("indexed record aliases compiled policy")
	}
	var absent *OriginalAIProgram
	if _, known := absent.Record("Goal", "GOAL_OTHER"); known {
		t.Fatal("nil program invented record")
	}
	if _, known := program.Record("Goal", "missing"); known {
		t.Fatal("missing record lookup fabricated ordinal0")
	}
}

// Purpose: SetStrategy recursively copies the root then uses generated Merge;
// a shorter government overlay overwrites a prefix without truncating its tail.
// Source: Diplomat::SetStrategy and StrategyRecord::Merge.
func TestOriginalAIProgramStrategyInheritance(t *testing.T) {
	p := originalAIProgramFixture(t)
	s, err := p.Strategy("STRATEGY_CHILD", nil)
	if err != nil {
		t.Fatal(err)
	}
	if value, ok := s.Scalar("SciencePercent"); !ok || value != "0" {
		t.Fatalf("explicit zero override=%q %v", value, ok)
	}
	if value, ok := s.Scalar("PublicWorksReserve"); !ok || value != "100" {
		t.Fatalf("inherited scalar=%q %v", value, ok)
	}
	if got := s.Values("Government"); !reflect.DeepEqual(got, []string{"GOVERNMENT_THIRD", "GOVERNMENT_SECOND"}) {
		t.Fatalf("government prefix=%v", got)
	}
	goals, err := s.Goals()
	if err != nil || len(goals) != 2 || goals[0].Priority != 90 || goals[1].Priority != 20 || goals[0].PerCity || !goals[0].ExecPerCity {
		t.Fatalf("slot replacement=%+v %v", goals, err)
	}
	if got := s.Elements("SliderElement"); len(got) != 1 || got[0].FirstValue("Delta") != "3" || !got[0].HasFlag("Food") {
		t.Fatalf("SliderElement equality is false in source; got=%+v", got)
	}
	if got := s.Elements("PopAssignmentElement"); len(got) != 1 || got[0].FirstValue("Specialists") != "0.5" {
		t.Fatalf("population assignment unexpectedly deep-merged: %+v", got)
	}
	sequence := s.Elements("BuildListSequenceElement")
	if len(sequence) != 1 || sequence[0].FirstValue("Priority") != "99" || sequence[0].HasFlag("Default") || !sequence[0].HasFlag("ThreatenedCities") {
		t.Fatalf("sequence replacement=%+v", sequence)
	}
	if n := testing.AllocsPerRun(100, func() {
		b, ok := s.BlockValues("Offensive")
		if !ok || b.FirstValue("AttackMatch") != "2" || b.FirstValue("DefenseMatch") != "0" || b.FirstValue("Unknown") != "" {
			t.Fatal("wrong read-only block")
		}
	}); n != 0 {
		t.Fatalf("scalar block access allocates %.0f times", n)
	}
	block, ok := s.Block("Offensive")
	if !ok || block.FirstValue("AttackMatch") != "2" || block.FirstValue("DefenseMatch") != "0" || block.FirstValue("ValueMatch") != "0" {
		t.Fatalf("force-match assignment must zero absent constructor fields: %+v %v", block, ok)
	}
	if !reflect.DeepEqual(s.Values("NuclearTargeting"), []string{"Disabled"}) || !reflect.DeepEqual(s.Values("NuclearFirstStrike"), []string{"Enabled"}) {
		t.Fatal("bit group replacement changed")
	}
}

// Purpose: MergeStrategy merges each overlay's inheritance chain into existing
// state without resetting it. Caller order matters; do not invent a new sort.
func TestOriginalAIProgramOrderedOverlayAndGrowingGovernmentList(t *testing.T) {
	p := originalAIProgramFixture(t)
	s, err := p.Strategy("STRATEGY_ROOT", []string{"STRATEGY_CHILD", "STRATEGY_OVERLAY", "STRATEGY_GOVERNMENTS"})
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := s.Scalar("PublicWorksPercent"); !ok || v != "0" {
		t.Fatalf("late overlay=%q %v", v, ok)
	}
	if got := s.Values("Government"); !reflect.DeepEqual(got, []string{"GOVERNMENT_THIRD", "GOVERNMENT_ROOT", "GOVERNMENT_SECOND"}) {
		t.Fatalf("resized list=%v", got)
	}
	goals, err := s.Goals()
	if err != nil || goals[0].Priority != 90 || goals[1].Priority != 70 || goals[1].MaxEval != 0 || goals[1].MaxExec != 0 {
		t.Fatalf("slot default values=%+v %v", goals, err)
	}
	// The child re-merges its own root; reversing overlays restores root PW=30.
	reversed, err := p.Strategy("STRATEGY_ROOT", []string{"STRATEGY_OVERLAY", "STRATEGY_CHILD"})
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := reversed.Scalar("PublicWorksPercent"); v != "30" {
		t.Fatalf("inherited overlay did not reapply parent: %s", v)
	}
}

// Purpose: generated Merge changes values but does not OR optional presence
// flags into its destination. Preserve this observable source behavior; never
// return an uninitialized variable when a getter reports absence.
func TestOriginalAIProgramPreservesBaseOptionalPresence(t *testing.T) {
	p := originalAIProgramFixture(t)
	s, err := p.Strategy("STRATEGY_NO_FLAGS", []string{"STRATEGY_ROOT"})
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := s.Scalar("SciencePercent"); ok || v != "" {
		t.Fatalf("overlay invented a base presence flag: %q %v", v, ok)
	}
	if _, ok := s.BlockValues("Offensive"); ok {
		t.Fatal("unavailable block exposed by read-only accessor")
	}
	if _, ok := s.Block("Offensive"); ok {
		t.Fatal("overlay invented optional struct presence")
	}
	if len(s.Elements("GoalElement")) != 0 {
		t.Fatal("Merge appended new slots rather than replacing matching existing slots")
	}
	// Bit groups have their own masks and are explicitly replaced by Merge.
	if !reflect.DeepEqual(s.Values("NuclearTargeting"), []string{"Enabled"}) {
		t.Fatal("bit-group update incorrectly treated as optional getter")
	}
}

// Purpose: non-Bit improvement-list records are not touched by generated Merge;
// optional source values and whole struct assignments follow their own rules.
func TestOriginalAIProgramEveryOptionalScalar(t *testing.T) {
	schemas, _, err := originalAISchemas()
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"Strategy", "Diplomacy"} {
		for _, field := range schemas[kind].Fields {
			if !field.Optional || field.Type == "struct" || field.Type == "flag" {
				continue
			}
			t.Run(kind+"."+field.Name, func(t *testing.T) {
				t.Log("Purpose: source optional assignment preserves explicit zero and base flag for " + kind + "." + field.Name)
				sample := originalSchemaFieldSample(field, false)
				input := originalAIInputFixture()
				file := schemaRecordFile(kind)
				root := schemaReferenceValue(kind)
				input.Files[file] = []byte(root + " { " + sample + " } CHILD { Inherit " + root + " " + sample + " }")
				p, err := NewOriginalAIProgram(mustOriginalAI(t, input))
				if err != nil {
					t.Fatal(err)
				}
				var s *OriginalAIEffectiveRecord
				if kind == "Strategy" {
					s, err = p.Strategy("CHILD", nil)
				} else {
					s, err = p.Diplomacy("CHILD")
				}
				if err != nil {
					t.Fatal(err)
				}
				if _, ok := s.Scalar(field.Name); !ok {
					t.Fatal("source-present optional field lost")
				}
			})
		}
	}
}

// Purpose: ChangeDiplomacy recurses through inheritance, replaces keyed proposal
// slots (not append), retains base optional flags, and resets absent inner fields
// to constructor defaults. Source: DiplomacyRecord::{Merge,ProposalElement}.
func TestOriginalAIProgramDiplomacyInheritance(t *testing.T) {
	p := originalAIProgramFixture(t)
	d, err := p.Diplomacy("DIPLOMACY_CHILD")
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := d.Scalar("Threaten"); !ok || v != "0" {
		t.Fatalf("explicit zero threat=%q %v", v, ok)
	}
	decay, ok := d.Block("ScenarioEvent")
	if !ok || decay.FirstValue("PositiveDecay") != "0.5" || decay.FirstValue("NegativeDecay") != "0" {
		t.Fatalf("whole decay assignment=%+v %v", decay, ok)
	}
	proposals := d.Elements("ProposalElement")
	if len(proposals) != 1 || proposals[0].FirstValue("SendPriority") != "99" || proposals[0].FirstValue("AcceptPriority") != "" {
		t.Fatalf("proposal matching/defaults=%+v", proposals)
	}
	if len(proposals[0].ChildValues("AcceptPriority")) != 0 {
		t.Fatal("absent optional constructor value confused with presence")
	}
}

// Purpose: the immutable compiled policy must survive concurrent calls, caller
// mutation and reconstruction from the exact catalog identity without aliasing.
func TestOriginalAIProgramOwnershipAndRebuild(t *testing.T) {
	input := originalAIInputFixture()
	catalog := mustOriginalAI(t, input)
	raw, hash, err := CanonicalOriginalAI(catalog)
	if err != nil {
		t.Fatal(err)
	}
	p, err := NewOriginalAIProgram(catalog)
	if err != nil {
		t.Fatal(err)
	}
	catalog.Files[0].Records[0].Fields[0].Values[0] = "changed"
	s, err := p.Strategy("STRATEGY_ROOT", nil)
	if err != nil {
		t.Fatal(err)
	}
	values := s.Values("Government")
	values[0] = "changed"
	if s.Values("Government")[0] == "changed" {
		t.Fatal("array result aliases policy")
	}
	fields := s.Elements("GoalElement")
	fields[0].Fields[0].Values[0] = "changed"
	again, _ := s.Goals()
	if again[0].GoalID == "changed" {
		t.Fatal("nested result aliases policy")
	}
	decoded, err := DecodeOriginalAI(raw, hash)
	if err != nil {
		t.Fatal(err)
	}
	restarted, err := NewOriginalAIProgram(decoded)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := restarted.Strategy("STRATEGY_ROOT", nil)
	if err != nil {
		t.Fatal(err)
	}
	if p.ContentHash() != hash || !reflect.DeepEqual(restored.Elements("GoalElement"), s.Elements("GoalElement")) {
		t.Fatal("rebuild changed policy")
	}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			x, err := p.Strategy("STRATEGY_ROOT", nil)
			if err != nil {
				t.Error(err)
				return
			}
			if v, _ := x.Scalar("PublicWorksReserve"); v != "100" {
				t.Errorf("concurrent policy=%s", v)
			}
		}()
	}
	wg.Wait()
}

func TestOriginalAIProgramErrors(t *testing.T) {
	// Purpose: invalid policy state must fail closed, never synthesize a strategy
	// or dereference a missing database object during authoritative AI execution.
	p := originalAIProgramFixture(t)
	if _, err := p.Strategy("absent", nil); err == nil {
		t.Fatal("missing base accepted")
	}
	if _, err := p.Strategy("STRATEGY_ROOT", []string{"absent"}); err == nil {
		t.Fatal("missing overlay accepted")
	}
	if _, err := p.Diplomacy("absent"); err == nil {
		t.Fatal("missing diplomacy accepted")
	}
	catalog := mustOriginalAI(t, originalAIInputFixture())
	catalog.SchemaVersion = "bad"
	if _, err := NewOriginalAIProgram(catalog); err == nil {
		t.Fatal("bad schema compiled")
	}
	s, err := p.Strategy("STRATEGY_ROOT", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Scalar("NoSuchField"); ok {
		t.Fatal("unknown field exposed")
	}
	if _, err := s.GoalByID("GOAL_ABSENT"); err == nil {
		t.Fatal("missing goal silently synthesized")
	}
	for _, name := range []string{"GOAL_ROOT", "goal_other"} {
		if _, err := s.GoalByID(name); err != nil {
			t.Fatal(fmt.Errorf("source goal lookup %s: %w", name, err))
		}
	}
}

func TestOriginalAIEffectiveGoalsReadWithoutCopyingRawTree(t *testing.T) {
	s, err := originalAIProgramFixture(t).Strategy("STRATEGY_CHILD", []string{"STRATEGY_OVERLAY"})
	if err != nil {
		t.Fatal(err)
	}
	want, err := originalAIStrategyGoals(s.Elements("GoalElement"))
	if err != nil {
		t.Fatal(err)
	}
	if len(want) != 2 || want[1].MaxEval != 0 || want[1].Priority != 70 {
		t.Fatal("fixture no longer exercises constructor defaults and replacement")
	}
	var got []OriginalAIGoalElement
	alloc := testing.AllocsPerRun(25, func() {
		got, err = s.Goals()
		if err != nil {
			t.Fatal(err)
		}
	})
	if !reflect.DeepEqual(got, want) {
		t.Fatal(got, want)
	}
	got[1].GoalID = "changed"
	again, err := s.Goals()
	if err != nil || !reflect.DeepEqual(again, want) {
		t.Fatal("typed result aliases strategy", err)
	}
	t.Logf("owned two-goal read allocations: %.0f", alloc)
	if alloc > 3 {
		t.Fatalf("reading two typed goals allocates %.0f times; want <=3", alloc)
	}
}
