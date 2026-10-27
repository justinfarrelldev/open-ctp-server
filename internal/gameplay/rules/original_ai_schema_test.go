package rules

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// Purpose: the admitted language must match the supplied 2003 source schemas,
// not later Apolyton data or a hand-picked supported-field subset. Copies are
// exact, read-only reference material; source edits require an explicit audit.
func TestOriginalAISchemasMatchSourceRelease(t *testing.T) {
	for name, want := range map[string]string{
		"goal.cdb":        "b380b21a30caf2a74e5b53eb8573cc4c6d676671d1f00b47ffc940074c67b5cc",
		"strategy.cdb":    "27a2c1934cb0912360f83349a90471b751da3a30ac5166592781e606cb7c2cc6",
		"personality.cdb": "e5ea003c40cf7eb6d1c2fc7e6542705fc014e48ed5b921c2016c74a7c3a77a28",
		"diplomacy.cdb":   "3a5eff840d1df606733f38a34998f281ef16c177fcaecc2aa59beac30d7c369b",
		"dipproposal.cdb": "4e8dabbd56b9c46dab022354c7a99cbd0c713bedc422efb4809d3bc16f0e2365",
		"dipthreat.cdb":   "4752e4afa4b6a7464de843734ab5c4a38eba22c796b29621cb6da23beb26f4d6",
	} {
		t.Run(name, func(t *testing.T) {
			embedded, err := originalAISchemaFiles.ReadFile("data/original-ai/" + name)
			if err != nil {
				t.Fatal(err)
			}
			if fmt.Sprintf("%x", sha256.Sum256(embedded)) != want {
				t.Fatal("schema differs from audited original source digest")
			}
			source, err := os.ReadFile(filepath.Join("..", "..", "..", "ctp2", "ctp2_source_code", "ctp2_code", "gs", "newdb", name))
			if os.IsNotExist(err) {
				t.Log("Original source tree unavailable; embedded bytes still checked against the audited source digest")
			} else if err != nil {
				t.Fatal(err)
			} else if !bytes.Equal(source, embedded) {
				t.Fatal("embedded schema differs from local original source")
			}
		})
	}
	schemas, hash, err := originalAISchemas()
	if err != nil {
		t.Fatal(err)
	}
	if len(schemas) != 12 || len(hash) != 64 {
		t.Fatalf("original schema coverage=%d hash=%s", len(schemas), hash)
	}
}

func schemaRecordFile(kind string) string {
	return map[string]string{"UnitBuildList": "UnitBuildLists.txt", "BuildingBuildList": "BuildingBuildLists.txt", "WonderBuildList": "WonderBuildLists.txt", "AdvanceList": "AdvanceLists.txt", "ImprovementList": "ImprovementLists.txt", "BuildListSequence": "BuildListSequences.txt", "Goal": "Goals.txt", "Strategy": "strategies.txt", "Personality": "personalities.txt", "DiplomacyProposal": "diplomacyproposal.txt", "DiplomacyThreat": "diplomacythreat.txt", "Diplomacy": "diplomacy.txt"}[kind]
}
func schemaReferenceValue(kind string) string {
	return map[string]string{"UnitBuildList": "UNIT_LIST_ROOT", "BuildingBuildList": "BUILDING_LIST_ROOT", "WonderBuildList": "WONDER_LIST_ROOT", "AdvanceList": "ADVANCE_LIST_ROOT", "ImprovementList": "IMPROVEMENT_LIST_ROOT", "BuildListSequence": "SEQUENCE_ROOT", "Goal": "GOAL_ROOT", "Strategy": "STRATEGY_ROOT", "Personality": "PERSONALITY_ROOT", "DiplomacyProposal": "PROPOSAL_ROOT", "DiplomacyThreat": "THREAT_ROOT", "Diplomacy": "DIPLOMACY_ROOT", "Unit": "UNIT_ROOT", "Building": "IMPROVE_ROOT", "Wonder": "WONDER_ROOT", "Advance": "ADVANCE_ROOT", "TerrainImprovement": "TILEIMP_ROOT", "Government": "GOVERNMENT_ROOT", "Order": "ORDER_MOVE"}[kind]
}

func originalSchemaFieldSample(field aiSchemaField, invalid bool) string {
	value := ""
	switch field.Type {
	case "flag":
		if invalid {
			return field.Name + " 1"
		}
		return field.Name
	case "int":
		value = "-3"
		if invalid {
			value = "not_an_integer"
		}
	case "float":
		value = "0.125"
		if invalid {
			value = "NaN"
		}
	case "record":
		value = schemaReferenceValue(field.Reference)
		if invalid {
			value = "MISSING_REFERENCE"
		}
	case "bits":
		value = field.Members[0]
		if invalid {
			value = "NO_SUCH_BIT"
		}
		return field.Name + ":" + value
	case "stringid":
		value = "STRING_KEY"
		if invalid {
			value = "\"not-an-id\""
		}
	case "string", "file":
		value = "\"literal\""
		if invalid {
			value = "unquoted"
		}
	case "struct":
		if invalid {
			return field.Name + " not_a_block"
		}
		for _, child := range field.Fields {
			value += originalSchemaFieldSample(child, false) + " "
		}
		return field.Name + " { " + value + " }"
	default:
		panic("uncovered original schema field type " + field.Type)
	}
	return field.Name + " " + value
}

// Purpose: every field and nested field admitted by the original source must
// survive and reject its own malformed shape/type. Each case's source is its
// exact .cdb path, not an assumed gameplay outcome. This prevents parse-only
// omission of a field when building the versioned policy catalog.
func TestOriginalAIEveryDeclaredFieldAndMalformedValue(t *testing.T) {
	schemas, _, err := originalAISchemas()
	if err != nil {
		t.Fatal(err)
	}
	kinds := make([]string, 0, len(schemas))
	for kind := range schemas {
		kinds = append(kinds, kind)
	}
	sort.Strings(kinds)
	for _, kind := range kinds {
		schema := schemas[kind]
		var walk func([]aiSchemaField, []aiSchemaField)
		walk = func(fields []aiSchemaField, parents []aiSchemaField) {
			for _, field := range fields {
				path := kind
				for _, p := range parents {
					path += "." + p.Name
				}
				path += "." + field.Name
				for _, bad := range []bool{false, true} {
					t.Run(fmt.Sprintf("%s/invalid-%v", path, bad), func(t *testing.T) {
						t.Log("Purpose: source-declared field presence, type/shape and closed reference semantics for " + path)
						body := originalSchemaFieldSample(field, bad)
						for i := len(parents) - 1; i >= 0; i-- {
							body = parents[i].Name + " { " + body + " }"
						}
						input := originalAIInputFixture()
						input.Files[schemaRecordFile(kind)] = []byte(schemaReferenceValue(kind) + " { " + body + " }")
						catalog, err := CompileOriginalAI(input)
						// Self inheritance is tested separately; for the field-inventory positive
						// case provide an actual acyclic parent instead of generating a false oracle.
						if field.Name == "Inherit" && !bad {
							input.Files[schemaRecordFile(kind)] = []byte(schemaReferenceValue(kind) + " { Inherit PARENT } PARENT {}")
							catalog, err = CompileOriginalAI(input)
						}
						if bad {
							if err == nil {
								t.Fatal("malformed field accepted")
							}
							return
						}
						if err != nil {
							t.Fatal(err)
						}
						record, ok := catalog.Record(kind, schemaReferenceValue(kind))
						if !ok {
							t.Fatal("record lost")
						}
						kept := record.Fields
						for _, parent := range parents {
							found := false
							for _, f := range kept {
								if f.Key == parent.Name {
									kept = f.Fields
									found = true
									break
								}
							}
							if !found {
								t.Fatal("parent field omitted")
							}
						}
						found := false
						for _, f := range kept {
							if f.Key == field.Name {
								found = true
							}
						}
						if !found {
							t.Fatal("declared field silently omitted")
						}
					})
				}
				if field.Type == "struct" {
					next := append(append([]aiSchemaField(nil), parents...), field)
					walk(field.Fields, next)
				}
			}
		}
		walk(schema.Fields, nil)
	}
}

func TestOriginalAIFieldNamesAreNotAFieldSubset(t *testing.T) {
	// Purpose: high-value scheduler/governor/diplomacy fields must be present in
	// the original schema, whereas later additions must not silently enter it.
	schemas, _, err := originalAISchemas()
	if err != nil {
		t.Fatal(err)
	}
	for kind, names := range map[string][]string{"Goal": {"Execute", "SquadClass", "ThreatBonus", "TargetProtectionWonder"}, "Strategy": {"GoalElement", "BuildListSequenceElement", "Offensive", "NuclearTargeting", "Research", "PopAssignmentElement"}, "Personality": {"Exploration", "Trustworthiness", "ThreatFollowThrough"}, "Diplomacy": {"ScenarioEvent", "WantMapTurns", "ProposalElement"}} {
		for _, name := range names {
			found := false
			for _, f := range schemas[kind].Fields {
				if f.Name == name {
					found = true
				}
			}
			if !found {
				t.Fatalf("original field %s.%s missing", kind, name)
			}
		}
	}
	for _, name := range []string{"UnGroupFirst", "InVisionRangeBonus", "ConnectionBoni"} {
		for _, f := range schemas["Goal"].Fields {
			if strings.EqualFold(f.Name, name) {
				t.Fatal("post-retail field in original schema")
			}
		}
	}
}
