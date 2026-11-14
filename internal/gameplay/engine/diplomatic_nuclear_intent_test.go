package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func activeNativeDestroyFixture(t *testing.T, s State, actor, target, city string) State {
	t.Helper()
	from, _ := playerByIDValue(s, actor)
	to, _ := playerByIDValue(s, target)
	d := nativeDirection(s.DiplomaticProtocol, actor, target, false)
	generation := uint64(1)
	if d != nil {
		generation = d.Generation + 1
	}
	id, _ := NativeDiplomaticProposalID(*from.NativeIndex, *to.NativeIndex, generation)
	s = applyNativeDiplomaticFixture(t, s, actor, CommandProposeAgreement, `{"proposal_id":"`+id+`","target_player_id":"`+target+`","kind":"trade"}`)
	s = applyNativeDiplomaticFixture(t, s, target, CommandRespondAgreement, `{"proposal_id":"`+id+`","accept":false}`)
	s = applyNativeDiplomaticFixture(t, s, actor, CommandThreatenAgreement, `{"proposal_id":"`+id+`","threat":{"kind":"destroy-city","city_id":"`+city+`"}}`)
	return applyNativeDiplomaticFixture(t, s, target, CommandRespondThreat, `{"proposal_id":"`+id+`","accept":false}`)
}

func followNativeDestroyFixture(t *testing.T, s State, actor, target string) State {
	t.Helper()
	if err := BeginNativeDiplomaticPolicyPhase(context.Background(), &s, actor); err != nil {
		t.Fatal(err)
	}
	phase := nativeParticipantPolicy(&s, actor).PolicyPhase
	payload, _ := json.Marshal(nativeFollowThroughPayload{TargetPlayerID: target, PhaseGeneration: phase.Generation, Threats: phase.Eligible})
	return applyNativeDiplomaticFixture(t, s, actor, CommandDiplomaticFollowThrough, string(payload))
}

// Diplomat::SetDiplomaticState3919: false WAR/own-arsenal guards precede
// FearNukesFrom/chance and don't require irrelevant flight or roster authority.
// Seed123, actual phase1, original threat birth. No launch/assignment is credited.
func TestNativeDiplomaticDestroyFalseSourceGuardsRetireWithoutPhysicsOrDraw(t *testing.T) {
	for _, atWar := range []bool{false, true} {
		t.Run(map[bool]string{false: "peace", true: "empty-own-arsenal"}[atWar], func(t *testing.T) {
			s, p := diplomaticProtocolFixture(t)
			var err error
			s, err = InitializeDiplomaticProtocol(s, p)
			if err != nil {
				t.Fatal(err)
			}
			s = applyNativeDiplomaticFixture(t, s, "player-a", CommandEstablishContact, `{"target_player_id":"player-b"}`)
			s.Fog = append(s.Fog, FogObservation{PlayerID: "player-a", TileID: s.Tiles[0].ID, CityID: "known-city", CityOwnerID: "player-b"})
			s = activeNativeDestroyFixture(t, s, "player-a", "player-b", "known-city")
			if atWar {
				s = applyNativeDiplomaticFixture(t, s, "player-a", CommandSetWar, `{"target_player_id":"player-b","at_war":true}`)
			}
			calls := s.RetailRNG.Calls
			s = followNativeDestroyFixture(t, s, "player-a", "player-b")
			if s.RetailRNG.Calls != calls {
				t.Fatal("independently false source guard consumed chance")
			}
			threat, known := OwnActiveDiplomaticThreat(s, "player-a", "player-b", "destroy-city")
			if !known || threat != nil {
				t.Fatal("unconditional source destroy retirement missing")
			}
		})
	}
}

func diplomaticNuclearIntentFixture(t *testing.T) State {
	t.Helper()
	s, p := diplomaticProtocolFixture(t)
	flight := nativeNuclearState(t)
	r, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	nr, err := runtimeRulesForState(flight)
	if err != nil {
		t.Fatal(err)
	}
	r.NativeNuclearAttack = nr.NativeNuclearAttack
	r.Movement = nr.Movement
	r.Units = nr.Units
	r.Production = nr.Production
	r.Orders = nr.Orders
	r.OrderSchemaVersion = nr.OrderSchemaVersion
	r.OrderSourceSHA256 = nr.OrderSourceSHA256
	r.NativePhysicalOrderVersion = rules.NativePhysicalOrderVersion
	raw, hash, err := rules.CanonicalRuntimeDefinitions(*r)
	if err != nil {
		t.Fatal(err)
	}
	s.Rules.Definitions = raw
	s.Rules.ContentHash = hash
	s.AIControl.RulesHash = hash
	s.NativeDiplomaticGenesis = nil
	for n := range s.Nations {
		s.Nations[n].NativeIdentity = nil
	}
	for n, g := range []string{rules.NativeGenderMale, rules.NativeGenderFemale} {
		if err := InitializeNativePlayerIdentity(&s, s.Players[n].ID, g, p); err != nil {
			t.Fatal(err)
		}
	}
	if err := InitializeNativeDiplomaticGenesis(&s, p); err != nil {
		t.Fatal(err)
	}
	s.Tiles = flight.Tiles
	s.Cities = flight.Cities
	s.Units = nil
	s.Armies = nil
	s, err = InitializeDiplomaticProtocol(s, p)
	if err != nil {
		t.Fatal(err)
	}
	if err := InitializeNativePhysicalOrder(&s); err != nil {
		t.Fatal(err)
	}
	for _, u := range flight.Units {
		s.Units = append(s.Units, u)
		if err := NativePhysicalUnitAppended(&s, u.ID); err != nil {
			t.Fatal(err)
		}
	}
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandEstablishContact, `{"target_player_id":"player-b"}`)
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandSetWar, `{"target_player_id":"player-b","at_war":true}`)
	return activeNativeDestroyFixture(t, s, "player-a", "player-b", "target")
}

// Fear=false follows ONLY from genuine source constructor never-launched
// history. The native chance occurs before current MP/fuel/cargo admission.
// Exact seed123 first Next(100)=15 <50, even for a spent/no-intent weapon.
func TestNativeDiplomaticDestroyChancePrecedesResourceAdmissionAndIntentIsNotLaunch(t *testing.T) {
	for _, spent := range []bool{false, true} {
		t.Run(map[bool]string{false: "pending", true: "spent"}[spent], func(t *testing.T) {
			s := diplomaticNuclearIntentFixture(t)
			if spent {
				s.Units[0].Movement = 0
				f := false
				s.Units[0].FirstMove = &f
			}
			s = followNativeDestroyFixture(t, s, "player-a", "player-b")
			own := nativeParticipantPolicy(&s, "player-a")
			if s.RetailRNG.Calls != 1 {
				t.Fatal("source chance skipped/repeated", s.RetailRNG.Calls)
			}
			if own.HasLaunchedNukes == nil || *own.HasLaunchedNukes {
				t.Fatal("pure intent fabricated actual own launch history")
			}
			if len(own.NuclearAttempts) != 1 {
				t.Fatal("actual typed attempt absent")
			}
			attempt := own.NuclearAttempts[0]
			want := "pending"
			if spent {
				want = "resources-unavailable"
			}
			if attempt.Status != want {
				t.Fatalf("got %s want %s", attempt.Status, want)
			}
			if !spent && (attempt.Intent == nil || attempt.Intent.Request.UnitID != "weapon" || attempt.Intent.Request.TargetCityID != "target") {
				t.Fatal("exact physical intent absent", attempt)
			}
			if len(s.Units) != 1 || s.Units[0].TileID != "t0" || s.Cities[0].Population != 10 {
				t.Fatal("intent preexecuted physical body")
			}
			raw, err := CanonicalStateJSON(s)
			if err != nil {
				t.Fatal(err)
			}
			restored, err := DecodeCanonicalStateJSON(raw)
			if err != nil {
				t.Fatal(err)
			}
			if nativeParticipantPolicy(&restored, "player-a").NuclearAttempts[0].Status != want {
				t.Fatal("restart lost typed pending/no-intent")
			}
		})
	}
}

// Privacy availability adaptation approved explicitly: after an ACTUAL own
// launch, receiver fear remains UNKNOWN, so retire with no guessed roll/intent.
func TestNativeDiplomaticDestroyUnknownFearNeverGuessesShortCircuitDraw(t *testing.T) {
	s := diplomaticNuclearIntentFixture(t)
	launched := true
	nativeParticipantPolicy(&s, "player-a").HasLaunchedNukes = &launched
	s = followNativeDestroyFixture(t, s, "player-a", "player-b")
	if s.RetailRNG.Calls != 0 {
		t.Fatal("unknown receiver fear consumed guessed random draw")
	}
	a := nativeParticipantPolicy(&s, "player-a").NuclearAttempts
	if len(a) != 1 || a[0].Status != "decision-unavailable" || a[0].Intent != nil {
		t.Fatal("privacy unknown fabricated physical intent", a)
	}
}

func TestNativeDiplomaticDestroyRequiredRosterRejectsWholeTrialBeforeRandom(t *testing.T) {
	s := diplomaticNuclearIntentFixture(t)
	s.NativePhysicalOrder = nil
	if err := BeginNativeDiplomaticPolicyPhase(context.Background(), &s, "player-a"); err != nil {
		t.Fatal(err)
	}
	phase := nativeParticipantPolicy(&s, "player-a").PolicyPhase
	payload, _ := json.Marshal(nativeFollowThroughPayload{TargetPlayerID: "player-b", PhaseGeneration: phase.Generation, Threats: phase.Eligible})
	before, _ := CanonicalStateJSON(s)
	c := fixtureCommand()
	c.Type = CommandDiplomaticFollowThrough
	c.Payload = payload
	if _, _, _, err := Apply(s, c, s.Rules, fixtureSources()); err == nil {
		t.Fatal("selected missing physical authority granted native intent")
	}
	after, _ := CanonicalStateJSON(s)
	if !bytes.Equal(before, after) || s.RetailRNG.Calls != 0 {
		t.Fatal("missing required authority committed chance/effect")
	}
}

func TestNativeDiplomaticPendingLifetimeInvalidatesBeforeUnitReuseAndCaptureAwayBack(t *testing.T) {
	for _, cause := range []string{"remove-reuse", "owner-away-back", "type-away-back", "space-away-back", "city-capture-away-back", "city-remove-reuse"} {
		t.Run(cause, func(t *testing.T) {
			s := followNativeDestroyFixture(t, diplomaticNuclearIntentFixture(t), "player-a", "player-b")
			original := s.Units[0]
			switch cause {
			case "remove-reuse":
				removeUnitAndCargo(&s, original.ID)
				s.Units = append(s.Units, original)
				if err := NativePhysicalUnitAppended(&s, original.ID); err != nil {
					t.Fatal(err)
				}
			case "owner-away-back", "type-away-back", "space-away-back":
				u, _ := unitByID(s, original.ID)
				before := *u
				switch cause {
				case "owner-away-back":
					u.OwnerID = "player-b"
				case "type-away-back":
					u.TypeID = "changed-type"
				case "space-away-back":
					u.InSpace = true
					u.TileID = ""
				}
				if err := NativePhysicalUnitMutated(&s, before); err != nil {
					t.Fatal(err)
				}
				before = *u
				*u = original
				if err := NativePhysicalUnitMutated(&s, before); err != nil {
					t.Fatal(err)
				}
			case "city-capture-away-back":
				captureCityAt(&s, "player-a", "t2")
				captureCityAt(&s, "player-b", "t2")
			case "city-remove-reuse":
				original := s.Cities[0]
				removeCityByID(&s, original.ID)
				s.Cities = append(s.Cities, original)
			}
			a := nativeParticipantPolicy(&s, "player-a").NuclearAttempts[0]
			if a.Status != "cancelled" || a.EndedTurn == nil {
				t.Fatal("reused final snapshot resurrected pending actual lifetime", a)
			}
			end := *a.EndedTurn
			s.Phase.Turn++
			removeUnitAndCargo(&s, original.ID)
			a = nativeParticipantPolicy(&s, "player-a").NuclearAttempts[0]
			if a.Status != "cancelled" || *a.EndedTurn != end {
				t.Fatal("later loss rewrote first cancellation")
			}
			raw, err := CanonicalStateJSON(s)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := DecodeCanonicalStateJSON(raw); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNativeDiplomaticPendingPeaceTerminalAndNextActualPhaseCancelOnce(t *testing.T) {
	for _, cause := range []string{"peace", "terminal", "phase"} {
		t.Run(cause, func(t *testing.T) {
			s := followNativeDestroyFixture(t, diplomaticNuclearIntentFixture(t), "player-a", "player-b")
			switch cause {
			case "peace":
				s = applyNativeDiplomaticFixture(t, s, "player-a", CommandSetWar, `{"target_player_id":"player-b","at_war":false}`)
			case "terminal":
				s = applyNativeDiplomaticFixture(t, s, "player-a", CommandEndGame, `{}`)
			case "phase":
				s.Phase.Turn++
				if err := BeginNativeDiplomaticPolicyPhase(context.Background(), &s, "player-a"); err != nil {
					t.Fatal(err)
				}
			}
			a := nativeParticipantPolicy(&s, "player-a").NuclearAttempts[0]
			if a.Status != "cancelled" || a.EndedTurn == nil {
				t.Fatal("pending physical intent survived actual invalidation", a)
			}
			if s.RetailRNG.Calls != 1 {
				t.Fatal("cleanup drew chance again")
			}
		})
	}
}

// Source closest strict tie uses append chronology Z/A, not IDs/caller weapon.
func TestNativeDiplomaticPendingWeaponUsesActualSourceUnitRosterTie(t *testing.T) {
	s := diplomaticNuclearIntentFixture(t)
	s.Units[0].ID = "z-first"
	s.NativePhysicalOrder.Actors[0].UnitIDs = []string{"z-first"}
	s.NativePhysicalOrder.Cells[0].UnitIDs = []string{"z-first"}
	next := s.Units[0]
	next.ID = "a-later"
	s.Units = append(s.Units, next)
	if err := NativePhysicalUnitAppended(&s, next.ID); err != nil {
		t.Fatal(err)
	}
	s = followNativeDestroyFixture(t, s, "player-a", "player-b")
	a := nativeParticipantPolicy(&s, "player-a").NuclearAttempts[0]
	if a.Status != "pending" || a.Intent.Request.UnitID != "z-first" {
		t.Fatal("native closest tie lost actual source order", a)
	}
}

func TestNativeDiplomaticNuclearFollowReceiptRejectsBorrowedPhaseOwnerAndFakeLaunch(t *testing.T) {
	s := followNativeDestroyFixture(t, diplomaticNuclearIntentFixture(t), "player-a", "player-b")
	a := cloneNativeNuclearAttempt(nativeParticipantPolicy(&s, "player-a").NuclearAttempts[0])
	f := AIDiplomaticObservation{PlayerID: "player-a", Turn: 1, Kind: "native-protocol", FromPlayerID: "player-a", ToPlayerID: "player-b", Native: &AIDiplomaticProtocolObservation{Version: rules.OriginalDiplomaticCommandsVersion, FollowThrough: &NativeDiplomaticFollowThroughEvidence{PhaseGeneration: 1, Threats: []NativeDiplomaticThreatReference{a.Threat}, Removed: []string{a.Threat.ID}, Nuclear: &a}}}
	if err := ValidateAIDiplomaticObservationV3(f, "player-a", 1); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"phase", "owner", "target", "status", "threat", "missing"} {
		t.Run(bad, func(t *testing.T) {
			raw, _ := json.Marshal(f)
			var changed AIDiplomaticObservation
			if err := json.Unmarshal(raw, &changed); err != nil {
				t.Fatal(err)
			}
			a := changed.Native.FollowThrough.Nuclear
			switch bad {
			case "phase":
				a.PhaseGeneration++
			case "owner":
				a.PlayerID = "player-b"
			case "target":
				a.TargetPlayerID = "third"
			case "status":
				a.Status = "launched"
				end := 1
				a.EndedTurn = &end
			case "threat":
				a.Threat.Generation++
			case "missing":
				changed.Native.FollowThrough.Nuclear = nil
			}
			if err := ValidateAIDiplomaticObservationV3(changed, "player-a", 1); err == nil {
				t.Fatal("intent receipt laundered unbound outcome", bad)
			}
		})
	}
}

func TestNativeDiplomaticPendingProjectionIsOwnerOnlyAndOwnsImmutableCohort(t *testing.T) {
	s := followNativeDestroyFixture(t, diplomaticNuclearIntentFixture(t), "player-a", "player-b")
	i, err := NewInspector(s)
	if err != nil {
		t.Fatal(err)
	}
	own, receiver := i.OwnNativeDiplomacy("player-a"), i.OwnNativeDiplomacy("player-b")
	raw, _ := json.Marshal(own)
	if !bytes.Contains(raw, []byte(`"nuclear_attempts"`)) {
		t.Fatal("actual owner pending outcome omitted")
	}
	foreign, _ := json.Marshal(receiver)
	if bytes.Contains(foreign, []byte(`"nuclear_attempts"`)) || bytes.Contains(foreign, []byte(`"unit_type_id"`)) {
		t.Fatal("receiver learned private sender physical intent", string(foreign))
	}
	raw[0] = ' '
	next, _ := json.Marshal(i.OwnNativeDiplomacy("player-a"))
	if !bytes.Contains(next, []byte(`"unit_id":"weapon"`)) {
		t.Fatal("owner DTO lost exact physical request")
	}
}

// ArmyData::CheckSpecialUnitMove5450 protected branch returns BEFORE emitting
// NukeCityUnit; regardevent870 mints launched ONLY for the unprotected event.
func TestNativeDiplomaticActualNukeLaunchHistoryNotProtectedFizzleOrIntent(t *testing.T) {
	for _, protected := range []bool{false, true} {
		t.Run(map[bool]string{false: "actual-source-launch", true: "protected-prelaunch-intercept"}[protected], func(t *testing.T) {
			s := diplomaticNuclearIntentFixture(t)
			if protected {
				s.Cities[0].Effects = []Effect{{ID: "shield", Kind: EffectProtectFromNukes}}
			}
			body, _ := json.Marshal(nativeNuclearRequest())
			c := fixtureCommand()
			c.Type = CommandNuclearAttack
			c.Payload = body
			next, _, _, err := Apply(s, c, s.Rules, fixtureSources())
			if err != nil {
				t.Fatal(err)
			}
			p := nativeParticipantPolicy(&next, "player-a")
			if p.HasLaunchedNukes == nil || *p.HasLaunchedNukes == protected {
				t.Fatal("actual launch history guessed from consumed weapon/fizzle", p.HasLaunchedNukes)
			}
			if *nativeParticipantPolicy(&s, "player-a").HasLaunchedNukes {
				t.Fatal("accepted callback mutated caller's never-launch birth")
			}
		})
	}
}
