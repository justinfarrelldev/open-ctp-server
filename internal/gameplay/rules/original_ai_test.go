package rules

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func originalAIInputFixture() OriginalAIInput {
	return OriginalAIInput{Files: map[string][]byte{
		"UnitBuildLists.txt":     []byte("UNIT_LIST_ROOT { Unit UNIT_ROOT }"),
		"BuildingBuildLists.txt": []byte("BUILDING_LIST_ROOT { Building IMPROVE_ROOT }"),
		"WonderBuildLists.txt":   []byte("WONDER_LIST_ROOT { Wonder WONDER_ROOT }"),
		"AdvanceLists.txt":       []byte("ADVANCE_LIST_ROOT { Advance ADVANCE_ROOT }"),
		"ImprovementLists.txt":   []byte("IMPROVEMENT_LIST_ROOT { Improvement TILEIMP_ROOT }"),
		"BuildListSequences.txt": []byte("SEQUENCE_ROOT { BuildListElement { GarrisonUnitBuildList } BuildListElement { BuildingBuildList BUILDING_LIST_ROOT } BuildListElement { Capitalization } }"),
		"Goals.txt":              []byte("GOAL_ROOT { SquadClass:CanExplore TargetType:Unexplored TargetOwner:Self Execute ORDER_MOVE ThreatBonus -20 ThreatenType:None ForceMatch:Special }"),
		"strategies.txt":         []byte("STRATEGY_ROOT { SciencePercent 0 PublicWorksReserve 100 Government GOVERNMENT_ROOT ImproveGrowthList IMPROVEMENT_LIST_ROOT Research ADVANCE_LIST_ROOT GoalElement { Goal GOAL_ROOT Priority 7000 MaxEval 25 MaxExec 0.1 ExecPerCity } SliderElement { Delta 3 Food } BuildListSequenceElement { Priority 10 BuildListSequence SEQUENCE_ROOT Default } }"),
		"personalities.txt":      []byte("PERSONALITY_ROOT { Exploration:Wide Expansion:Maximum Discovery:Scientist Conquest:Agressive Trustworthiness:Lawful Alignment:Good StrongGreeting GREETING_STRONG WeakGreeting GREETING_WEAK ThreatFollowThrough 0.5 Description PERSONALITY_DESCRIPTION }"),
		"diplomacyproposal.txt":  []byte("PROPOSAL_ROOT { Title PROPOSAL_TITLE Category:Treaty Type \"test\" Arg1:Percent Class:Treaty Excludes:Request Reciprocal PROPOSAL_ROOT Image \"image.tga\" ImageSlot 0 }"),
		"diplomacythreat.txt":    []byte("THREAT_ROOT { Title THREAT_TITLE Type \"threat\" Arg1:AgreementId Details THREAT_DETAILS }"),
		"diplomacy.txt":          []byte("DIPLOMACY_ROOT { ScenarioEvent { PositiveDecay 0.1 NegativeDecay 0.2 } Threaten 0 ProposalElement { Proposal PROPOSAL_ROOT SendPriority 5 AcceptPriority 0 } }"),
	}, References: []OriginalAIReference{{Kind: "Unit", IDs: []string{"UNIT_ROOT"}}, {Kind: "Building", IDs: []string{"IMPROVE_ROOT"}}, {Kind: "Wonder", IDs: []string{"WONDER_ROOT"}}, {Kind: "Advance", IDs: []string{"ADVANCE_ROOT"}}, {Kind: "TerrainImprovement", IDs: []string{"TILEIMP_ROOT"}}, {Kind: "Government", IDs: []string{"GOVERNMENT_ROOT"}}, {Kind: "Order", IDs: []string{"ORDER_MOVE"}}}}
}

func mustOriginalAI(t *testing.T, input OriginalAIInput) OriginalAICatalog {
	t.Helper()
	catalog, err := CompileOriginalAI(input)
	if err != nil {
		t.Fatal(err)
	}
	return catalog
}

// Purpose: original ctpdb consumes tokens by schema, not one field per line.
// Source: gs/newdb/strategy.cdb, StrategyRecord::GoalElement::Parse and
// DBLexer::{GetIntAssignment,GetFloatAssignment,GetBitIndex}.
func TestOriginalAIInlineSchemaAndSourceOrder(t *testing.T) {
	input := originalAIInputFixture()
	input.Files["Goals.txt"] = append(input.Files["Goals.txt"], []byte("\nGOAL_A { Execute ORDER_MOVE }\n")...)
	catalog := mustOriginalAI(t, input)
	if catalog.SchemaVersion != OriginalAISchemaVersion || len(catalog.Files) != 12 {
		t.Fatalf("catalog metadata=%+v", catalog)
	}
	goal, ok := catalog.Record("Goal", "goal_root")
	if !ok || goal.FirstValue("Execute") != "ORDER_MOVE" || goal.FirstValue("ThreatBonus") != "-20" || goal.FirstValue("SquadClass") != "CanExplore" {
		t.Fatalf("goal=%+v %v", goal, ok)
	}
	strategy, ok := catalog.Record("Strategy", "STRATEGY_ROOT")
	if !ok {
		t.Fatal("missing strategy")
	}
	if strategy.FirstValue("SciencePercent") != "0" {
		t.Fatal("explicit zero was lost")
	}
	field, ok := strategy.FirstBlock("GoalElement")
	if !ok || field.FirstValue("Priority") != "7000" || field.FirstValue("MaxExec") != "0.1" || !field.HasFlag("ExecPerCity") {
		t.Fatalf("inline goal element=%+v", field)
	}
	slider, _ := strategy.FirstBlock("SliderElement")
	if !slider.HasFlag("Food") || slider.FirstValue("Delta") != "3" {
		t.Fatalf("inline slider=%+v", slider)
	}
	for _, file := range catalog.Files {
		if file.Name == "Goals.txt" {
			if file.Records[0].ID != "GOAL_ROOT" || file.Records[1].ID != "GOAL_A" {
				t.Fatal("source-order database indices were sorted")
			}
		}
	}
}

// Purpose: unsupported post-2003 fields cannot silently masquerade as retail.
// Source: original goal/personality/strategy schemas versus the modified local
// installation's explicit 2005–2009 change logs. No retail-value golden inferred.
func TestOriginalAIRejectsPostRetailExtensions(t *testing.T) {
	for _, tc := range []struct{ file, body, field string }{
		{"Goals.txt", "GOAL_ROOT { Execute ORDER_MOVE UnGroupFirst }", "UnGroupFirst"},
		{"Goals.txt", "GOAL_ROOT { Execute ORDER_MOVE InVisionRangeBonus 200000 }", "InVisionRangeBonus"},
		{"Goals.txt", "GOAL_ROOT { Execute ORDER_MOVE ConnectionBoni { BarbarianBonus 1000 } }", "ConnectionBoni"},
		{"personalities.txt", "PERSONALITY_ROOT { DefaultStrategy STRATEGY_ROOT }", "DefaultStrategy"},
		{"strategies.txt", "STRATEGY_ROOT { BuildListSequenceElement { Priority 1 BuildListSequence SEQUENCE_ROOT SmallCities } }", "SmallCities"},
	} {
		t.Run(tc.field, func(t *testing.T) {
			input := originalAIInputFixture()
			input.Files[tc.file] = []byte(tc.body)
			if _, err := CompileOriginalAI(input); err == nil || !strings.Contains(err.Error(), tc.field) {
				t.Fatalf("unsupported %s accepted/error=%v", tc.field, err)
			}
		})
	}
}

// Purpose: closed original record references must resolve before scheduler use;
// missing targets and inheritance cycles formerly risk invalid database indexes.
func TestOriginalAIReferenceAndStructuralFailures(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*OriginalAIInput)
	}{
		{"missing-file", func(i *OriginalAIInput) { delete(i.Files, "Goals.txt") }},
		{"unknown-file", func(i *OriginalAIInput) { i.Files["custom.txt"] = []byte("CUSTOM {}") }},
		{"empty-file", func(i *OriginalAIInput) { i.Files["Goals.txt"] = nil }},
		{"missing-goal", func(i *OriginalAIInput) {
			i.Files["strategies.txt"] = []byte("STRATEGY_ROOT { GoalElement { Goal GOAL_ABSENT Priority 1 MaxEval 1 MaxExec 1 } }")
		}},
		{"missing-order", func(i *OriginalAIInput) { i.Files["Goals.txt"] = []byte("GOAL_ROOT { Execute ORDER_ABSENT }") }},
		{"missing-external-table", func(i *OriginalAIInput) { i.References = i.References[:len(i.References)-1] }},
		{"duplicate-reference-kind", func(i *OriginalAIInput) { i.References = append(i.References, i.References[0]) }},
		{"duplicate-reference-id", func(i *OriginalAIInput) { i.References[0].IDs = append(i.References[0].IDs, "unit_root") }},
		{"internal-table-in-external", func(i *OriginalAIInput) {
			i.References = append(i.References, OriginalAIReference{Kind: "Goal", IDs: []string{"GOAL_ROOT"}})
		}},
		{"duplicate-record", func(i *OriginalAIInput) {
			i.Files["Goals.txt"] = []byte("GOAL_ROOT { Execute ORDER_MOVE } goal_root { Execute ORDER_MOVE }")
		}},
		{"duplicate-scalar", func(i *OriginalAIInput) {
			i.Files["strategies.txt"] = []byte("STRATEGY_ROOT { SciencePercent 60 SciencePercent 0 }")
		}},
		{"unterminated", func(i *OriginalAIInput) {
			i.Files["strategies.txt"] = []byte("STRATEGY_ROOT { GoalElement { Goal GOAL_ROOT }")
		}},
		{"trailing-garbage", func(i *OriginalAIInput) { i.Files["Goals.txt"] = []byte("GOAL_ROOT { Execute ORDER_MOVE } junk") }},
		{"scalar-block", func(i *OriginalAIInput) { i.Files["strategies.txt"] = []byte("STRATEGY_ROOT { SciencePercent { x } }") }},
		{"unknown-bit", func(i *OriginalAIInput) {
			i.Files["Goals.txt"] = []byte("GOAL_ROOT { Execute ORDER_MOVE SquadClass:CanCheat }")
		}},
		{"bit-without-colon", func(i *OriginalAIInput) {
			i.Files["Goals.txt"] = []byte("GOAL_ROOT { Execute ORDER_MOVE SquadClass CanExplore }")
		}},
		{"int-overflow", func(i *OriginalAIInput) {
			i.Files["Goals.txt"] = []byte("GOAL_ROOT { Execute ORDER_MOVE ThreatBonus 2147483648 }")
		}},
		{"int-not-float", func(i *OriginalAIInput) {
			i.Files["Goals.txt"] = []byte("GOAL_ROOT { Execute ORDER_MOVE ThreatBonus 1.5 }")
		}},
		{"nonfinite-float", func(i *OriginalAIInput) {
			i.Files["personalities.txt"] = []byte("PERSONALITY_ROOT { ThreatFollowThrough NaN }")
		}},
		{"infinite-exponent", func(i *OriginalAIInput) {
			i.Files["personalities.txt"] = []byte("PERSONALITY_ROOT { ThreatFollowThrough 1e999 }")
		}},
		{"inherit-missing", func(i *OriginalAIInput) {
			i.Files["strategies.txt"] = []byte("STRATEGY_ROOT { Inherit STRATEGY_ABSENT }")
		}},
		{"inherit-self", func(i *OriginalAIInput) {
			i.Files["strategies.txt"] = []byte("STRATEGY_ROOT { Inherit STRATEGY_ROOT }")
		}},
		{"inherit-cycle", func(i *OriginalAIInput) {
			i.Files["strategies.txt"] = []byte("STRATEGY_ROOT { Inherit STRATEGY_OTHER } STRATEGY_OTHER { Inherit STRATEGY_ROOT }")
		}},
		{"inherit-over-capacity", func(i *OriginalAIInput) {
			i.Files["strategies.txt"] = []byte("STRATEGY_ROOT { Inherit STRATEGY_ONE Inherit STRATEGY_TWO } STRATEGY_ONE {} STRATEGY_TWO {}")
		}},
		{"duplicate-struct-field", func(i *OriginalAIInput) {
			i.Files["strategies.txt"] = []byte("STRATEGY_ROOT { GoalElement { Goal GOAL_ROOT Priority 1 Priority 2 } }")
		}},
		{"oversized-file", func(i *OriginalAIInput) { i.Files["Goals.txt"] = bytes.Repeat([]byte(" "), (4<<20)+1) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			input := originalAIInputFixture()
			tc.mutate(&input)
			if _, err := CompileOriginalAI(input); err == nil {
				t.Fatal("unsafe/ambiguous original AI catalog accepted")
			}
		})
	}
}

// Purpose: strings/comments/whitespace may not erase fields or change a quoted
// URL. Source: DBLexer syntax; catches the old line-based comment-strip hazard.
func TestOriginalAILexicalBoundaries(t *testing.T) {
	input := originalAIInputFixture()
	input.Files["Goals.txt"] = []byte("# 1\n// header\nGOAL_ROOT { Execute ORDER_MOVE ThreatBonus -2147483648 // comment\n ThreatenBonus 2147483647 SquadClass:canexplore }")
	input.Files["diplomacyproposal.txt"] = []byte("PROPOSAL_ROOT { Type \"http://example.invalid/#tag\" Image \"file name.tga\" }")
	catalog := mustOriginalAI(t, input)
	record, _ := catalog.Record("DiplomacyProposal", "PROPOSAL_ROOT")
	if record.FirstValue("Type") != "http://example.invalid/#tag" || record.FirstValue("Image") != "file name.tga" {
		t.Fatalf("quoted tokens corrupted=%+v", record)
	}
	goal, _ := catalog.Record("Goal", "GOAL_ROOT")
	if goal.FirstValue("SquadClass") != "CanExplore" {
		t.Fatal("bit name not normalized to original enum")
	}
	for _, bad := range []string{"GOAL_ROOT { Execute ORDER_MOVE @ }", "GOAL_ROOT { Execute ORDER_MOVE } }", "1 GOAL_ROOT { Execute ORDER_MOVE } 2", "GOAL_ROOT { Execute \"ORDER_MOVE\" }", "GOAL_ROOT { Execute ORDER_MOVE /* comment */ }", "GOAL_ROOT { Execute ORDER_MOVE ThreatBonus }"} {
		input := originalAIInputFixture()
		input.Files["Goals.txt"] = []byte(bad)
		if _, err := CompileOriginalAI(input); err == nil {
			t.Fatalf("accepted invalid syntax %q", bad)
		}
	}
}

// Purpose: pin all admitted records, exact source digests and order, reject
// corrupt/unknown schema during replay, and never share mutable caller graphs.
func TestOriginalAICanonicalRoundTripOwnershipAndTampering(t *testing.T) {
	input := originalAIInputFixture()
	catalog := mustOriginalAI(t, input)
	definitions, hash, err := CanonicalOriginalAI(catalog)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(definitions)
	if hash != hex.EncodeToString(sum[:]) {
		t.Fatal("catalog identity is not canonical-byte SHA-256")
	}
	decoded, err := DecodeOriginalAI(definitions, hash)
	if err != nil || !reflect.DeepEqual(decoded, catalog) {
		t.Fatalf("round trip=%v equal=%v", err, reflect.DeepEqual(decoded, catalog))
	}
	again, againHash, err := CanonicalOriginalAI(decoded)
	if err != nil || againHash != hash || !bytes.Equal(again, definitions) {
		t.Fatal("canonical replay changed")
	}
	record, _ := catalog.Record("Goal", "GOAL_ROOT")
	record.Fields[0].Values[0] = "mutated"
	fresh, _ := catalog.Record("Goal", "GOAL_ROOT")
	if fresh.Fields[0].Values[0] == "mutated" {
		t.Fatal("record lookup exposed owned graph")
	}
	input.Files["Goals.txt"][0] = 'X'
	input.References[0].IDs[0] = "changed"
	after, afterHash, err := CanonicalOriginalAI(catalog)
	if err != nil || afterHash != hash || !bytes.Equal(after, definitions) {
		t.Fatal("compiler retained mutable inputs")
	}
	if _, err := DecodeOriginalAI(definitions, strings.Repeat("0", 64)); err == nil {
		t.Fatal("bad canonical hash accepted")
	}
	for _, mutate := range []func(*OriginalAICatalog){func(c *OriginalAICatalog) { c.SchemaVersion = "future" }, func(c *OriginalAICatalog) { c.SchemaSHA256 = strings.Repeat("0", 64) }, func(c *OriginalAICatalog) { c.Files[0].SHA256 = "bad" }, func(c *OriginalAICatalog) { c.Files[0].Records[0].Fields[0].Values[0] = "UNIT_ABSENT" }, func(c *OriginalAICatalog) { c.Files[0].Name = "../UnitBuildLists.txt" }} {
		c, err := DecodeOriginalAI(definitions, hash)
		if err != nil {
			t.Fatal(err)
		}
		mutate(&c)
		if _, _, err := CanonicalOriginalAI(c); err == nil {
			t.Fatal("tampered catalog admitted")
		}
	}
	var unknown map[string]any
	if err := json.Unmarshal(definitions, &unknown); err != nil {
		t.Fatal(err)
	}
	unknown["unexpected"] = true
	bad, _ := json.Marshal(unknown)
	h := sha256.Sum256(bad)
	if _, err := DecodeOriginalAI(bad, hex.EncodeToString(h[:])); err == nil {
		t.Fatal("unknown wire field accepted")
	}
}

// Purpose: a directory's misleading name is not proof of vanilla provenance.
// All source data are read-only. The available modified Goals must fail the
// original schema rather than silently dropping UnGroupFirst/InVisionRangeBonus.
func TestOriginalAIRejectsAvailableModifiedGoalAsset(t *testing.T) {
	input := originalAIInputFixture()
	path := filepath.Join("..", "..", "..", "ctp2", "ctp2_released_game", "ctp2_data", "default", "aidata", "Goals.txt")
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		t.Skip("Optional modified-installation evidence unavailable; synthetic post-retail rejection tests still run")
	}
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte("Modifications from the original Activision code")) {
		t.Skip("Installation is not the audited modified-data fixture; do not infer its provenance from a directory name")
	}
	input.Files["Goals.txt"] = data
	if _, err := CompileOriginalAI(input); err == nil {
		t.Fatal("modified installation was certified as original-schema AI")
	}
}

// Purpose: source lexer grammar matters in addition to numeric value. DBLexer.l
// accepts -?[0-9]+ and -?[0-9]+\\.[0-9]*, not scientific notation, unary plus,
// leading-dot floats, underscore-leading names or multiline quoted strings.
func TestOriginalAIRejectsNonRetailLexemes(t *testing.T) {
	for _, tc := range []struct{ name, file, body string }{
		{"scientific", "personalities.txt", "PERSONALITY_ROOT { ThreatFollowThrough 1e2 }"},
		{"leading-dot", "personalities.txt", "PERSONALITY_ROOT { ThreatFollowThrough .5 }"},
		{"unary-plus-float", "personalities.txt", "PERSONALITY_ROOT { ThreatFollowThrough +0.5 }"},
		{"unary-plus-int", "Goals.txt", "GOAL_ROOT { Execute ORDER_MOVE ThreatBonus +3 }"},
		{"unary-plus-count", "Goals.txt", "+1\nGOAL_ROOT { Execute ORDER_MOVE }"},
		{"underscore-name", "diplomacythreat.txt", "_THREAT_ROOT {}"},
		{"multiline-string", "diplomacyproposal.txt", "PROPOSAL_ROOT { Type \"first\nsecond\" }"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := originalAIInputFixture()
			input.Files[tc.file] = []byte(tc.body)
			if _, err := CompileOriginalAI(input); err == nil {
				t.Fatal("lexeme not supported by original DBLexer accepted")
			}
		})
	}
}

func TestOriginalAILoadRequiresCompleteExplicitDirectory(t *testing.T) {
	// Purpose: caller-selected read-only input, no implicit fallback to mod assets.
	if _, err := LoadOriginalAI("", originalAIInputFixture().References); err == nil {
		t.Fatal("implicit asset directory accepted")
	}
	if _, err := LoadOriginalAI(filepath.Join(t.TempDir(), "absent"), originalAIInputFixture().References); err == nil {
		t.Fatal("missing explicit directory accepted")
	}
	files := OriginalAIFilenames()
	if len(files) != 12 {
		t.Fatalf("schema catalog files=%v", files)
	}
	files[0] = "changed"
	if OriginalAIFilenames()[0] == "changed" {
		t.Fatal("file manifest exposed mutable storage")
	}
}

// Purpose: replay validation must not admit values the source parser cannot
// represent, even if an attacker recomputes a canonical JSON content hash.
func TestOriginalAICanonicalRejectsUnrepresentableStrings(t *testing.T) {
	for _, value := range []string{"line\nbreak", "embedded\"quote"} {
		catalog := mustOriginalAI(t, originalAIInputFixture())
		for i := range catalog.Files {
			if catalog.Files[i].Name == "diplomacyproposal.txt" {
				catalog.Files[i].Records[0].Fields = []RetailRawField{{Key: "Type", Values: []string{value}}}
			}
		}
		if _, _, err := CanonicalOriginalAI(catalog); err == nil {
			t.Fatal("canonical catalog admitted a string absent from the source language")
		}
	}
}

func TestOriginalAIValidArrayOrdering(t *testing.T) {
	// Purpose: build-sequence and bit-group repetition have original semantics;
	// unlike scalar duplication these are not ambiguous singleton assignments.
	input := originalAIInputFixture()
	input.Files["strategies.txt"] = []byte("STRATEGY_ROOT { Government GOVERNMENT_ROOT Government GOVERNMENT_ROOT GoalElement { Goal GOAL_ROOT Priority 2 MaxEval 1.5 MaxExec 0.1 PerCity } GoalElement { Goal GOAL_ROOT Priority 1 MaxEval 2 MaxExec 1 } }")
	c := mustOriginalAI(t, input)
	s, _ := c.Record("Strategy", "STRATEGY_ROOT")
	if len(s.Values("Government")) != 2 {
		t.Fatal("government list silently deduplicated")
	}
	goals, err := c.StrategyGoals("STRATEGY_ROOT")
	if err != nil || len(goals) != 2 || goals[0].Priority != 2 || goals[1].Priority != 1 || !goals[0].PerCity {
		t.Fatalf("typed source-order goals=%+v %v", goals, err)
	}
	if _, err := c.StrategyGoals("absent"); err == nil {
		t.Fatal("missing strategy treated as empty policy")
	}
	for _, file := range c.Files {
		expected := sha256.Sum256(input.Files[file.Name])
		if file.SHA256 != fmt.Sprintf("%x", expected) {
			t.Fatalf("source digest mismatch %s", file.Name)
		}
	}
}
