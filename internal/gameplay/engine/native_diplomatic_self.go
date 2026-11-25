package engine

import (
	"context"
	"fmt"
	"math"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const nativeDiplomaticSelfVersion = "ctp2-source-diplomatic-self-v1"

// Source InitForeigner initializes the self slot too. Keep it OUT of the
// foreign negotiation cohort; self contact does not authorize a self proposal.
// Absent old history is unknown and cannot be reconstructed on read.
type NativeDiplomaticSelf struct {
	Version       string                         `json:"version"`
	Core          diplomacy.ParticipantCore      `json:"core"`
	Callback      *NativeSourceCallbackReference `json:"callback,omitempty"`
	LastInfluence *NativeSourceCallbackReference `json:"last_influence,omitempty"`
}

func (p *NativeDiplomaticSelf) UnmarshalJSON(raw []byte) error {
	type plain NativeDiplomaticSelf
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeDiplomaticSelf(next)
	return nil
}
func newNativeDiplomaticSelf(actor string) (*NativeDiplomaticSelf, error) {
	core, err := diplomacy.NewParticipantCore([]string{actor})
	if err != nil {
		return nil, err
	}
	return &NativeDiplomaticSelf{Version: nativeDiplomaticSelfVersion, Core: core}, nil
}
func cloneNativeDiplomaticSelf(p *NativeDiplomaticSelf) *NativeDiplomaticSelf {
	if p == nil {
		return nil
	}
	out := *p
	out.Core = diplomacy.CloneParticipantCore(p.Core)
	out.Callback = copyMapValue(p.Callback)
	out.LastInfluence = copyMapValue(p.LastInfluence)
	return &out
}
func validateNativeDiplomaticSelf(s State, row NativeDiplomaticParticipant, admitted ...*rules.RuntimeRules) error {
	p := row.Self
	if p == nil {
		return nil
	}
	runtime, err := nativeValidationRuntime(s, admitted)
	if err != nil {
		return err
	}
	cursor, err := nativeParticipantCursorFor(s, row.PlayerID, runtime)
	if err != nil {
		return err
	}
	if runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || cursor == nil || cursor.SourceRound == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if p.Version != nativeDiplomaticSelfVersion || len(p.Core.Peers) != 1 || p.Core.Peers[0].PlayerID != row.PlayerID {
		return fmt.Errorf("invalid source self slot")
	}
	if p.LastInfluence != nil {
		if err := validateNativeSourceWonderInfluenceReference(s, row, p.LastInfluence, true, runtime); err != nil {
			return err
		}
	}
	if p.Callback == nil {
		model := row
		model.Core = p.Core
		model.LastWonderInfluence = p.LastInfluence
		return validateNativeDiplomaticUnbegunCore(model)
	}
	if err := validateNativeSourceWonderInfluenceReference(s, row, p.Callback, true, runtime); err != nil {
		return err
	}
	if p.Core.Phase != string(NativeSourceCallbackDiplomatRegard) {
		return fmt.Errorf("self cache has no regard writer")
	}
	round := p.Callback.PlayerRound
	if p.LastInfluence != nil && p.LastInfluence.PlayerRound > round {
		round = p.LastInfluence.PlayerRound
	}
	return diplomacy.ValidateParticipantCore(context.Background(), p.Core, int64(round))
}
func recomputeNativeDiplomaticSelf(ctx context.Context, s State, row *NativeDiplomaticParticipant, ref NativeSourceCallbackReference, program *rules.OriginalAIProgram) error {
	own, known := playerByIDValue(s, row.PlayerID)
	if !known || own.NativeIndex == nil || row.Self == nil {
		return ErrNativeDiplomaticParticipantUnavailable
	}
	// Source loop starts at1; the source0 self constructor remains unchanged.
	if *own.NativeIndex == 0 {
		return nil
	}
	self := cloneNativeDiplomaticSelf(row.Self)
	if self.Callback != nil && reflect.DeepEqual(*self.Callback, ref) {
		return fmt.Errorf("source self regard already recomputed")
	}
	if self.Core.CacheGeneration == math.MaxUint64 {
		return fmt.Errorf("source self cache generation exhausted")
	}
	peer := self.Core.Peers[0]
	policy, err := program.Diplomacy(peer.PolicyID)
	if err != nil {
		return err
	}
	decays, err := diplomacy.OriginalDiplomaticRegardDecays(policy)
	if err != nil {
		return err
	}
	// Ordinary protocol rejects self agreements. The source no-peace base is
	// derived by the SAME treaty rule as foreign peers, not guessed zero/500.
	active := func(kind string) bool { return NativeDiplomaticPactActive(s, row.PlayerID, row.PlayerID, kind) }
	base := diplomacy.BaseDiplomaticRegard(diplomacy.DiplomaticTreaties{Alliance: active("alliance"), MilitaryPact: active("military-pact"), ResearchPact: active("research-pact"), TradePact: active("trade"), Peace: active("peace")})
	self.Core, err = diplomacy.RecomputeParticipantRegard(ctx, self.Core, row.PlayerID, diplomacy.DiplomaticRegardRecompute{Round: int64(ref.PlayerRound), Decay: true, Base: base, Decays: decays})
	if err != nil {
		return err
	}
	self.Core.CacheGeneration++
	self.Core.Phase = string(ref.Callback)
	self.Callback = copyMapValue(&ref)
	row.Self = self
	return nil
}
