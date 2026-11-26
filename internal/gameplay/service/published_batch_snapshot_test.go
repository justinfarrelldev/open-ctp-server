package service

import (
	"bytes"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestFinalEncoderPublishesOnlyFlushedSnapshot(t *testing.T) {
	var batch aiCommandBatch
	first := testState()
	s, err := engine.PrepareBatchStateSnapshot(first)
	if err != nil {
		t.Fatal(err)
	}
	_ = batch.publicationEncoder(s)
	first.Revision++
	s, err = engine.PrepareBatchStateSnapshot(first)
	if err != nil {
		t.Fatal(err)
	}
	encode := batch.publicationEncoder(s)
	if batch.publication != nil {
		t.Fatal("published speculative frontier")
	}
	world, err := encode()
	if err != nil {
		t.Fatal(err)
	}
	first.Players[0].ID = "factory mutation"
	got, err := batch.publication.Frontier().ReadOwned()
	if err != nil || got.Revision != first.Revision || got.Players[0].ID == "factory mutation" {
		t.Fatal("wrong final state", err)
	}
	raw, err := batch.publication.Frontier().CanonicalJSON()
	if err != nil || !bytes.Equal(raw, world.Bytes()) {
		t.Fatal("wrong publication bytes", err)
	}
}
