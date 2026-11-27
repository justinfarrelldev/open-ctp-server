package engine

import (
	"testing"
)

func TestLockedNativeIntentOfferIsSingleUse(t *testing.T) {
	scope := NativeParticipantProgressRequest{GameID: 9, OldWork: &AIPlayerWork{Data: []byte("old")}, SourceCallback: &NativeSourceCallbackReference{Actor: "actor", Callback: NativeSourceCallbackBeginSliders}}
	cmd := Command{ID: "command", Payload: []byte("{}"), AI: &AIWorkTransition{Next: AIPlayerWork{Data: []byte("next")}}}
	newOffer := func() *lockedNativeIntentOffer {
		return &lockedNativeIntentOffer{scope: cloneNativeProgressRequest(scope), command: cloneNativeProgressCommand(cmd)}
	}
	p := &NativeCommandPrefix{intentOffer: newOffer(), resumed: true}
	copy := *p
	request := cloneNativeProgressRequest(scope)
	request.Command = cloneNativeProgressCommand(cmd)
	request.Command.AI.Next.Data[0] = 'X'
	if body := p.consumeIntentOffer(request, nativeParticipantExecute); body != nil || p.intentOffer != nil {
		t.Fatal("mismatched work did not consume offer")
	}
	request.Command = cmd
	if body := p.consumeIntentOffer(request, nativeParticipantExecute); body != nil {
		t.Fatal("rejected offer replayed")
	}
	if body := copy.consumeIntentOffer(request, nativeParticipantExecute); body != nil {
		t.Fatal("copy of rejected offer replayed")
	}
	p.intentOffer = newOffer()
	if body := p.consumeIntentOffer(request, nativeParticipantReadPlan); body != nil {
		t.Fatal("read-plan consumed execution body")
	}
	p.intentOffer = newOffer()
	if body := p.consumeIntentOffer(request, nativeParticipantExecute); body == nil || body.CommandID != cmd.ID || p.intentOffer != nil {
		t.Fatal("exact offer not consumed")
	}
}

func TestLockedIntentChooserInputDoesNotAliasEngineWork(t *testing.T) {
	scope := NativeParticipantProgressRequest{OldWork: &AIPlayerWork{Data: []byte("old")}, SourceCallback: &NativeSourceCallbackReference{Actor: "actor"}}
	frozen := cloneNativeProgressRequest(scope)
	in := lockedDecisionInputHeader(frozen, "v1")
	intent, handled, err := LockedNativeIntentChooser(func(in LockedNativeDecisionInput) (LockedNativeIntent, bool, error) {
		in.OldWork.Data[0] = 'X'
		in.Callback.Actor = "changed"
		return LockedNativeIntent{Disposition: NativeParticipantPolicyKnownNone}, true, nil
	})(in)
	if !handled || err != nil || intent.Disposition != NativeParticipantPolicyKnownNone || string(frozen.OldWork.Data) != "old" || frozen.SourceCallback.Actor != "actor" {
		t.Fatal("chooser input retained authority aliases")
	}
}

func TestLockedNativeIntentRejectsForeignBodyKind(t *testing.T) {
	ref := NativeSourceCallbackReference{Callback: NativeSourceCallbackGovernment, Actor: "actor"}
	scope := &nativeParticipantProgressOrigin{scope: NativeParticipantProgressRequest{SourceCallback: &ref}}
	a, handled, err := bindLockedNativeIntent(scope, nativeSourceCallbackScope{ref: ref}, LockedNativeIntent{Disposition: NativeParticipantPolicyProposeBody, Body: &NativeParticipantPolicyBody{Type: CommandSetScienceRate}})
	if a != nil || !handled || err == nil {
		t.Fatalf("foreign body %v, handled=%v, err=%v", a, handled, err)
	}
}

func TestLockedIntentBodyKindRequiresNeutralCountryCallback(t *testing.T) {
	for _, tc := range []struct {
		actor    string
		callback NativeSourceCallbackKind
		kind     string
		event    NativeSourceEventKind
		allowed  bool
	}{
		{"barbarian", NativeSourceCallbackBeginReadiness, CommandSetReadiness, NativeSourceEventBeginTurn, false},
		{"barbarian", NativeSourceCallbackPublicWorks, CommandSetPublicWorksRate, NativeSourceEventBeginTurn, true},
		{"barbarian", NativeSourceCallbackScience, CommandSetPublicWorksRate, NativeSourceEventBeginTurn, false},
		{"barbarian", NativeSourceCallbackScience, CommandSetScienceRate, NativeSourceEventEndTurn, false},
		{"country", NativeSourceCallbackScience, CommandSetScienceRate, NativeSourceEventBeginTurn, false},
	} {
		ref := NativeSourceCallbackReference{Actor: tc.actor, Callback: tc.callback, EventKind: tc.event}
		if got := lockedIntentBodyKind(State{}, ref, tc.kind); got != tc.allowed {
			t.Fatalf("%s %s %s: allowed=%t", tc.actor, tc.callback, tc.kind, got)
		}
	}
}
