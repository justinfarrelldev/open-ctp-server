package ai

import (
	"context"
	"fmt"
	"reflect"
)

type diplomaticAttributeRecord struct {
	Identity     ControllerIdentity       `json:"identity"`
	Turn         int                      `json:"turn"`
	Revision     int64                    `json:"revision"`
	Sequence     int64                    `json:"sequence"`
	Version      string                   `json:"version"`
	WorkSequence uint64                   `json:"work_sequence"`
	WorkHash     string                   `json:"work_hash"`
	Quote        DiplomaticIncursionQuote `json:"quote"`
}

func attributeRecord(b *DiplomaticAttributesBoundary) *diplomaticAttributeRecord {
	if b == nil {
		return nil
	}
	return &diplomaticAttributeRecord{Identity: b.identity, Turn: b.turn, Revision: b.revision, Sequence: b.sequence, Version: b.version, WorkSequence: b.workSequence, WorkHash: b.workHash, Quote: b.quote}
}
func (r *diplomaticAttributeRecord) boundary() *DiplomaticAttributesBoundary {
	if r == nil {
		return nil
	}
	return &DiplomaticAttributesBoundary{identity: r.Identity, turn: r.Turn, revision: r.Revision, sequence: r.Sequence, version: r.Version, workSequence: r.WorkSequence, workHash: r.WorkHash, quote: r.Quote}
}
func validateFreshDiplomaticAttributeQuote(ctx context.Context, in ControllerInput, s PersistentDiplomaticState, r diplomaticAttributeRecord) error {
	quote, err := observeDiplomaticIncursions(ctx, in, s.Peers)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(quote, r.Quote) {
		return fmt.Errorf("raw attributes delta substituted current observer evidence")
	}
	return nil
}
