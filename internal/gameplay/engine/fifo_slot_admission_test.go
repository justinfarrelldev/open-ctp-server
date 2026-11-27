package engine

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestFIFOTrialSlotsRefuseChangedInputs(t *testing.T) {
	state, r := nativeSourceYearFixture(t, sourceYearWarningScript, func(r *rules.RuntimeRules) { r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion })
	_, _ = nativeSourceYearCallback(t, &state, r, 1)
	next, err := copyOwnedStateFields(state)
	if err != nil {
		t.Fatal(err)
	}
	// Use a private codec image for both inputs to isolate each mutation.
	state = next
	next, err = copyOwnedStateFields(state)
	if err != nil {
		t.Fatal(err)
	}
	dirty, ok := fifoTrialSlotWrites(state, next, 0)
	if !ok || dirty != 0 {
		t.Fatalf("fixed trial = %#x,%t", dirty, ok)
	}
	next.NativeSourceTurn.Scheduler.Slots[31].Work.MatchingHistory = matchingHistory{nil}
	dirty, ok = fifoTrialSlotWrites(state, next, 0)
	if !ok || dirty != 1<<31 {
		t.Fatalf("changed history = %#x,%t", dirty, ok)
	}
	want := validateNativeSourceTurn(next, r)
	read := participantValidationRead{state: &next, runtime: r}
	got := read.validateSchedulerAfterSlotWrites(&dirty)
	if want == nil || got == nil || want.Error() != got.Error() {
		t.Fatal(got, want)
	}
	next.Players[0].ID = "foreign-replacement"
	if _, ok := fifoTrialSlotWrites(state, next, 0); ok {
		t.Fatal("foreign actor change inherited a slot admission")
	}
}

func TestSlotCertificatesKeepPrivateAdmittedImage(t *testing.T) {
	state, r := nativeSourceYearFixture(t, sourceYearWarningScript, func(r *rules.RuntimeRules) { r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion })
	nativeSourceYearCallback(t, &state, r, 1)
	var c schedulerSlotCertificates
	read := participantValidationRead{state: &state, runtime: r, slotCertificates: &c}
	if err := read.validateNativeSourceTurnForClosedDispatch(true); err != nil {
		t.Fatal(err)
	}
	if c.world == nil {
		t.Fatal("successful validation did not capture slots")
	}
	state.NativeSourceTurn.Scheduler.Slots[31].Work.MatchingHistory = matchingHistory{nil}
	want := validateNativeSourceTurn(state, r)
	read = participantValidationRead{state: &state, runtime: r, slotCertificates: &c}
	if got := read.validateNativeSourceTurnForClosedDispatch(true); got == nil || want == nil || got.Error() != want.Error() {
		t.Fatal(got, want)
	}
}

func TestSlotCertificateRefreshRetainsOwnedRows(t *testing.T) {
	s, r := nativeSourceYearFixture(t, sourceYearWarningScript, func(r *rules.RuntimeRules) { r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion })
	nativeSourceYearCallback(t, &s, r, 1)
	var c schedulerSlotCertificates
	scan := func() {
		read := participantValidationRead{state: &s, runtime: r, slotCertificates: &c}
		if err := read.validateNativeSourceTurnForClosedDispatch(true); err != nil {
			t.Fatal(err)
		}
	}
	scan()
	row := c.world.NativeSourceTurn.Scheduler.Slots[31].Work
	s.Revision++
	scan()
	if c.world.Revision != s.Revision || c.world.NativeSourceTurn.Scheduler.Slots[31].Work != row || row == s.NativeSourceTurn.Scheduler.Slots[31].Work {
		t.Fatal("refresh recopied history or aliased live writer")
	}
}

func TestSlotCertificatesRefuseForeignArmyAndCursorChanges(t *testing.T) {
	s := establishedSlotState(t)
	s, err := copyOwnedStateFields(s)
	if err != nil {
		t.Fatal(err)
	}
	r, err := readOnlyRuntimeForState(s)
	if err != nil {
		t.Fatal(err)
	}
	var c schedulerSlotCertificates
	scan := func() error {
		read := participantValidationRead{state: &s, runtime: r, slotCertificates: &c}
		return read.validateNativeSourceTurnForClosedDispatch(true)
	}
	if err := scan(); err != nil {
		t.Fatal(err)
	}
	if c.world == nil {
		t.Fatal("fixture not certified")
	}
	// Foreign physical membership is a live dependency, not archived evidence.
	original := s.Armies
	for _, army := range original {
		if army.OwnerID != s.NativeSourceTurn.Actor {
			s.Armies = append(s.Armies, army)
			break
		}
	}
	if _, ok := fifoTrialSlotWrites(*c.world, slotValidationInputs(s), c.missing); ok {
		t.Fatal("foreign army replacement classified as slot-local")
	}
	if want, got := validateNativeSourceTurn(s, r), scan(); want == nil || got == nil || want.Error() != got.Error() {
		t.Fatal(got, want)
	}
	s.Armies = original
	var p Player
	for _, player := range s.Players {
		if player.NativeIndex != nil && *player.NativeIndex == 2 {
			p = player
		}
	}
	cursor := nationForID(&s, p.NationID).NativeParticipant
	cursor.Invocation = 0
	dirty, ok := fifoTrialSlotWrites(*c.world, slotValidationInputs(s), c.missing)
	if !ok || dirty&(1<<2) == 0 || dirty&(1<<7) != 0 {
		t.Fatalf("changed cursor = %#x,%t", dirty, ok)
	}
	want := validateNativeSourceTurn(s, r)
	got := scan()
	if want == nil || got == nil || want.Error() != got.Error() {
		t.Fatal(got, want)
	}
}

func TestSlotCertificatesFollowForeignCombatCursor(t *testing.T) {
	s, r := nativeSourceYearFixture(t, sourceYearWarningScript, func(r *rules.RuntimeRules) { r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion })
	_, ref := nativeSourceYearCallback(t, &s, r, 1)
	attacker := nationForID(&s, "nation-normal").NativeParticipant
	*attacker.SourceRound = 1
	ref.Actor, ref.EventActor, ref.SubjectID = attacker.PlayerID, attacker.PlayerID, "casualty-unit"
	ref.Callback, ref.EventKind, ref.CallbackOrdinal = NativeSourceCallbackCombatKill, NativeSourceEventCombatKill, 0
	ref.FrameGeneration, ref.EventSerial = 2, 2
	ref.PlayerRound, ref.ParticipantInvocation, ref.NativeIdentityHash = *attacker.SourceRound, attacker.Invocation, attacker.NativeIdentityHash
	owner := nationForID(&s, "nation-barbarian").NativeParticipant
	slot := &s.NativeSourceTurn.Scheduler.Slots[0]
	birth := NativeSourceSquadBirth{ArmyID: "casualty-army", Version: nativeSourceSquadBirthVersion, Turn: 1, Changed: true, NativeIdentityHash: owner.NativeIdentityHash}
	slot.InitialSquadBirths.Births = append(slot.InitialSquadBirths.Births, birth)
	slot.Work.SquadBirths = []NativeSourceSquadBirth{birth}
	slot.Work.NewSquads = []retail.AllocationSquad{{ID: birth.ArmyID, Agents: []retail.AllocationAgent{{ID: birth.ArmyID, Executable: true, Dead: true}}}}
	slot.Work.AgentDeaths = []NativeSourceAgentDeath{{ArmyID: birth.ArmyID, UnitID: ref.SubjectID, Birth: birth, Callback: ref, OwnerInvocation: &owner.Invocation, OwnerRound: owner.SourceRound}}
	var c schedulerSlotCertificates
	scan := func() error {
		read := participantValidationRead{state: &s, runtime: r, slotCertificates: &c}
		return read.validateNativeSourceTurnForClosedDispatch(true)
	}
	if err := validateNativeSourceTurn(s, r); err != nil {
		t.Fatal("invalid casualty fixture:", err)
	}
	if err := scan(); err != nil || c.world == nil || c.missing&1 != 0 {
		t.Fatalf("casualty not certified: %v (missing %#x)", err, c.missing)
	}
	// Both cursors remain valid and the attacker's own work is empty. Only
	// the casualty now claims a callback from a future attacker round.
	*attacker.SourceRound = 0
	if _, err := nativeParticipantCursorFor(s, attacker.PlayerID, r); err != nil {
		t.Fatal(err)
	}
	want, got := validateNativeSourceTurn(s, r), scan()
	if want != ErrNativeSourceFrameUnavailable || got != want {
		t.Fatalf("warm: %v; cold: %v", got, want)
	}
}

func TestCombatCursorSlotsDefersOversizedDeathsInOrder(t *testing.T) {
	s, r := nativeSourceYearFixture(t, sourceYearWarningScript, func(r *rules.RuntimeRules) { r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion })
	nativeSourceYearCallback(t, &s, r, 1)
	slots := s.NativeSourceTurn.Scheduler.Slots
	slots[2].InitialSquadBirths = nil // no earlier archive diagnostic
	deaths := make([]NativeSourceAgentDeath, maxNativeSourceGoals+1)
	slots[2].Work.AgentDeaths = deaths[:maxNativeSourceGoals]
	if dirty := combatCursorSlots(s, 1, 1<<1); dirty != 1|1<<1 {
		t.Fatalf("in-bound rows without a foreign callback changed mask: %#x", dirty)
	}
	slots[2].Work.AgentDeaths = deaths
	dirty := combatCursorSlots(s, 1, 0)
	if dirty != 1|1<<2 {
		t.Fatalf("oversized slot not deferred: %#x", dirty)
	}
	check := func(message string) {
		t.Helper()
		cold, warm := validateNativeSourceTurn(s, r), validateSchedulerWriterSlots(s, r, dirty)
		if cold == nil || warm == nil || cold.Error() != message || warm.Error() != message {
			t.Fatalf("want %q: writer %v; cold %v", message, warm, cold)
		}
	}
	check(ErrNativeSourceFrameUnavailable.Error())
	slots[0].Work.Squads = nil
	check("unsupported/unknown source scheduler work")
}

func TestSlotCertificatesRejectReboundDispatch(t *testing.T) {
	for _, change := range []string{"root", "writer", "escaped"} {
		t.Run(change, func(t *testing.T) {
			s := phaseTailSession(t)
			s.sources.actorWriter = new(LockedActorWriter)
			a := openClosedDispatchAdmission(s.ctx, s)
			if a.slots == nil {
				t.Fatal("missing ingress certificate scope")
			}
			switch change {
			case "root":
				next := *s.state
				s.state = &next
			case "writer":
				s.sources.actorWriter = new(LockedActorWriter)
			case "escaped":
				s.sources.disableTileSharing()
			}
			read := participantValidationRead{state: s.state, runtime: s.runtime}
			_ = a.validateRead(&read)
			if read.slotCertificates != nil {
				t.Fatal("certificate outlived its owning dispatch")
			}
		})
	}
}

func TestSlotClockRefusesUnclassifiedEvent(t *testing.T) {
	s := phaseTailSession(t, func(r *rules.RuntimeRules) { r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion })
	before := *s.state
	next, err := copyOwnedStateFields(before)
	if err != nil {
		t.Fatal(err)
	}
	if !slotClockAdvance(before, next) {
		t.Fatal("fixture did not reach FIFO clock path")
	}
	next.NativeSourceTurn.Events.Current.Kind = "unclassified"
	if slotClockAdvance(before, next) {
		t.Fatal("unclassified event inherited FIFO clock")
	}
}

func TestSlotClockClassifiesQueuedPhaseTails(t *testing.T) {
	for _, k := range []NativeSourceEventKind{NativeSourceEventNextStrategicState, NativeSourceEventNextDiplomaticState, NativeSourceEventBeginScheduler, NativeSourceEventWormholeTurn, NativeSourceEventPlayerPatience, NativeSourceEventPeaceMovement, NativeSourceEventPollutionTurn, NativeSourceEventComputeMotivations} {
		if !slotClockEvent(NativeSourceEvent{Kind: k}) {
			t.Errorf("no slot clock for %s", k)
		}
	}
	for _, k := range []NativeSourceEventKind{NativeSourceEventProcessMatches, NativeSourceEventCreatedArmy, NativeSourceEventCreateUnit, NativeSourceEventBeginTurn} {
		if slotClockEvent(NativeSourceEvent{Kind: k}) {
			t.Errorf("unsafe slot clock for %s", k)
		}
	}
}

func TestSlotCertificateRefusesAmbiguousActor(t *testing.T) {
	i := 2
	s := State{Players: []Player{{ID: "owner", NativeIndex: &i}, {ID: "owner"}}}
	if slotCertificateEligible(s) {
		t.Fatal("ambiguous participant owns certificate")
	}
}
