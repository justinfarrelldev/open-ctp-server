package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/stateparts"

// PublishedBatchSnapshot pairs a private normalized graph with the exact world
// encoded for Flush. It retains neither deferred encoders nor tile scratch.
// A database publication check, not this value, admits cross-transaction reuse.
type PublishedBatchSnapshot struct {
	state State
	world stateparts.World
}

func (s *BatchStateSnapshot) PublicationWorld() (*stateparts.World, *PublishedBatchSnapshot, error) {
	world, err := s.StorageWorld()
	if err != nil {
		return nil, nil, err
	}
	// Only the final producer may mint a typed publication, never a reader
	// of an arbitrary (even decodable) document.
	if s.fields == nil {
		return world, nil, nil
	}
	// Repair can collapse two distinct identities into one. The encoder may
	// still store those bytes; only the cold decoder can admit them.
	if world.HasUTF8RepairEscape() {
		return world, nil, nil
	}
	return world, &PublishedBatchSnapshot{s.state, *world}, nil
}

func (p *PublishedBatchSnapshot) Frontier() *BatchStateSnapshot {
	if p == nil || p.world.Size() == 0 {
		return nil
	}
	return &BatchStateSnapshot{state: p.state, published: &p.world}
}
