package engine

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestStrategicOpportunityChoosesOwnedSpaceDestination(t *testing.T) {
	s := combatState()
	u := s.Units[0]
	u.Movement = 100
	u.Effects = []Effect{{Kind: EffectSpaceLaunchTurns, Value: 2}}
	s.Units = []Unit{u}
	s.Cities = append(s.Cities, City{ID: "home", OwnerID: u.OwnerID, TileID: "retreat"})
	o := observedStrategicOpportunity(s, u.OwnerID, []Unit{u})
	if o == nil || o.Kind != CommandSpaceLaunch || o.Target != "retreat" {
		t.Fatalf("choice: %+v", o)
	}
	u.ArmyID = ""
	s.Units[0] = u
	cmd := Command{ActorPlayerID: u.OwnerID, Type: o.Kind, Payload: o.Payload()}
	kind, err := applyUnitCommand(&s, cmd, nil)
	if err != nil || !o.applied(s, kind) {
		t.Fatalf("launch: %s %v %+v", kind, err, s.Units[0])
	}
}

func TestStrategicOpportunityCarrierBoardingPaysAndRefuels(t *testing.T) {
	s := boardingFixture()
	pilot, carrier := s.Units[0], s.Units[2]
	pilot.ArmyID = ""
	pilot.Domain = DomainAir
	pilot.Fuel, pilot.MaxFuel = 50, 300
	pilot.Effects = []Effect{{Kind: EffectNoFuelThenCrash}}
	carrier.CargoDomains = []string{DomainAir}
	s.Units = []Unit{pilot, carrier}
	s.Armies = nil
	o := observedStrategicOpportunity(s, pilot.OwnerID, s.Units)
	if o == nil || o.Kind != CommandEmbark || !hasExactBoardingFields(o.Payload()) {
		t.Fatalf("missing exact adjacent boarding: %+v", o)
	}
	cost := 100
	r := &rules.RuntimeRules{Constants: rules.RuntimeConstants{NonSpaceFuelCost: &cost}}
	kind, err := applyUnitCommand(&s, Command{Type: o.Kind, ActorPlayerID: pilot.OwnerID, Payload: o.Payload()}, r)
	if err != nil || !o.applied(s, kind) || s.Units[0].Fuel != 300 || s.Units[0].Movement != 100 {
		t.Fatalf("carrier arrival: %+v %s %v", s.Units[0], kind, err)
	}
}

func TestStrategicOpportunityUnloadAndEscortToOwnTile(t *testing.T) {
	for _, kind := range []string{CommandMoveUnit, CommandDisembark} {
		t.Run(kind, func(t *testing.T) {
			s := task8State()
			u := s.Units[0]
			u.Health, u.Movement, u.Defense = 10, 200, 5
			partner := s.Units[2]
			s.Cities = nil
			if kind == CommandMoveUnit {
				partner.ID, partner.Domain, partner.TileID, partner.SettleCityTypeID = "founder", DomainLand, "b", "city"
			} else {
				u.TransportID, u.TileID = partner.ID, ""
				s.Cities = []City{{ID: "home", TileID: "e", OwnerID: u.OwnerID}}
			}
			s.Units = []Unit{u, partner}
			o := observedStrategicOpportunity(s, u.OwnerID, s.Units)
			if o == nil || o.Kind != kind {
				t.Fatalf("choice: %+v", o)
			}
			rt, err := runtimeRulesForState(s)
			if err != nil {
				t.Fatal(err)
			}
			e, err := applyUnitCommand(&s, Command{Type: o.Kind, ActorPlayerID: u.OwnerID, Payload: o.Payload()}, rt)
			if err != nil || !o.applied(s, e) || s.Units[0].Movement >= 200 {
				t.Fatalf("ordinary arrival: %s %v %+v", e, err, s.Units[0])
			}
		})
	}
}
func TestStrategicOpportunityInjunctionAgainstObservedHostileCity(t *testing.T) {
	s := combatState()
	u := s.Units[0]
	u.Movement = 200
	u.Effects = []Effect{{Kind: EffectSpecialInjoin}}
	s.Units = []Unit{u}
	s.Nations = append(s.Nations, Nation{ID: "nation-b"})
	if o := observedStrategicOpportunity(s, u.OwnerID, s.Units); o != nil {
		t.Fatalf("nonhostile target: %+v", o)
	}
	s.Policy.Wars = []TurnPolicyWar{{A: "player-a", B: "player-b"}}
	index := 1
	player, _ := playerByID(&s, u.OwnerID)
	player.NativeIndex = &index
	for i := range s.Cities {
		s.Cities[i].NativeEconomy = &NativeCityEconomyState{Vision: &NativeUnitVision{Version: nativeUnitVisionVersion}}
	}
	if hidden := observedStrategicOpportunity(s, u.OwnerID, s.Units); hidden != nil {
		t.Fatalf("used undetected city on visible terrain: %+v", hidden)
	}
	for i := range s.Cities {
		s.Cities[i].NativeEconomy.Vision.Direct = 1 << uint(index)
	}
	o := observedStrategicOpportunity(s, u.OwnerID, s.Units)
	if o == nil || o.Kind != CommandInjoin {
		t.Fatalf("no hostile target: %+v", o)
	}
	e, _, err := applySpecialCommand(&s, Command{ActorPlayerID: u.OwnerID, Type: o.Kind, Payload: o.Payload()}, fixtureSources(), nil)
	if err != nil || !o.applied(s, e) || s.Units[0].Movement >= 200 {
		t.Fatalf("ordinary injunction: %s %v %+v", e, err, s.Cities)
	}
}

func TestStrategicOpportunityRetiresOnlyBoardingPassengerArmy(t *testing.T) {
	w := newNativeSourceSchedulerWork()
	for _, id := range []string{"passenger", "carrier"} {
		w.Squads = append(w.Squads, retail.AllocationSquad{ID: id, Agents: []retail.AllocationAgent{{ID: id, Executable: true}}})
		w.SquadBirths = append(w.SquadBirths, NativeSourceSquadBirth{ArmyID: id})
	}
	if err := retireIdleSingletonAgent(w, "passenger", "cargo", NativeSourceCallbackReference{}); err != nil {
		t.Fatal(err)
	}
	if !w.Squads[0].Agents[0].Dead || w.Squads[1].Agents[0].Dead || len(w.AgentDeaths) != 1 || w.AgentDeaths[0].Birth.ArmyID != "passenger" {
		t.Fatal(w)
	}
	if err := retireIdleSingletonAgent(w, "passenger", "cargo", NativeSourceCallbackReference{}); err == nil {
		t.Fatal("double retirement")
	}
}

func TestStrategicOpportunityAirBombardRetainsRefuelReserve(t *testing.T) {
	s, r := bombardOpportunityFixture()
	u := &s.Units[0]
	u.Domain = DomainAir
	u.MaxFuel = 200
	u.Fuel = 100
	r.NativeNuclearAttack = &rules.RuntimeNativeNuclearAttack{NonSpaceFuelCost: 100}
	if nativeSourceAirSortieReady(*u, r) {
		t.Fatal("sortie consumed refuel reserve")
	}
	u.Fuel = 200
	if !nativeSourceAirSortieReady(*u, r) {
		t.Fatal("fueled aircraft unavailable")
	}
	o := nativeSourceObservedBombardment(s, *u)
	if o == nil || o.requireLockedTarget(s, *u, r) != nil {
		t.Fatal("no locked flight target", o)
	}
	cmd := Command{Type: CommandBombard, ActorPlayerID: u.OwnerID, Payload: mustPayload(t, bombardPayload{UnitID: u.ID, TargetTileID: o.TargetTileID})}
	event, _, err := resolveBombard(&s, cmd, fixtureSources(), r, true)
	if err != nil || event != EventBombarded || s.Units[1].Health != 2 || u.Movement != 0 {
		t.Fatalf("ordinary sortie: %s %v %+v", event, err, s.Units)
	}
}

func TestStrategicCargoOpportunityJoinsActualSingletonTransitions(t *testing.T) {
	s := nativeArmyRosterFixture(t)
	actor := "player-a"
	appendPhysicalUnit(t, &s, "cargo", actor, "t0", 0)
	appendPhysicalUnit(t, &s, "carrier", actor, "t0", 2)
	ship, _ := unitByID(s, "carrier")
	ship.CargoDomains = []string{DomainLand}
	cargo, _ := unitByID(s, "cargo")
	cargo.Movement = 300
	before := cargo.ArmyID
	p, _ := playerByID(&s, actor)
	index := *p.NativeIndex
	s.NativeSourceTurn = &NativeSourceTurnState{Scheduler: &NativeSourceSchedulerState{Slots: make([]NativeSourceSchedulerSlot, index+1)}}
	work := newNativeSourceSchedulerWork()
	work.Classes = &NativeSourceSquadClassPass{}
	for _, army := range s.Armies {
		work.Classes.Armies = append(work.Classes.Armies, NativeSourceArmyClassInput{ArmyID: army.ID})
		work.TotalAgents++
		work.Squads = append(work.Squads, retail.AllocationSquad{ID: army.ID, Agents: []retail.AllocationAgent{{ID: army.ID, Executable: true}}})
		work.SquadBirths = append(work.SquadBirths, NativeSourceSquadBirth{ArmyID: army.ID})
	}
	s.NativeSourceTurn.Scheduler.Slots[index].Work = work
	ref := NativeSourceCallbackReference{Actor: actor, EventActor: actor, EventKind: NativeSourceEventProcessMatches, Callback: NativeSourceCallbackMatchResources, CallbackOrdinal: 1, MatchCycle: 5, FrameTurn: 1}
	src := Sources{context: context.Background(), nativeParticipantProgress: &NativeParticipantProgressAdmission{origin: &nativeParticipantProgressOrigin{scope: NativeParticipantProgressRequest{SourceCallback: &ref}}}}
	rt := mustNativeRuntime(t, s)
	for _, o := range []NativeStrategicOpportunity{{CommandEmbark, "cargo", "carrier", "t0"}, {CommandDisembark, "cargo", "carrier", "t1"}} {
		src.nativeParticipantProgress.strategicOpportunity = &o
		_, err := applyStrategicCargoOpportunity(&s, Command{Type: o.Kind, ActorPlayerID: actor, Payload: o.Payload()}, rt, src)
		if err != nil {
			t.Fatal(o.Kind, err)
		}
		if o.Kind == CommandEmbark {
			roster, err := SourceActorArmyRoster(s, actor)
			assertPhysicalIDs(t, roster, err, ship.ArmyID)
			ids, err := SourceCargoUnitRoster(s, ship.ID)
			assertPhysicalIDs(t, ids, err, cargo.ID)
			w := s.NativeSourceTurn.Scheduler.Slots[index].Work
			death := w.AgentDeaths[0]
			if err := removeNativeSourceDeadSquadsData(w, NativeSourceCallbackReference{FrameGeneration: ref.FrameGeneration + 1}, map[string]NativeSourceAgentDeath{death.ArmyID: death}); err != nil || w.TotalAgents != 1 {
				t.Fatal("boarded agent survived next squad pass", err)
			}
		}
	}
	cargo, _ = unitByID(s, "cargo")
	w := s.NativeSourceTurn.Scheduler.Slots[index].Work
	if len(w.AgentDeaths) != 1 || w.AgentDeaths[0].ArmyID != before || len(w.NewSquads) != 1 || w.NewSquads[0].ID != cargo.ArmyID || before == cargo.ArmyID || w.SquadBirths[1].Version != nativeUnloadSquadBirthVersion {
		t.Fatal("cargo membership did not follow actual army retire/birth", cargo, w)
	}
}

func TestStrategicOpportunityEscortDoesNotRouteThroughObservedEnemy(t *testing.T) {
	s, _ := bombardOpportunityFixture()
	u := s.Units[0]
	s.Tiles[1].OwnerID = u.OwnerID
	founder := Unit{ID: "founder", OwnerID: u.OwnerID, TileID: "b", SettleCityTypeID: "town"}
	s.Units = append(s.Units, founder)
	own := []Unit{u, founder}
	if o := observedStrategicOpportunity(s, u.OwnerID, own); o != nil {
		t.Fatalf("chose blocked escort tile %+v", o)
	}
	s.Units[1].NativeVision.Direct = 0
	o := observedStrategicOpportunity(s, u.OwnerID, own)
	if o == nil || o.Kind != CommandMoveUnit {
		t.Fatal("concealed occupant leaked into choice", o)
	}
	if o.lockedDestination(s, u.OwnerID) == nil {
		t.Fatal("concealed occupant did not veto locked body")
	}
}

func TestSourceOrbitalArmyBeginCountdownAndLanding(t *testing.T) {
	s := nativeArmyRosterFixture(t)
	appendPhysicalUnit(t, &s, "plane", "player-a", "t0", 1)
	u, _ := unitByID(s, "plane")
	a, _ := armyByID(&s, u.ArmyID)
	a.NativeBegin = &NativeArmyBeginFlags{Version: nativeArmyBeginVersion}
	u.NativeVision = &NativeUnitVision{Version: nativeUnitVisionVersion, Direct: 2, Temporary: 2, Radar: 2, Ever: 3}
	u.Effects = []Effect{{Kind: EffectSpaceLaunchTurns, Value: 2}}
	s.Cities = []City{{ID: "home", OwnerID: u.OwnerID, TileID: "t1"}}
	offer := observedStrategicOpportunity(s, u.OwnerID, s.Units)
	if offer == nil || offer.Kind != CommandSpaceLaunch {
		t.Fatal("missing orbital opportunity", offer)
	}
	event, err := applyUnitCommandContext(context.Background(), &s, Command{Type: offer.Kind, ActorPlayerID: u.OwnerID, Payload: offer.Payload()}, mustNativeRuntime(t, s))
	if err != nil || !offer.applied(s, event) {
		t.Fatal("ordinary launch did not take effect", event, err)
	}
	origin, err := sourceUnitPosition(s, *u)
	if err != nil || origin.ID != "t0" || !a.NativeBegin.InSpace || u.NativeVision == nil {
		t.Fatal("lost launch position or army", origin, err)
	}
	peace, err := sourceArmyPosition(s, *u, a)
	if err != nil || peace != "t0" {
		t.Fatal("peace cohort lost army position", peace, err)
	}
	if err := advanceSourceOrbitalArmy(context.Background(), &s, a); err != nil || !u.InSpace || u.ReentryTurns != 1 {
		t.Fatal("travel", u, err)
	}
	s.Cities[0].OwnerID = "captor"
	if err := advanceSourceOrbitalArmy(context.Background(), &s, a); err != errReentryCityLost || u.TileID != "" {
		t.Fatal("landed in lost city")
	}
	s.Cities[0].OwnerID = u.OwnerID
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := advanceSourceOrbitalArmy(ctx, &s, a); err != context.Canceled || u.ReentryTurns != 1 {
		t.Fatal("canceled travel changed countdown", err)
	}
	original := s.Units
	s.Units = append([]Unit{}, original...)
	for i := 0; i < maxArmySize; i++ {
		s.Units = append(s.Units, Unit{TileID: "t1"})
	}
	if err := advanceSourceOrbitalArmy(context.Background(), &s, a); err != nil || s.Units[0].ReentryTurns != 0 || !s.Units[0].InSpace {
		t.Fatal("full city did not retry", err)
	}
	s.Units = s.Units[:len(original)]
	u, _ = unitByID(s, "plane")
	if err := advanceSourceOrbitalArmy(context.Background(), &s, a); err != nil || u.InSpace || a.NativeBegin.InSpace || u.TileID != "t1" || u.ArmyID != a.ID {
		t.Fatal("landing", u, err)
	}
	ids, err := SourceCellUnitRoster(s, "t1")
	assertPhysicalIDs(t, ids, err, "plane")
}

func TestSourceRefueledAircraftNeedsNoFurtherOrderAtFacility(t *testing.T) {
	s, r := nativeSourceCityRefuelFixture(t)
	u := &s.Units[0]
	u.TileID = "t1"
	u.Domain = DomainAir
	u.Fuel = u.MaxFuel
	if !sourceAircraftAtRest(s, *u, r) {
		t.Fatal("refueled aircraft would entrench")
	}
	u.TileID = "t0"
	if sourceAircraftAtRest(s, *u, r) {
		t.Fatal("away from base")
	}
}

func TestSourceAirfieldArrivalNextBeginHasNoInstallationWork(t *testing.T) {
	s := nativeSourceRefuelSightFixture(t)
	r := mustNativeRuntime(t, s)
	u := &s.Units[0]
	u.TileID = "t1"
	u.Fuel = u.MaxFuel
	if !sourceRefueledAirfieldBegin(s, *u, s.Overlays[0], r) {
		t.Fatal("full aircraft stranded at airfield")
	}
	u.Fuel--
	if sourceRefueledAirfieldBegin(s, *u, s.Overlays[0], r) {
		t.Fatal("omitted active refuel")
	}
}

func TestSourceOffMapMemberNotDisclosedByOldMask(t *testing.T) {
	s, _ := bombardOpportunityFixture()
	u := s.Units[1]
	u.TileID = ""
	u.InSpace = true
	actor := s.Units[0].OwnerID
	if MovementUnitVisible(s, actor, map[string]bool{}, u) {
		t.Fatal("old mask disclosed enemy in transit")
	}
	if !MovementUnitVisible(s, u.OwnerID, map[string]bool{}, u) {
		t.Fatal("lost owner roster")
	}
}

func TestSourceLostReentryRetiresActualArmyAndSupport(t *testing.T) {
	s, r := nativeRoutesState(t, func(r *rules.RuntimeRules) {
		var err error
		r.CombatModifierAbsence, err = rules.CompileCombatModifierAbsence("script.slc", func(string) ([]byte, error) { return []byte("// no handlers\n"), nil })
		if err != nil {
			t.Fatal(err)
		}
	})
	actor := "player-a"
	appendNativeHealthUnit(t, &s, "passenger", actor, s.Tiles[0].ID)
	u, _ := unitByID(s, "passenger")
	u.Effects = append(u.Effects, Effect{Kind: EffectSpaceLaunchTurns, Value: 1})
	a, _ := armyByID(&s, u.ArmyID)
	id := a.ID
	target := s.Tiles[1].ID
	s.Cities = []City{{ID: "owned", OwnerID: actor, TileID: target}}
	if err := spaceLaunch(&s, actor, spaceLaunchPayload{UnitID: u.ID, TargetTileID: target}); err != nil {
		t.Fatal(err)
	}
	s.Cities = nil
	p, _ := playerByIDValue(s, actor)
	idx := *p.NativeIndex
	w := newNativeSourceSchedulerWork()
	w.Squads = []retail.AllocationSquad{{ID: id, Agents: []retail.AllocationAgent{{ID: id}}}}
	w.SquadBirths = []NativeSourceSquadBirth{{ArmyID: id}}
	s.NativeSourceTurn = &NativeSourceTurnState{Scheduler: &NativeSourceSchedulerState{Slots: make([]NativeSourceSchedulerSlot, idx+1)}}
	s.NativeSourceTurn.Scheduler.Slots[idx].Work = w
	session := nativeSourceResolutionSession{ctx: context.Background(), state: &s, runtime: r, actor: actor}
	ref := NativeSourceCallbackReference{EventKind: NativeSourceEventBeginArmy, Callback: NativeSourceCallbackBeginArmy, SubjectID: id, Actor: actor, EventActor: actor}
	if err := session.killFailedReentry(a, ref); err != nil {
		t.Fatal(err)
	}
	w = s.NativeSourceTurn.Scheduler.Slots[idx].Work
	if len(s.Units) != 0 || len(s.Armies) != 0 || len(w.AgentDeaths) != 1 || w.AgentDeaths[0].Callback != ref || !w.Squads[0].Agents[0].Dead || nationForID(&s, p.NationID).NativeEconomy.Readiness.Material.Cost != 0 {
		t.Fatal("failed landing left live resources")
	}
}
