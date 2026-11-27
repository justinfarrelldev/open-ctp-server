package engine

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const (
	tradeActor    = "source-owner"
	tradeReceiver = "destination-owner"
	tradeGood     = "TERRAIN_A"
)

func configureGovernorDiplomacyCatalog(t *testing.T, r *rules.RuntimeRules) {
	t.Helper()
	files := map[string][]byte{}
	for _, name := range rules.OriginalAIFilenames() {
		files[name] = []byte(`R {}`)
	}
	files["personalities.txt"] = []byte(`MALE { Discovery:Scientist } FEMALE { Discovery:Diplomatic }`)
	files["strategies.txt"] = []byte(`STRATEGY_BARBARIAN { SciencePercent 40 } STRATEGY_DIPLOMATIC_DEFAULT { SciencePercent 60 }`)
	files["diplomacy.txt"] = []byte(`DIPLOMACY_DEFAULT {} DIPLOMACY_MAKE_FRIEND {} DIPLOMACY_PROVOKE_WAR {}`)
	catalog, err := rules.CompileOriginalAI(rules.OriginalAIInput{Files: files})
	if err != nil {
		t.Fatal(err)
	}
	raw, hash, err := rules.CanonicalOriginalAI(catalog)
	if err != nil {
		t.Fatal(err)
	}
	r.NativeController.Catalog, r.NativeController.CatalogHash, r.NativePersonalities.CatalogHash = raw, hash, hash
}

func observedGovernorTradeFixture(t *testing.T) (State, *rules.RuntimeRules) {
	t.Helper()
	s, r := nativeSourceTradeCitiesFixture(t, func(r *rules.RuntimeRules) {
		r.NativeTradeRoutes.GovernorDistanceVersion = rules.NativeTradeGovernorDistanceVersion
		r.DiplomaticCommandsVersion = rules.OriginalDiplomaticCommandsVersion
		r.NativeDiplomaticParticipantVersion = rules.NativeDiplomaticParticipantVersion
		r.NativePlayerContactsVersion = rules.NativePlayerContactsVersion
		for i := range r.Units {
			if r.Units[i].ID == "UNIT_WARRIOR" {
				r.Units[i].OriginalClass = &rules.RuntimeUnitClass{Version: rules.OriginalUnitClassVersion, VisionStandard: true}
			}
		}
		configureGovernorDiplomacyCatalog(t, r)
	})
	actorBit, receiverBit := uint32(1<<1), uint32(1<<2)
	nationForID(&s, nationForPlayer(s, tradeActor)).NativeParticipant.ContactedPlayers = &receiverBit
	nationForID(&s, nationForPlayer(s, tradeReceiver)).NativeParticipant.ContactedPlayers = &actorBit
	ensureRelation(&s, tradeActor, tradeReceiver).Contact = true
	source, _ := cityByID(s, "source")
	source.NativeEconomy.Goods.Resources[0].Collecting = 1
	for n, id := range []string{"first-destination", "second-destination", "third-destination"} {
		city, _ := cityByID(s, id)
		// At the policy seam: first has temporary source visibility, second
		// only Ever/Radar, third sticky Direct but is beyond current sight.
		vision := &NativeUnitVision{Version: nativeUnitVisionVersion, Direct: receiverBit, Ever: actorBit | receiverBit}
		switch n {
		case 0:
			vision.Temporary = actorBit
		case 1:
			vision.Radar = actorBit
		case 2:
			vision.Direct |= actorBit
		}
		city.TypeID = "UNIT_WARRIOR" // Static standard-vision record in this small fixture catalog.
		city.NativeEconomy.Vision = vision
		// Make the pact's second truncation observable in this small map.
		city.NativeEconomy.GoodDistances.Distances[0].Cost = int32(25 + n*25)
	}
	s.Fog[len(s.Fog)-1].CityID, s.Fog[len(s.Fog)-1].CityOwnerID = "third-destination", tradeReceiver
	visible := MovementSight(s, tradeActor, true)
	if !visible["t1"] || !visible["t2"] || visible["t3"] {
		t.Fatal("unexpected current city sight in trade fixture", visible)
	}
	return s, r
}

func TestManageGoodsTradeRoutesUsesOnlyPresentlyObservedQuotes(t *testing.T) {
	ctx := context.Background()
	s, r := observedGovernorTradeFixture(t)
	price, err := SourceResourceTradeValue(s, "first-destination", tradeGood)
	if err != nil || price < 20 {
		t.Fatal("positive retained trade quote fixture", price, err)
	}
	// No foreign physical city array is necessary to price an authorized site.
	nationForID(&s, nationForPlayer(s, tradeReceiver)).NativeEconomy.CityOrder = nil
	// A missing price at a noncandidate cannot block, leak, or become zero.
	for _, id := range []string{"second-destination", "third-destination"} {
		city, _ := cityByID(s, id)
		city.NativeEconomy.GoodDistances = nil
	}
	in, known, err := prepareNativeGoodsTradePolicy(ctx, s, tradeActor, r)
	if err != nil || !known || len(in.Offers) != 1 || len(in.Offers[0].Destinations) != 1 {
		t.Fatal("expected exactly one source-visible and currently observed destination", in, known, err)
	}
	quote := in.Offers[0].Destinations[0]
	if quote.CityID != "first-destination" || quote.Price != int64(price) || quote.Cost != 1 {
		t.Fatal("wrong source tradeutil quote", quote)
	}
	city, _ := cityByID(s, "first-destination")
	city.NativeEconomy.GoodDistances = nil
	if in, known, err := prepareNativeGoodsTradePolicy(ctx, s, tradeActor, r); err != nil || !known || len(in.Offers) != 1 || len(in.Offers[0].Destinations) != 0 {
		t.Fatal("missing authorized quote must not be fabricated", known, err)
	}
	// Public relation Contact alone must not bypass the selected source contact getter.
	nationForID(&s, nationForPlayer(s, tradeActor)).NativeParticipant.ContactedPlayers = new(uint32)
	in, known, err = prepareNativeGoodsTradePolicy(ctx, s, tradeActor, r)
	if err != nil || !known || len(in.Offers) != 1 || len(in.Offers[0].Destinations) != 0 {
		t.Fatal("out-of-sight and uncontacted candidates must not block the authorized set", in, known, err)
	}
}

func TestManageGoodsTradeRoutesPricesOnlyTheLiveOwnExportOffSight(t *testing.T) {
	ctx := context.Background()
	s, r := observedGovernorTradeFixture(t)
	if err := createNativeResourceRouteContext(ctx, &s, tradeActor, CreateNativeTradeRoutePayload{SourceCityID: "source", DestinationCityID: "third-destination", GoodID: tradeGood}, r); err != nil {
		t.Fatal(err)
	}
	in, known, err := prepareNativeGoodsTradePolicy(ctx, s, tradeActor, r)
	if err != nil || !known || len(in.Offers) != 1 {
		t.Fatal("own current export is a source-approved selling quote", in, known, err)
	}
	current := in.Offers[0].Current
	dests := in.Offers[0].Destinations
	if current == nil || current.DestinationCityID != "third-destination" || current.RouteID != s.TradeRoutes[0].ID || current.Price != int64(s.TradeRoutes[0].Gold) || len(dests) != 1 || dests[0].CityID != "first-destination" {
		t.Fatal("own route authority must not authorize new offers at off-sight cities", current, dests)
	}
}

func TestManageGoodsTradeRoutesUsesReceiverEmbargoAndActualTradePact(t *testing.T) {
	ctx := context.Background()
	s, r := observedGovernorTradeFixture(t)
	price, err := SourceResourceTradeValue(s, "first-destination", tradeGood)
	if err != nil {
		t.Fatal(err)
	}
	// The source checks receiver->sender, not sender->receiver.
	nativeDirection(s.DiplomaticProtocol, tradeActor, tradeReceiver, true).Embargo = true
	if _, _, err := proposeNativeAgreement(&s, Command{ActorPlayerID: tradeActor, Payload: []byte(`{"proposal_id":"dip:1:2:1","target_player_id":"destination-owner","kind":"trade"}`)}); err != nil {
		t.Fatal(err)
	}
	in, known, err := prepareNativeGoodsTradePolicy(ctx, s, tradeActor, r)
	if err != nil || !known || len(in.Offers) != 1 || len(in.Offers[0].Destinations) != 1 || in.Offers[0].Destinations[0].Price != int64(price) {
		t.Fatal("proposal must not change prices before acceptance", in, known, err)
	}
	if _, _, err := respondNativeAgreement(&s, Command{ActorPlayerID: tradeReceiver, Payload: []byte(`{"proposal_id":"dip:1:2:1","accept":true}`)}); err != nil {
		t.Fatal(err)
	}
	in, known, err = prepareNativeGoodsTradePolicy(ctx, s, tradeActor, r)
	if err != nil || !known || len(in.Offers) != 1 || len(in.Offers[0].Destinations) != 1 || in.Offers[0].Destinations[0].Price != int64(float64(price)*1.05) {
		t.Fatal("expected receiver eligibility and actual pact price", in, known, err)
	}
	nativeDirection(s.DiplomaticProtocol, tradeReceiver, tradeActor, true).Embargo = true
	in, known, err = prepareNativeGoodsTradePolicy(ctx, s, tradeActor, r)
	if err != nil || !known || len(in.Offers) != 1 || len(in.Offers[0].Destinations) != 0 {
		t.Fatal("receiver embargo must exclude new destination", in, known, err)
	}
}

func TestManageGoodsTradeRoutesSelectionRunsOrdinarySendGood(t *testing.T) {
	ctx := context.Background()
	s, r := observedGovernorTradeFixture(t)
	in, known, err := prepareNativeGoodsTradePolicy(ctx, s, tradeActor, r)
	if err != nil || !known {
		t.Fatal("trade section", known, err)
	}
	plan, err := retail.PlanGoodsTrade(ctx, in)
	if err != nil || len(plan.Cancel) != 0 || len(plan.Send) != 1 || plan.Send[0].DestinationCityID != "first-destination" {
		t.Fatal("expected one funded positive SendGood", plan, err)
	}
	send := plan.Send[0]
	// Run the same typed tail in two independent event-entry checkpoints.
	// A numeric quote does not supply the ordinary body's explored path.
	unexplored := cloneStateForNormalization(s)
	unexplored.Fog = nil
	dispatchGovernorSendGood(t, &unexplored, r, send)
	outcomes, err := OwnNativeTradeEventOutcomes(unexplored, tradeActor)
	if err != nil || len(outcomes) != 1 || outcomes[0].Status != "rejected" || outcomes[0].Reason != "no_path" || len(unexplored.TradeRoutes) != 0 || unexplored.NativeTradeRoutes.NextRouteSequence != s.NativeTradeRoutes.NextRouteSequence {
		t.Fatal("numeric quote invented an ordinary route without a path", outcomes, err)
	}

	dispatchGovernorSendGood(t, &s, r, send)
	if len(s.TradeRoutes) != 1 {
		t.Fatal("ordinary SendGood did not create a route", s.NativeTradeRoutes.EventOutcomes)
	}
	route := s.TradeRoutes[0]
	outcomes, err = OwnNativeTradeEventOutcomes(s, tradeActor)
	if err != nil || len(outcomes) != 1 || outcomes[0].Status != "created" || outcomes[0].RouteID != route.ID {
		t.Fatal("expected a real SendGood outcome", outcomes, err)
	}
	source, _ := cityByID(s, "source")
	dest, _ := cityByID(s, send.DestinationCityID)
	total, used, err := OwnNativeFreight(s, tradeActor)
	if err != nil || route.Native.PayingForID != tradeActor || total != 3 || used != int32(route.TransportCost) || used <= 0 || route.Gold != int(send.Price) || source.NativeEconomy.Goods.Resources[0].Selling != 1 || dest.NativeEconomy.Goods.Resources[0].Buying != 1 {
		t.Fatal("missing ordinary route value/freight/supply effects", route, total, used, err)
	}
}

func dispatchGovernorSendGood(t *testing.T, s *State, r *rules.RuntimeRules, send retail.GoodsTradeSend) {
	t.Helper()
	if err := beginNativeSourceEvent(s); err != nil {
		t.Fatal(err)
	}
	session := nativeSourceResolutionSession{state: s, runtime: r, actor: tradeActor, ctx: context.Background(), processing: true, purpose: nativeParticipantExecute}
	if err := session.insertBatch(nativeSourceTail, []NativeSourceEvent{{Kind: NativeSourceEventSendGood, Actor: tradeActor, TradeSourceCityID: send.SourceCityID, TradeDestinationCityID: send.DestinationCityID, TradeGoodID: send.GoodID}}); err != nil {
		t.Fatal(err)
	}
	if err := session.finishCurrentSourceEvent(); err != nil {
		t.Fatal(err)
	}
	if err := beginNativeSourceEvent(s); err != nil {
		t.Fatal(err)
	}
	if err := session.runTradeEvent(); err != nil {
		t.Fatal(err)
	}
}
