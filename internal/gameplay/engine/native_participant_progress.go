package engine

import (
	"encoding/json"
	"fmt"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const (
	NativeParticipantPhaseGovernment  NativeParticipantPhase = "government"
	NativeParticipantPhasePublicWorks NativeParticipantPhase = "public-works"
	NativeParticipantPhaseScience     NativeParticipantPhase = "science"
	NativeParticipantPhaseResearch    NativeParticipantPhase = "research"
	NativeParticipantPhaseMap         NativeParticipantPhase = "map-analysis"
)

// These are the audited inline country callbacks BEFORE MapAnalysis::BeginTurn.
// No later phase can be completed by this admission path.
var nativeCountryPhases = [...]NativeParticipantPhase{NativeParticipantPhaseBegin, NativeParticipantPhaseGovernment, NativeParticipantPhasePublicWorks, NativeParticipantPhaseScience, NativeParticipantPhaseResearch, NativeParticipantPhaseMap}

// Pending is accepted intent, NOT an executed body. Absence from a later queue
// cannot consume it: continuation requires actual authenticated body history.
type NativeParticipantPending struct {
	Phase          NativeParticipantPhase `json:"phase"`
	CommandID      string                 `json:"command_id"`
	IdempotencyKey string                 `json:"idempotency_key"`
	CommandType    string                 `json:"command_type"`
	Payload        json.RawMessage        `json:"payload"`
	Turn           int                    `json:"turn"`
	Revision       int64                  `json:"revision"`
	Sequence       int64                  `json:"sequence"`
	WorkSequence   uint64                 `json:"work_sequence"`
}

func (p *NativeParticipantPending) UnmarshalJSON(raw []byte) error {
	type plain NativeParticipantPending
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeParticipantPending(next)
	return nil
}

type NativeParticipantProgressRequest struct {
	SourceCallback *NativeSourceCallbackReference
	Command        Command
	Cursor         NativeParticipantCursor
	OldWork        *AIPlayerWork
	ProposedWork   *AIPlayerWork
	GameID         int64
	RulesHash      string
	CatalogHash    string
	Turn           int
	Revision       int64
	Sequence       int64
	origin         *nativeParticipantProgressOrigin
}
type nativeParticipantProgressOrigin struct {
	purpose nativeParticipantProgressPurpose
	scope   NativeParticipantProgressRequest
	state   State // SAME immutable locked old snapshot; never exposed to the chooser.
}

// A factory can still mutate borrowed history after constructing its result.
// Compare the untouched engine-owned tuple against the live world on return.
func (o *nativeParticipantProgressOrigin) checkCallbackAfterFactory() error {
	ref := o.scope.SourceCallback
	if ref == nil {
		return nil
	} // Non-callback participant progress.
	return ValidateNativeSourceCallbackReference(o.state, *ref, ref.Callback, o.scope.Cursor.PlayerID)
}

// Private admission fields prevent a caller-supplied cursor/strategy/hash from
// being used as an update. The same locked-state trusted factory must recompute
// source semantics; this builder alone proves only scope and phase structure.
type NativeParticipantProgressAdmission struct {
	analysis             *NativeParticipantMapAnalysis
	sourceOffer          *NativeSourceProposalTask
	disposition          NativeParticipantPolicyDisposition
	proposal             *Command
	origin               *nativeParticipantProgressOrigin
	completed            []NativeParticipantPhase
	bodyPhase            NativeParticipantPhase
	callbackBody         bool
	lockedIntent         bool
	batchTask            *NativeSourceMatchingTask
	batchFrom            string
	matchedSupport       bool
	coastalMission       *NativeSourceCoastalMission
	strategicOpportunity *NativeStrategicOpportunity
	bombardOffer         *nativeSourceBombardOffer
	refuelOffer          *nativeSourceRefuelOffer // exact distinct final opportunity, never a matched goal
}

func nativeCountryPhaseIndex(phase NativeParticipantPhase) int {
	for i, p := range nativeCountryPhases {
		if p == phase {
			return i
		}
	}
	return -1
}
func nativeCountryCommand(phase NativeParticipantPhase) string {
	switch phase {
	case NativeParticipantPhaseGovernment:
		return CommandSetGovernment
	case NativeParticipantPhasePublicWorks:
		return CommandSetPublicWorksRate
	case NativeParticipantPhaseScience:
		return CommandSetScienceRate
	case NativeParticipantPhaseResearch:
		return CommandSetResearch
	}
	return ""
}
func cloneNativeProgressWork(work *AIPlayerWork) *AIPlayerWork {
	if work == nil {
		return nil
	}
	next := *work
	next.Data = append([]byte(nil), work.Data...)
	return &next
}
func cloneNativeProgressCommand(command Command) Command {
	command.Payload = append(json.RawMessage(nil), command.Payload...)
	if command.NativeDiplomaticIntent != nil {
		ref := *command.NativeDiplomaticIntent
		command.NativeDiplomaticIntent = &ref
	}
	if command.AI != nil {
		next := *command.AI
		next.Next = *cloneNativeProgressWork(&command.AI.Next)
		command.AI = &next
	}
	return command
}
func cloneNativeProgressRequest(request NativeParticipantProgressRequest) NativeParticipantProgressRequest {
	if request.SourceCallback != nil {
		ref := *request.SourceCallback
		request.SourceCallback = &ref
	}
	request.Command = cloneNativeProgressCommand(request.Command)
	request.Cursor = *cloneNativeParticipantCursor(&request.Cursor)
	request.OldWork = cloneNativeProgressWork(request.OldWork)
	request.ProposedWork = cloneNativeProgressWork(request.ProposedWork)
	return request
}

func NewNativeParticipantProgressAdmission(request NativeParticipantProgressRequest, completed []NativeParticipantPhase) (*NativeParticipantProgressAdmission, error) {
	if request.origin == nil {
		return nil, fmt.Errorf("native progress requires actual locked engine request")
	}
	origin := request.origin
	request.origin = nil
	if !reflect.DeepEqual(request, origin.scope) {
		return nil, fmt.Errorf("native source factory changed actual old command/cursor/work/frontier")
	}
	if request.Cursor.Pending != nil || request.Cursor.Turn != request.Turn || request.Command.AI == nil || request.ProposedWork == nil || request.ProposedWork.PlayerID != request.Cursor.PlayerID || request.Command.ActorPlayerID != request.Cursor.PlayerID || len(completed) > len(nativeCountryPhases)-1 {
		return nil, fmt.Errorf("native source country request unavailable or pending")
	}
	index := nativeCountryPhaseIndex(request.Cursor.Phase)
	if index < 0 {
		return nil, fmt.Errorf("unsupported native source country phase")
	}
	for _, phase := range completed {
		if index >= len(nativeCountryPhases)-1 || phase != nativeCountryPhases[index] {
			return nil, fmt.Errorf("native source callback gap/reorder")
		}
		index++
	}
	phase := nativeCountryPhases[index]
	if request.SourceCallback != nil {
		required := map[NativeParticipantPhase]NativeSourceCallbackKind{NativeParticipantPhaseGovernment: NativeSourceCallbackGovernment, NativeParticipantPhasePublicWorks: NativeSourceCallbackPublicWorks, NativeParticipantPhaseScience: NativeSourceCallbackScience, NativeParticipantPhaseResearch: NativeSourceCallbackResearch}[phase]
		if request.SourceCallback.Callback != required {
			return nil, ErrNativeSourceFrameUnavailable
		}
	}
	if nativeCountryCommand(phase) == "" || request.Command.Type != nativeCountryCommand(phase) {
		return nil, fmt.Errorf("native source progress is not attached to its real country body")
	}
	return &NativeParticipantProgressAdmission{origin: origin, completed: append([]NativeParticipantPhase(nil), completed...), bodyPhase: phase}, nil
}

// nativeCountryCallbackForCommand classifies only the four inline country bodies.
// It does not establish that a callback was entered by the actual source graph.
func nativeCountryCallbackForCommand(command string) (NativeSourceCallbackKind, bool) {
	switch command {
	case CommandSetGovernment:
		return NativeSourceCallbackGovernment, true
	case CommandSetPublicWorksRate:
		return NativeSourceCallbackPublicWorks, true
	case CommandSetScienceRate:
		return NativeSourceCallbackScience, true
	case CommandSetResearch:
		return NativeSourceCallbackResearch, true
	default:
		return "", false
	}
}

func prepareNativeParticipantProgress(state State, command Command, runtime *rules.RuntimeRules, sources Sources) (*NativeParticipantProgressAdmission, error) {
	if runtime == nil || runtime.NativeController == nil || runtime.NativeController.Version != rules.NativeParticipantLifecycleVersion {
		return nil, nil
	}
	var callback *NativeSourceCallbackReference
	if runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion && command.Type != CommandNoop {
		if state.NativeSourceTurn == nil || state.NativeSourceTurn.Events == nil {
			return nil, ErrNativeSourceFrameUnavailable
		}
		frontier := state.NativeSourceTurn.Events
		if command.AI == nil {
			if frontier.Current != nil || len(frontier.Queue) != 0 {
				return nil, ErrNativeSourceTurnCallbacksUnavailable
			}
		} else {
			if frontier.Current == nil {
				return nil, ErrNativeSourceFrameUnavailable
			}
			ref, err := CurrentNativeSourceCallbackReference(state, command.ActorPlayerID, frontier.Current.Callback)
			if err != nil {
				return nil, err
			}
			callback = &ref
		}
	}
	player, known := playerByIDValue(state, command.ActorPlayerID)
	if !known || player.Controller != ControllerAI {
		return nil, nil
	}
	// Existing game-start emits an ordinary initial event before policy execution.
	// Noop never admits source progress or private work, at any frontier.
	if command.Type == CommandNoop && command.AI == nil {
		return nil, nil
	}
	if command.AI == nil || sources.PrepareNativeParticipantProgress == nil {
		return nil, fmt.Errorf("native source AI requires original work CAS and locked source factory")
	}
	cursor, err := nativeParticipantCursorFor(state, command.ActorPlayerID, runtime)
	if err != nil || cursor == nil {
		return nil, fmt.Errorf("native actual source cursor unavailable: %v", err)
	}
	old, exists := findAIPlayerWork(state.AIControl, command.ActorPlayerID)
	request := NativeParticipantProgressRequest{SourceCallback: callback, Command: command, Cursor: *cursor, ProposedWork: &command.AI.Next, GameID: state.AIControl.GameID, RulesHash: state.Rules.ContentHash, CatalogHash: state.AIControl.CatalogHash, Turn: state.Phase.Turn, Revision: state.Revision, Sequence: state.EventSequence}
	if exists {
		request.OldWork = &old
	}
	request = cloneNativeProgressRequest(request)
	origin := &nativeParticipantProgressOrigin{scope: cloneNativeProgressRequest(request), state: state}
	request.origin = origin
	sources.disableTileSharing()
	admitted, err := sources.PrepareNativeParticipantProgress(state, request)
	if err != nil {
		return nil, err
	}
	if admitted == nil || admitted.origin != origin {
		return nil, fmt.Errorf("native source admission does not belong to actual old request")
	}
	if err := origin.checkCallbackAfterFactory(); err != nil {
		return nil, err
	}
	return admitted, nil
}
func applyNativeParticipantPureProgress(state *State, admitted *NativeParticipantProgressAdmission) error {
	if admitted == nil {
		return nil
	}
	scope := admitted.origin.scope
	if admitted.callbackBody {
		if admitted.lockedIntent {
			admitted.lockedIntent = false
			// Dispatcher return is synchronous: its actual callback was
			// just admitted and did not leave the engine. Keep the live
			// command/work CAS before the first ordinary mutation.
			if err := validateNativeParticipantCallbackWork(*state, scope); err != nil {
				return err
			}
			if err := admitted.verifyIntentCallback(*state); err != nil {
				return err
			}
		} else if err := validateNativeParticipantCallbackScope(*state, scope); err != nil {
			return err
		}
	}
	player, known := playerByIDValue(*state, scope.Cursor.PlayerID)
	if !known {
		return fmt.Errorf("native source actor disappeared")
	}
	nation := nationForID(state, player.NationID)
	if nation == nil || !reflect.DeepEqual(nation.NativeParticipant, &scope.Cursor) {
		return fmt.Errorf("native source authority changed before mutation")
	}
	next := cloneNativeParticipantCursor(nation.NativeParticipant)
	for _, phase := range admitted.completed {
		index := nativeCountryPhaseIndex(phase)
		if next.Phase != phase || index < 0 || index >= len(nativeCountryPhases)-1 {
			return fmt.Errorf("native pure callback order changed")
		}
		next.Phase = nativeCountryPhases[index+1]
	}
	nation.NativeParticipant = next
	return nil
}
func finishNativeParticipantBody(state *State, admitted *NativeParticipantProgressAdmission, eventType string, sources Sources) error {
	if admitted == nil {
		return nil
	}
	scope := admitted.origin.scope
	player, known := playerByIDValue(*state, scope.Cursor.PlayerID)
	if !known {
		return fmt.Errorf("native source body actor disappeared")
	}
	nation := nationForID(state, player.NationID)
	if nation == nil || nation.NativeParticipant == nil || nation.NativeParticipant.Phase != admitted.bodyPhase {
		return fmt.Errorf("native source body lost actual phase")
	}
	if admitted.callbackBody {
		if scope.SourceCallback != nil {
			switch scope.SourceCallback.Callback {
			case NativeSourceCallbackNewProposal:
				return finishNativeSourceProposalBody(state, admitted, eventType, sources)
			case NativeSourceCallbackRejectProposal:
				return finishNativeSourceRejectionBody(state, admitted, eventType, sources)
			}
		}
		if scope.SourceCallback != nil && scope.SourceCallback.Callback == NativeSourceCallbackMatchResources {
			if admitted.batchTask != nil {
				rt, err := runtimeRulesForState(*state)
				if err != nil {
					return err
				}
				return finishNativeSourceBatchMove(state, admitted, eventType, rt)
			}
			if admitted.strategicOpportunity != nil {
				return finishStrategicOpportunity(state, admitted, eventType, sources)
			}
			if admitted.bombardOffer != nil {
				runtime, err := runtimeRulesForState(*state)
				if err != nil {
					return err
				}
				return finishNativeSourceBombardBody(*state, admitted, eventType, runtime)
			}
			if scope.Command.Type == CommandMoveUnit && eventType == EventUnitMoved {
				if admitted.refuelOffer != nil {
					runtime, err := runtimeRulesForState(*state)
					if err != nil {
						return err
					}
					return finishNativeSourceRefuelMoveBody(*state, admitted, runtime)
				}
				return finishNativeSourceMatchedMoveBody(*state, admitted)
			}
			if eventType == eventNativeFoundingTaskQueued && scope.Command.Type == CommandFoundCity && nativeSourceQueuedFounding(*state, scope.Command) {
				return nil
			}
			return finishNativeSourceMatchedFoundingBody(*state, admitted, eventType)
		}
		if scope.SourceCallback != nil && scope.SourceCallback.Callback == NativeSourceCallbackPlayerEnd {
			return finishNativeSourceEndBody(*state, admitted, eventType)
		}
		if eventType == "command.queued" {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		if scope.SourceCallback != nil && (scope.SourceCallback.Callback == NativeSourceCallbackBeginSliders || scope.SourceCallback.Callback == NativeSourceCallbackSliderSearch) {
			if admitted.disposition != NativeParticipantPolicyProposeBody || scope.Command.Type != CommandSetSocialPolicy || eventType != EventSocialPolicyChanged {
				return ErrNativeSourceTurnCallbacksUnavailable
			}
			return advanceNativeSourceSliders(state, scope.Cursor.PlayerID, scope.SourceCallback.Callback)
		}
		if scope.SourceCallback != nil && scope.SourceCallback.Callback == NativeSourceCallbackBeginReadiness {
			if admitted.disposition != NativeParticipantPolicyProposeBody || scope.Command.Type != CommandSetReadiness || eventType != EventReadinessChanged {
				return ErrNativeSourceTurnCallbacksUnavailable
			}
			return advanceNativeSourceReadiness(state, scope.Cursor.PlayerID)
		}
		if admitted.disposition == NativeParticipantPolicyProposeBody && nativeCountryCommand(admitted.bodyPhase) != "" {
			return advanceNativeSourceCountry(state, admitted)
		}
		return resumeNativeParticipantCallback(state, admitted)
	}
	next := cloneNativeParticipantCursor(nation.NativeParticipant)
	if eventType == "command.queued" {
		next.Pending = &NativeParticipantPending{Phase: admitted.bodyPhase, CommandID: scope.Command.ID, IdempotencyKey: scope.Command.IdempotencyKey, CommandType: scope.Command.Type, Payload: append(json.RawMessage(nil), scope.Command.Payload...), Turn: scope.Turn, Revision: scope.Revision + 1, Sequence: scope.Sequence + 1, WorkSequence: scope.ProposedWork.Sequence}
	} else {
		// Only the four typed immediate country commands are admitted here. This
		// callback must not be generalized to goal/attempt success from event labels.
		index := nativeCountryPhaseIndex(admitted.bodyPhase)
		if index < 1 || index >= len(nativeCountryPhases)-1 || eventType == "turn.resolved" {
			return fmt.Errorf("native source country body outcome unavailable")
		}
		next.Phase = nativeCountryPhases[index+1]
	}
	nation.NativeParticipant = next
	return nil
}
func validateNativeCountryCursor(state State, cursor *NativeParticipantCursor, catalog nativeValidationCatalog) error {
	index := nativeCountryPhaseIndex(cursor.Phase)
	if index < 0 {
		return fmt.Errorf("native participant has no admitted source begin progression")
	}
	if err := validateNativeSourceCountryInvocation(state, cursor); err != nil {
		return err
	}
	if cursor.RetainedStrategySelection != nil {
		row := nativeDiplomaticParticipantFor(&state, cursor.PlayerID)
		if row == nil || cursor.SourceRound == nil {
			return ErrNativeSourceFrameUnavailable
		}
		saved := cursor.RetainedStrategySelection
		if err := validateNativeSourcePolicyScheduleReference(state, *row, cursor, saved.Reset, NativeSourceCallbackNextStrategic); err != nil {
			return err
		}
		proof := *row
		proof.PolicyCandidates = &NativeDiplomaticPolicyCandidates{LastStrategicReset: &saved.Reset, LastStrategicSelection: &saved.Selection, Strategic: saved.Candidates}
		if err := validateNativeStrategicSelectionWithCatalog(state, proof, catalog, cursor); err != nil {
			return err
		}
	} else if !reflect.DeepEqual(cursor.CurrentStrategy, cursor.Genesis.InitialStrategy) {
		row := nativeDiplomaticParticipantFor(&state, cursor.PlayerID)
		if row == nil || row.PolicyCandidates == nil || row.PolicyCandidates.LastStrategicSelection == nil || cursor.SourceRound == nil {
			return fmt.Errorf("native retained strategy lacks actual source selection")
		}
		if err := validateNativeStrategicSelectionWithCatalog(state, *row, catalog, cursor); err != nil {
			return err
		}
	}
	if p := cursor.Pending; p != nil {
		if p.Phase != cursor.Phase || nativeCountryCommand(p.Phase) == "" || p.CommandType != nativeCountryCommand(p.Phase) || p.CommandID == "" || p.Turn != cursor.Turn || p.Revision <= cursor.Genesis.Revision || p.Revision > state.Revision || p.Sequence <= cursor.Genesis.Sequence || p.Sequence > state.EventSequence || p.WorkSequence == 0 || !json.Valid(p.Payload) {
			return fmt.Errorf("invalid native pending country body")
		}
	}
	return nil
}
