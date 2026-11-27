package engine

import (
	"context"
	"reflect"
	"slices"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/service/actorbatch"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility/commandview"
)

// Only a fixed-point input can be recovered using the snapshot alone. Copies of
// a decision share materialization as well as consumption: a legacy raw reader
// must see the same private world as a later submission.
type lockedGatewayRoot struct{ owned *State }

func (d *LockedNativeDecision) materializeGatewayRoot() error {
	if d.gateway == nil {
		return nil
	}
	if d.gateway.owned == nil {
		state, err := d.frontier.ReadOwned()
		if err != nil {
			return err
		}
		d.gateway.owned = &state
	}
	d.root = *d.gateway.owned
	return nil
}

func (d *LockedNativeDecision) gatewayAvailable(owner actorbatch.Owner) bool {
	return owner.IsLocked() && d != nil && d.gateway != nil && d.gateway.owned == nil && !d.used.Load()
}

// CommandAdmissionRead names all pre-command fields used by the service's
// ordinary authority, evidence and receipt checks. Not an execution world.
type CommandAdmissionRead struct {
	Revision, EventSequence                  int64
	RulesHash                                string
	TerminalEnded                            bool
	Phase                                    PhaseState
	Stage                                    string
	Players                                  []Player
	HasAIControl                             bool
	GameID                                   int64
	CatalogHash, EvidenceVerificationVersion string
	Queue                                    []TurnPolicyCommand
}

// ReadCommandAdmission borrows the caller's own input. GatewayAdmission below
// instead returns a detached projection of its fixed-point private original.
func ReadCommandAdmission(s State) CommandAdmissionRead {
	r := CommandAdmissionRead{
		Revision: s.Revision, EventSequence: s.EventSequence, RulesHash: s.Rules.ContentHash,
		TerminalEnded: s.Terminal.Ended, Phase: s.Phase, Stage: s.Policy.Stage,
		Players: s.Players, Queue: s.Policy.Queue,
	}
	if c := s.AIControl; c != nil {
		r.HasAIControl = true
		r.GameID, r.CatalogHash, r.EvidenceVerificationVersion = c.GameID, c.CatalogHash, c.EvidenceVerificationVersion
	}
	return r
}
func (r CommandAdmissionRead) Player(id string) (Player, bool) {
	for _, p := range r.Players {
		if p.ID == id {
			return p, true
		}
	}
	return Player{}, false
}

func (d *LockedNativeDecision) GatewayAdmission(owner actorbatch.Owner) (CommandAdmissionRead, bool) {
	if !d.gatewayAvailable(owner) {
		return CommandAdmissionRead{}, false
	}
	out := ReadCommandAdmission(d.root)
	if out.Phase.ActivePlayerIndex < 0 || out.Phase.ActivePlayerIndex >= len(out.Phase.ActivePlayerOrder) || out.Phase.ActivePlayerOrder[out.Phase.ActivePlayerIndex] != d.actor {
		return CommandAdmissionRead{}, false
	}
	out.Phase.ActivePlayerOrder = slices.Clone(out.Phase.ActivePlayerOrder)
	out.Players = nil
	for _, p := range d.root.Players {
		out.Players = append(out.Players, Player{ID: p.ID, Lifecycle: p.Lifecycle, Controller: p.Controller})
	}
	out.Queue = nil
	for _, q := range d.root.Policy.Queue {
		out.Queue = append(out.Queue, TurnPolicyCommand{Kind: q.Kind, ActorID: q.ActorID, CommandID: q.CommandID, Payload: slices.Clone(q.Payload)})
	}
	return out, true
}

var copyGatewayFog, gatewayFogSupported = cursorCopyPlan(reflect.TypeFor[[]FogObservation]())

// The only code that receives the original is minted in visibility. It keeps
// the before-image behind its observer. In particular hidden fog rows must not
// pass through to the service, writer or retained factories without detaching.
func ProjectLockedCommandSight[R any](owner actorbatch.Owner, d *LockedNativeDecision, p commandview.Projector[State, R, FogObservation]) (R, []FogObservation, error) {
	var zero R
	if !d.gatewayAvailable(owner) || !gatewayFogSupported {
		return zero, nil, ErrNativeSourceFrameUnavailable
	}
	before, fog, ok, err := p.Project(d.root)
	if err != nil {
		return zero, nil, err
	}
	if !ok {
		return zero, nil, ErrNativeSourceFrameUnavailable
	}
	var owned []FogObservation
	copyGatewayFog(reflect.ValueOf(&owned).Elem(), reflect.ValueOf(fog))
	return before, owned, nil
}

// A verifier installed by callers of ApplyLocked remains unrestricted, even
// when its argument does not itself include State. Only the locked SQL adapter
// can install the gateway verifier, never a holder of a decision or a factory.
func WithGatewayEvidence(service actorbatch.Submission, s Sources, verify func(AIEvidenceRequest) error) Sources {
	if service.Valid() {
		s.gatewayEvidence = &lockedGatewayEvidence{verify}
	}
	return s
}

type lockedGatewayEvidence struct{ verify func(AIEvidenceRequest) error }

func (d *LockedNativeDecision) exactGatewayExecution(ctx context.Context, owner actorbatch.Owner, cmd Command, s Sources, verify func(AIEvidenceRequest) error) bool {
	if d.gateway == nil || d.gateway.owned != nil || ctx != context.Background() || !owner.IsLocked() {
		return false
	}
	return s.gatewayEvidence != nil && verify == nil && s.VerifyAIEvidence == nil && !s.hasNativePolicyFactory() && reflect.DeepEqual(d.prefix.expected, cmd)
}

func (d *LockedNativeDecision) IsGatewayBody(actor, kind string) bool {
	return d != nil && d.prefix != nil && actor == d.actor && kind == d.prefix.expected.Type
}
