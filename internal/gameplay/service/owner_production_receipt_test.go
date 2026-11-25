package service

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestOwnerProductionReceiptPreservesExactProjection(t *testing.T) {
	fixture, err := rules.ServerOwnedSyntheticRuleset()
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := rules.CompileRuntime(fixture.CanonicalJSON, fixture.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	runtime.ProductionTimingVersion = rules.OwnerProductionCadenceVersion
	runtime.ManagementTimingVersion = rules.OriginalManagementTimingVersion
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state := engine.State{Rules: engine.RulesPin{Definitions: raw, ContentHash: hash}}
	format, err := resultFormatForCommand(state, CommandRequest{Type: engine.CommandRoundComplete}, nil)
	if err != nil || format != OwnerProductionGameplayResultVersion {
		t.Fatal(format, err)
	}
	public, stored, err := encodeStoredResult(Result{ResultFormat: format, Revision: 1, ReceiptID: "end", ViewerProjection: json.RawMessage(`{"z":9007199254740993,"a":"awaiting-owner-begin"}`)})
	if err != nil {
		t.Fatal(err)
	}
	replayed, err := decodeStoredResult(stored)
	if err != nil || !bytes.Equal(replayed.Receipt, public) {
		t.Fatal("owner boundary result changed on receipt replay", err)
	}
}
