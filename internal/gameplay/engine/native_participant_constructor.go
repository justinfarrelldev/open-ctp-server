package engine

import (
	"context"
	"fmt"
	"sort"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// NativeParticipantSetup is trusted NEW-player setup, not a command or an old
// snapshot migration. Empty gender means source GENDER_RANDOM; an explicit
// source male/female choice consumes no draw. No HTTP/DB gender option is implied.
type NativeParticipantSetup struct {
	PlayerID       string
	NationID       string
	CivilizationID string
	LeaderName     string
	NativeIndex    int
	Controller     string
	Gender         string
	ColorIndex     *int
}

// ConstructNativeParticipant executes Player::InitPlayer before civilisation's
// gender draw. It constructs ordinary human/AI nation state alike. Only fresh
// construction may call it; later neutral birth must use its actual birth hook,
// not replay this global turn1 constructor or copy a live template's history.
func ConstructNativeParticipant(ctx context.Context, state State, setup NativeParticipantSetup) (State, error) {
	if ctx == nil {
		return State{}, fmt.Errorf("native participant construction requires context")
	}
	if err := ctx.Err(); err != nil {
		return State{}, err
	}
	if state.Revision != 0 || state.EventSequence != 0 || state.Phase.Turn != 1 || len(state.Cities) != 0 || len(state.Units) != 0 || state.StartingAdvancesInitialized || state.AIObservationTrace != nil || state.AIControl == nil || len(state.AIControl.Players) != 0 || state.RetailRNG == nil {
		return State{}, fmt.Errorf("native participant requires actual fresh construction frontier")
	}
	if setup.PlayerID == "" || setup.NationID == "" || setup.CivilizationID == "" || setup.NativeIndex < 0 || setup.NativeIndex >= rules.OriginalMaxPlayers || setup.Controller != ControllerHuman && setup.Controller != ControllerAI || setup.Gender != "" && setup.Gender != rules.NativeGenderMale && setup.Gender != rules.NativeGenderFemale {
		return State{}, fmt.Errorf("invalid native participant setup")
	}
	actualNeutral := state.Barbarians != nil && state.Barbarians.PlayerID == setup.PlayerID
	if (setup.NativeIndex == 0) != actualNeutral || actualNeutral && (setup.NationID != "nation-barbarian" || setup.CivilizationID != "BARBARIAN" || setup.Controller != ControllerAI || setup.Gender != rules.NativeGenderMale) {
		return State{}, fmt.Errorf("native neutral slot does not match actual managed source0 participant")
	}
	if !actualNeutral && isBarbarianPlayer(state, setup.PlayerID) {
		return State{}, fmt.Errorf("native empire cannot occupy the reserved neutral identity")
	}
	slots := [rules.OriginalMaxPlayers]bool{}
	for _, player := range state.Players {
		if player.NativeIndex == nil || *player.NativeIndex < 0 || *player.NativeIndex >= len(slots) || slots[*player.NativeIndex] {
			return State{}, fmt.Errorf("native fresh roster lacks actual unique construction indices")
		}
		slots[*player.NativeIndex] = true
		if player.ID == setup.PlayerID || player.NationID == setup.NationID || *player.NativeIndex == setup.NativeIndex {
			return State{}, fmt.Errorf("native participant identity/index already constructed")
		}
	}
	if setup.NativeIndex != 0 {
		nextIndex := 1
		for nextIndex < len(slots) && slots[nextIndex] {
			nextIndex++
		}
		if setup.NativeIndex != nextIndex {
			return State{}, fmt.Errorf("native constructor index is not the actual next source slot")
		}
	}
	for _, nation := range state.Nations {
		if nation.ID == setup.NationID {
			return State{}, fmt.Errorf("native nation already constructed")
		}
	}
	runtime, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	if err != nil {
		return State{}, err
	}
	if runtime.NativeController == nil || runtime.StartingAdvances == nil || runtime.ResearchOffers == nil || runtime.NativeEconomy == nil || runtime.NativeEconomy.Version != rules.NativeEconomyVersionV2 || len(runtime.NativeController.GovernmentOrder) < 2 {
		return State{}, fmt.Errorf("native constructor requires complete pinned starting/research/economic/government mechanics")
	}
	program, err := runtime.NativeController.Program()
	if err != nil {
		return State{}, err
	}
	if err := runtime.NativePersonalities.ValidateProgram(program); err != nil {
		return State{}, err
	}
	for _, gender := range []string{rules.NativeGenderMale, rules.NativeGenderFemale} {
		if _, ok := runtime.NativePersonalities.Personality(setup.CivilizationID, gender); !ok {
			return State{}, fmt.Errorf("native participant civilization lacks actual source personality")
		}
	}
	leader, err := rules.NormalizeLeaderName(setup.LeaderName)
	if err != nil {
		return State{}, err
	}
	start, ok := runtime.Age(runtime.StartAgeID)
	if !ok {
		return State{}, fmt.Errorf("source constructor start age unavailable")
	}
	first, ok := runtime.FirstAge()
	if !ok {
		return State{}, fmt.Errorf("source constructor first age unavailable")
	}
	profile, ok := runtime.StartingAdvances.Difficulty()
	if !ok {
		return State{}, fmt.Errorf("source constructor difficulty unavailable")
	}
	difficulty := runtime.DifficultyEffects()
	if difficulty == nil || difficulty.ControllerPolicy != rules.ControllerNeutralDifficultyV1 {
		return State{}, fmt.Errorf("native constructor requires selected shared controller-neutral ordinary difficulty")
	}
	// Own only structures that can change: no per-participant world/vision clone.
	candidate := state
	// The economic constructor appends the new actor to an existing trader
	// roster. Its container must belong to this trial even if a later identity
	// or physical-roster check rejects the birth.
	candidate.NativeTradeRoutes = cloneNativeTradeState(state.NativeTradeRoutes)
	rng := *state.RetailRNG
	candidate.RetailRNG = &rng
	candidate.Players = append(append([]Player(nil), state.Players...), Player{ID: setup.PlayerID, NationID: setup.NationID, Lifecycle: PlayerActive, Controller: setup.Controller, NativeIndex: newNativeConstructorInt(setup.NativeIndex)})
	if setup.ColorIndex != nil {
		candidate.Players[len(candidate.Players)-1].ColorIndex = newNativeConstructorInt(*setup.ColorIndex)
	}
	candidate.Phase.ActivePlayerOrder = append(append([]string(nil), state.Phase.ActivePlayerOrder...), setup.PlayerID)
	candidate.Nations = append(append([]Nation(nil), state.Nations...), Nation{ID: setup.NationID, CivilizationID: setup.CivilizationID, LeaderName: leader, Gold: difficulty.StartingGold, CurrentAgeID: first.ID})
	nation := &candidate.Nations[len(candidate.Nations)-1]
	if runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion && difficulty.Score != nil {
		nation.NativeScoreHistory = &NativeScoreHistory{}
	}
	owned := map[string]bool{}
	birthKnowledge := int32(0)
	grantInitial := func(id string) error {
		if nativeAdvanceKnowledgeSelected(&runtime) {
			advance, known := runtime.Advance(id)
			if !known {
				return fmt.Errorf("native initial knowledge outside pinned advance DB")
			}
			var err error
			birthKnowledge, err = addNativeAdvanceKnowledge(birthKnowledge, advance)
			if err != nil {
				return err
			}
		}
		owned[id] = true
		return nil
	}
	last := ""
	if start.Index == first.Index {
		cap, granted := profile.MaxHumanAdvances, 0
		// Controller-neutral ordinary rules use the same source chance/cap
		// selection for both controllers, never a hidden AI resource privilege.
		for _, chance := range profile.Chances {
			if err := ctx.Err(); err != nil {
				return State{}, err
			}
			threshold := chance.HumanChance
			give := threshold >= 100
			if !give && granted < cap {
				give = candidate.RetailRNG.Next(100) < threshold
			}
			if give {
				if err := grantInitial(chance.AdvanceID); err != nil {
					return State{}, err
				}
				last = chance.AdvanceID
				granted++
			}
		}
	} else {
		order, err := rules.OriginalResearchAdvanceOrder(runtime)
		if err != nil {
			return State{}, err
		}
		for _, advance := range order {
			if err := ctx.Err(); err != nil {
				return State{}, err
			}
			age, known := runtime.Age(advance.AgeID)
			if !known {
				return State{}, fmt.Errorf("native initial advance age unavailable")
			}
			if age.Index < start.Index {
				if err := grantInitial(advance.ID); err != nil {
					return State{}, err
				}
				last = advance.ID
			}
		}
	}
	nation.Advances = make([]string, 0, len(owned))
	for id := range owned {
		nation.Advances = append(nation.Advances, id)
		if nation.NativeScoreHistory != nil {
			advance, known := runtime.Advance(id)
			if !known || advance.TriggerFeatID != "" {
				// The initial-grant SetHasAdvance feat branch is not joined.
				nation.NativeScoreHistory = nil
			}
		}
	}
	sort.Strings(nation.Advances)
	frame, order, err := nativeResearchOfferInput(*nation, runtime, make([]uint16, len(runtime.Advances)), last)
	if err != nil {
		return State{}, err
	}
	result, err := rules.ResetResearchOffers(ctx, frame, func(bound int) (int, error) { return candidate.RetailRNG.Next(bound), nil })
	if err != nil {
		return State{}, err
	}
	nation.ResearchOffers = &NativeResearchOfferCache{Version: NativeResearchOfferCacheVersion, Ages: result.Ages, Offered: result.Offered, JustEnabled: result.JustEnabled, ResetCount: 1, LastAdvanceID: &last}
	for i, offered := range result.Offered {
		if offered {
			nation.ResearchTargetID = order[i].ID
			break
		}
	}
	if runtime.DifficultyEffects() != nil && runtime.DifficultyEffects().AIAdjustmentPolicy != "" {
		strengths := computeDifficultyStrengths(candidate, *nation, &runtime)
		nation.DifficultyStrengths = &strengths
	}
	if runtime.PlayerFiscalInitialization != nil {
		initializeSelectedPlayerFiscalState(nation, &runtime)
	} else {
		if err := initializeLegacyNativeGovernment(nation, &runtime, owned); err != nil {
			return State{}, err
		}
		if runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion {
			// The source country's tax callback reads the actual government's
			// ongoing cap. Birth is not a government switch or a material grant.
			government, known := runtime.Government(nation.GovernmentID)
			if !known {
				return State{}, fmt.Errorf("native constructor current government unavailable")
			}
			replaceGovernmentEffects(nation, government)
		}
	}
	if err := InitializeNativeEconomyPlayer(&candidate, setup.PlayerID); err != nil {
		return State{}, err
	}
	if nativeAdvanceKnowledgeSelected(&runtime) {
		nation.NativeEconomy.Knowledge = &NativeAdvanceKnowledgeHistory{Version: NativeAdvanceKnowledgeVersion, Total: birthKnowledge}
	}
	if runtime.NativeReadiness != nil {
		nation.NativeEconomy.Readiness = nativeReadinessConstructorState(candidate, setup.PlayerID, setup.NationID, &runtime)
	}
	// CivilisationPool::Create is AFTER InitPlayer, including ResetCanResearch.
	gender := setup.Gender
	if gender == "" {
		gender = rules.NativeGenderMale
		if candidate.RetailRNG.Raw()%2 != 0 {
			gender = rules.NativeGenderFemale
		}
	}
	if err := initializeNativeBornIdentity(&candidate, setup.PlayerID, gender, &runtime); err != nil {
		return State{}, err
	}
	// An already initialized world has complete actor rosters. Enroll this
	// genuinely NEW identity before final validation, just as the late neutral
	// birth hook does. Never initialize an absent roster from today's census.
	// Own both containers: failed construction must not append to the input.
	if candidate.NativePhysicalOrder != nil {
		physical := *candidate.NativePhysicalOrder
		// Enrollment appends/sorts Actors only. Existing unit lists, cells
		// and cargo are read-only; do not clone the world's cell grid.
		physical.Actors = append([]NativeActorUnitRoster{}, physical.Actors...)
		candidate.NativePhysicalOrder = &physical
		if err := RegisterNativePhysicalActorBirth(&candidate, setup.PlayerID); err != nil {
			return State{}, err
		}
	}
	if candidate.NativeArmyRoster != nil {
		armies := *candidate.NativeArmyRoster
		armies.Actors = append([]NativeActorArmyRoster{}, armies.Actors...)
		candidate.NativeArmyRoster = &armies
		if err := RegisterNativeArmyRosterActorBirth(&candidate, setup.PlayerID); err != nil {
			return State{}, err
		}
	}
	if err := ctx.Err(); err != nil {
		return State{}, err
	}
	if err := ValidateState(candidate); err != nil {
		return State{}, err
	}
	return candidate, nil
}

// Unselected pins retain the previous native birth semantics.
func initializeLegacyNativeGovernment(nation *Nation, runtime *rules.RuntimeRules, owned map[string]bool) error {
	initial, ok := runtime.Government(runtime.NativeController.GovernmentOrder[1])
	if !ok {
		return fmt.Errorf("source constructor government1 unavailable")
	}
	nation.Workday = newNativeConstructorInt(initial.WorkdayExpectation)
	nation.Wages = newNativeConstructorInt(initial.WagesExpectation)
	nation.Rations = newNativeConstructorInt(initial.RationsExpectation)
	selected, actualID := initial, runtime.NativeController.GovernmentOrder[0]
	for _, id := range runtime.NativeController.GovernmentOrder[1:] {
		government, _ := runtime.Government(id)
		if government.EnableAdvanceID == "" || owned[government.EnableAdvanceID] {
			selected, actualID = government, id
			break
		}
	}
	if selected.Fiscal == nil {
		return fmt.Errorf("native constructor science cap unavailable")
	}
	science, exact := selected.Fiscal.ExactSciencePercent()
	if !exact {
		return fmt.Errorf("native constructor cannot round source science fraction")
	}
	nation.SciencePercent = newNativeConstructorInt(science)
	nation.PublicWorksPercent = newNativeConstructorInt(20) // MaterialPool.h k_DEFAULT_MATERIALS_TAX=0.2.
	nation.Readiness = "war"
	nation.GovernmentID = actualID
	return nil
}

func newNativeConstructorInt(value int) *int { return &value }
