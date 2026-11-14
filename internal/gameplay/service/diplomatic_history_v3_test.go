package service

import (
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func TestDiplomaticV3ClosedActorAdmissionDoesNotLoosenV2(t *testing.T) {
	f := engine.AIDiplomaticObservation{PlayerID: "own", Turn: 1, Kind: "native-protocol", FromPlayerID: "own", ToPlayerID: "peer", ProposalID: "dip:1:2:1", Term: "peace", CreatedTurn: 1, Native: &engine.AIDiplomaticProtocolObservation{Version: rules.OriginalDiplomaticCommandsVersion, Negotiation: &engine.NativeNegotiationEvidence{ActorPlayerID: "own", Generation: 1, Stage: "awaiting-receiver", First: engine.DiplomaticTerm{Kind: "peace"}, Enacted: []engine.DiplomaticTerm{}, Pacts: []engine.DiplomaticPact{}, ResearchStops: []engine.ResearchStopAgreement{}}}}
	raw, _ := json.Marshal(f)
	var object map[string]json.RawMessage
	_ = json.Unmarshal(raw, &object)
	delete(object, "ordinal")
	raw, _ = json.Marshal(object)
	if _, err := admitActorDiplomaticFactV3(raw, "own", 0, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := admitActorDiplomaticFactV2(raw, "own", 0, 1); err == nil {
		t.Fatal("native facts widened closed V2")
	}
	if _, err := admitActorDiplomaticFactV3(raw, "peer", 0, 1); err == nil {
		t.Fatal("foreign owner provenance crossed boundary")
	}
	var native map[string]json.RawMessage
	_ = json.Unmarshal(object["native"], &native)
	var negotiation map[string]json.RawMessage
	_ = json.Unmarshal(native["negotiation"], &negotiation)
	delete(negotiation, "enacted")
	native["negotiation"], _ = json.Marshal(negotiation)
	object["native"], _ = json.Marshal(native)
	bad, _ := json.Marshal(object)
	if _, err := admitActorDiplomaticFactV3(bad, "own", 0, 1); err == nil {
		t.Fatal("missing actual effect list became known empty")
	}
}

func TestDiplomaticV3NuclearLaunchAdmissionIsOwnOnlyAndClosed(t *testing.T) {
	f := engine.AIDiplomaticObservation{PlayerID: "own", Turn: 1, Kind: "native-protocol", FromPlayerID: "own", ToPlayerID: "peer", Native: &engine.AIDiplomaticProtocolObservation{Version: rules.OriginalDiplomaticCommandsVersion, NuclearLaunch: &engine.NativeDiplomaticNuclearLaunchEvidence{Kind: "nuke-city", UnitID: "weapon", CityID: "city"}}}
	raw, _ := json.Marshal(f)
	var object map[string]json.RawMessage
	_ = json.Unmarshal(raw, &object)
	delete(object, "ordinal")
	raw, _ = json.Marshal(object)
	if _, err := admitActorDiplomaticFactV3(raw, "own", 0, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := admitActorDiplomaticFactV3(raw, "peer", 0, 1); err == nil {
		t.Fatal("receiver got sender private history")
	}
	if _, err := admitActorDiplomaticFactV2(raw, "own", 0, 1); err == nil {
		t.Fatal("V2 acquired new nuclear history")
	}
	f.Native.NuclearLaunch.Kind = "queued"
	raw, _ = json.Marshal(f)
	_ = json.Unmarshal(raw, &object)
	delete(object, "ordinal")
	raw, _ = json.Marshal(object)
	if _, err := admitActorDiplomaticFactV3(raw, "own", 0, 1); err == nil {
		t.Fatal("queued intent became actual launch")
	}
}
