package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"reflect"
	"testing"
)

// Frozen complete validation body before local rule preparation. All original
// wrappers retain their original standalone runtime admission behavior.
func originalUnpreparedValidateState(state State) error {
	if err := validateNativeWorldGoodValues(state); err != nil {
		return err
	}
	if err := validateNativeCellObjects(state); err != nil {
		return err
	}
	if err := validateNativeTradePoolState(state); err != nil {
		return err
	}
	if err := validateNativeUnitMovementState(state); err != nil {
		return err
	}
	if err := validateNativeUnitHealthState(state); err != nil {
		return err
	}
	if err := validateNativeSourceTurn(state, nil); err != nil {
		return err
	}
	if err := validateSourceCellEnvironments(state); err != nil {
		return err
	}
	if err := validateNativeTransitState(state); err != nil {
		return err
	}
	if err := validateNativeArmyRoster(state); err != nil {
		return err
	}
	if err := validateNativePhysicalQueue(state); err != nil {
		return err
	}
	if err := validateNativeLifecycleJournal(state); err != nil {
		return err
	}
	if err := validateNativeObserverLifecycle(state); err != nil {
		return err
	}
	if err := validateNativePhysicalOrder(state); err != nil {
		return err
	}
	if state.Topology != nil {
		if err := state.Topology.Validate(); err != nil {
			return err
		}
		seen := make(map[[2]int]bool, len(state.Tiles))
		for _, tile := range state.Tiles {
			if tile.X < 0 || tile.Y < 0 || tile.X >= state.Topology.Width || tile.Y >= state.Topology.Height {
				return errors.New("tile outside pinned topology")
			}
			point := [2]int{tile.X, tile.Y}
			if seen[point] {
				return errors.New("duplicate tile coordinates")
			}
			seen[point] = true
		}
	}
	if state.SchemaVersion != StateSchemaV1 {
		return fmt.Errorf("%w: %d", ErrUnknownStateSchema, state.SchemaVersion)
	}
	if err := validateRulesPin(state.Rules); err != nil {
		return err
	}
	if err := validateAIControl(state); err != nil {
		return err
	}
	if err := validateNativeDiplomaticGenesis(state); err != nil {
		return err
	}
	if err := validateNativeParticipantCursors(state); err != nil {
		return err
	}
	if err := validateNativeIdentities(state); err != nil {
		return err
	}
	if state.Revision < 0 || state.EventSequence < 0 || state.Phase.Turn < 0 {
		return errors.New("revision, event sequence, and turn must be nonnegative")
	}
	if !turns.SupportedMode(state.Phase.Mode) {
		return fmt.Errorf("unsupported turn mode %q", state.Phase.Mode)
	}
	if state.Phase.ModeVersion != turns.ContractVersion {
		return fmt.Errorf("unsupported turn mode contract version %q", state.Phase.ModeVersion)
	}
	if state.Phase.BaseRevision < 0 || state.Phase.BaseRevision > state.Revision {
		return errors.New("phase base revision is invalid")
	}
	if state.Phase.DeadlineID != "" {
		found := false
		for _, deadline := range state.Deadlines {
			if deadline.ID == state.Phase.DeadlineID {
				found = true
				break
			}
		}
		if !found {
			return errors.New("phase deadline does not exist")
		}
	}
	if len(state.Phase.ActivePlayerOrder) == 0 {
		return errors.New("active player order is required")
	}
	if state.Phase.ActivePlayerIndex < 0 || state.Phase.ActivePlayerIndex >= len(state.Phase.ActivePlayerOrder) {
		return errors.New("active player index is out of range")
	}
	if err := uniqueIDs("overlay", overlayIDs(state.Overlays)); err != nil {
		return err
	}
	if err := uniqueIDs("unit", unitIDs(state.Units)); err != nil {
		return err
	}
	for _, unit := range state.Units {
		if err := validateUnitActionState(unit.ActionState); err != nil {
			return err
		}
	}
	if err := uniqueIDs("city", cityIDs(state.Cities)); err != nil {
		return err
	}
	if err := uniqueIDs("army", armyIDs(state.Armies)); err != nil {
		return err
	}
	if err := uniqueIDs("nation", nationIDs(state.Nations)); err != nil {
		return err
	}
	if err := uniqueIDs("player", playerIDs(state.Players)); err != nil {
		return err
	}
	if err := uniqueIDs("diplomatic relation", relationIDs(state.Diplomacy)); err != nil {
		return err
	}
	if err := uniqueIDs("trade route", tradeRouteIDs(state.TradeRoutes)); err != nil {
		return err
	}
	if err := uniqueIDs("diplomatic proposal", proposalIDs(state.Proposals)); err != nil {
		return err
	}
	if err := validateDiplomaticProtocol(state); err != nil {
		return err
	}
	if err := validateDiplomacyState(state); err != nil {
		return err
	}
	if err := validateTradeRoutes(state); err != nil {
		return err
	}
	if err := uniqueIDs("deadline", deadlineIDs(state.Deadlines)); err != nil {
		return err
	}
	if err := uniqueIDs("active player", state.Phase.ActivePlayerOrder); err != nil {
		return err
	}
	for _, tile := range state.Tiles {
		if tile.Pollution < 0 {
			return errors.New("tile pollution must be nonnegative")
		}
	}
	if err := validateNativeWorldEcologyCache(state, nil); err != nil {
		return err
	}
	if state.Pollution != nil {
		for _, value := range state.Pollution.History {
			if value < 0 {
				return errors.New("pollution history must be nonnegative")
			}
		}
	}
	players := makeIDSet(playerIDs(state.Players))
	for _, id := range state.Phase.ActivePlayerOrder {
		if !players[id] {
			return fmt.Errorf("active player %q does not exist", id)
		}
	}
	if err := validateTurnPolicyState(state.Policy, players); err != nil {
		return err
	}
	for _, player := range state.Players {
		if player.Lifecycle != PlayerActive && player.Lifecycle != PlayerLeft {
			return fmt.Errorf("unknown player lifecycle %q", player.Lifecycle)
		}
		if player.Controller != ControllerHuman && player.Controller != ControllerAI {
			return fmt.Errorf("unknown player controller %q", player.Controller)
		}
	}
	for _, nation := range state.Nations {
		if err := validateNativeNationEconomy(state, nation, nil); err != nil {
			return err
		}
		if name, err := rules.NormalizeLeaderName(nation.LeaderName); err != nil || name != nation.LeaderName {
			return errors.New("nation leader name is invalid")
		}
		if nation.DifficultyStrengths != nil && (nation.DifficultyStrengths.Knowledge < 0 || nation.DifficultyStrengths.Production < 0) {
			return errors.New("difficulty strength snapshot must be nonnegative")
		}
		if nation.GoldIncomeStrength != nil && *nation.GoldIncomeStrength < 0 {
			return errors.New("gold income strength must be nonnegative")
		}
		if nation.GaiaCompletionTurn < 0 || nation.ResearchProgress < 0 || nation.MaxCityCount < 0 || nation.LastPartyTurn < 0 || nation.TradeTransportPoints < 0 {
			return errors.New("nation counters must be nonnegative")
		}
		if nation.PublicWorksPercent != nil && (*nation.PublicWorksPercent < 0 || *nation.PublicWorksPercent > 100) {
			return errors.New("nation public works percent is out of range")
		}
		if nation.PeaceMovement != nil && (nation.PeaceMovement.RawOverseasDefeat < 0 || nation.PeaceMovement.RawHomeDefeat < 0 || nation.PeaceMovement.UnitsLostOverseas < 0 || nation.PeaceMovement.UnitsLostHome < 0) {
			return errors.New("nation counters must be nonnegative")
		}
		if nation.Readiness != "" && !supportedReadiness(nation.Readiness) {
			return errors.New("nation readiness is unsupported")
		}
	}
	if state.Barbarians != nil {
		if state.Barbarians.PlayerID == "" {
			return errors.New("barbarian controller identity is missing")
		}
		if player, exists := playerByIDValue(state, state.Barbarians.PlayerID); exists && (!isBarbarianPlayer(state, player.ID) || player.Controller != ControllerAI) {
			return errors.New("barbarian controller must be a neutral AI")
		}
	}
	if err := validateRuins(state); err != nil {
		return err
	}
	if err := validateMovementOrders(state); err != nil {
		return err
	}
	if err := validateUnitState(state); err != nil {
		return err
	}
	if err := validateCityState(state); err != nil {
		return err
	}
	if err := validateCityTerritory(state); err != nil {
		return err
	}
	if err := validateNativeHappinessTimerScopes(state, nil); err != nil {
		return err
	}
	if err := validateSpecialState(state); err != nil {
		return err
	}
	if err := validateRNG(state.RNG); err != nil {
		return err
	}
	if err := validateNativePlayerIndices(state); err != nil {
		return err
	}
	if err := validateResearchStops(state); err != nil {
		return err
	}
	if err := validateNativeResearchOffers(state); err != nil {
		return err
	}
	if err := validateRetailRandomState(state); err != nil {
		return err
	}
	if state.Terminal.Ended != (state.Terminal.Reason != "" && state.Terminal.WinningPlayerID != "") {
		return errors.New("terminal state must have complete metadata exactly when ended")
	}
	return nil
}

func validationRulesFixture(t *testing.T) State {
	t.Helper()
	state := researchStopsFixture(t)
	empty := ""
	next, err := InitializePlayerResearchOffers(context.Background(), state, "player-a", &empty)
	if err != nil {
		t.Fatal(err)
	}
	return next
}
func TestValidationRulesPreparationAvoidsRepeatedOwnedStaticClones(t *testing.T) {
	state := validationRulesFixture(t)
	measure := func(f func() error) float64 {
		return testing.AllocsPerRun(64, func() {
			if err := f(); err != nil {
				t.Fatal(err)
			}
		})
	}
	one := measure(func() error {
		_, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
		return err
	})
	old := measure(func() error { return originalUnpreparedValidateState(state) })
	actual := measure(func() error { return ValidateState(state) })
	t.Logf("one owned runtime=%.0f original validation=%.0f actual=%.0f", one, old, actual)
	if actual+2*one > old {
		t.Fatal("validation repeatedly clones static catalogs", actual, old, one)
	}
}

func TestValidationRulesOriginalErrorsStateAndOwnedGraphsRemainExact(t *testing.T) {
	builds := map[string]func(*testing.T) State{"legacy": func(t *testing.T) State { return fixtureState() }, "research": validationRulesFixture, "health": func(t *testing.T) State { s, _ := nativeExactHealthState(t); return s }, "movement": func(t *testing.T) State { s, _ := nativeExactMovementState(t); return s }, "trade": func(t *testing.T) State {
		s, _ := nativeRoutesState(t)
		appendNativeTrader(t, &s, "validator-trader", "player-a")
		return s
	}}
	for name, build := range builds {
		t.Run(name, func(t *testing.T) {
			base := build(t)
			changes := []func(*State){func(*State) {}, func(s *State) { s.SchemaVersion = 0 }, func(s *State) { s.Phase.Turn = -1 }, func(s *State) { s.Rules.ContentHash = "changed" }, func(s *State) { s.Rules.Definitions = nil }, func(s *State) { s.Rules.Definitions = json.RawMessage(`{"unknown":true}`) }, func(s *State) { s.ResearchStopsVersion = "changed" }, func(s *State) {
				s.Units = append(s.Units, Unit{ID: "bad", OwnerID: "unknown", NativeHealth: &NativeUnitHealth{Version: "bad"}})
			}}
			for n, change := range changes {
				state := base
				state.Units = append([]Unit(nil), base.Units...)
				change(&state)
				before, err := json.Marshal(state)
				if err != nil {
					t.Fatal(err)
				}
				want, got := originalUnpreparedValidateState(state), ValidateState(state)
				if (want == nil) != (got == nil) || want != nil && want.Error() != got.Error() {
					t.Fatal("original first validation error changed", n, want, got)
				}
				after, err := json.Marshal(state)
				if err != nil || !bytes.Equal(before, after) {
					t.Fatal("validation mutated input graph", n, err)
				}
			}
		})
	}
	state := validationRulesFixture(t)
	prepared := stateValidationRules{pin: state.Rules}
	runtime, err := validationRuntime(state, &prepared, true)
	if err != nil {
		t.Fatal(err)
	}
	before, err := json.Marshal(runtime)
	if err != nil {
		t.Fatal(err)
	}
	for _, validate := range []func(State, *stateValidationRules) error{validateNativeTradePoolStatePrepared, validateNativeUnitMovementStatePrepared, validateNativeUnitHealthStatePrepared, validateResearchStopsPrepared, validateNativeResearchOffersPrepared} {
		if err := validate(state, &prepared); err != nil {
			t.Fatal(err)
		}
	}
	after, _ := json.Marshal(runtime)
	if !bytes.Equal(before, after) {
		t.Fatal("read-only validators mutated shared owned rules")
	}
	second := stateValidationRules{pin: state.Rules}
	other, err := validationRuntime(state, &second, true)
	if err != nil {
		t.Fatal(err)
	}
	runtime.Advances[0].ID = "changed-owned-graph"
	if reflect.DeepEqual(runtime, other) || other.Advances[0].ID == "changed-owned-graph" {
		t.Fatal("validation contexts share mutable static graph")
	}
}

func TestValidationRulesPinMismatchAndStrictVersusCompatibleSemantics(t *testing.T) {
	state := validationRulesFixture(t)
	prepared := stateValidationRules{pin: state.Rules}
	if _, err := validationRuntime(state, &prepared, true); err != nil {
		t.Fatal(err)
	}
	changed := state
	changed.Rules.ContentHash = "wrong"
	if _, err := validationRuntime(changed, &prepared, true); err == nil {
		t.Fatal("prepared graph authorized changed pin")
	}
	changed = state
	changed.Rules.Definitions = append(json.RawMessage(nil), state.Rules.Definitions...)
	changed.Rules.Definitions[0] = '!'
	if _, err := validationRuntime(changed, &prepared, true); err == nil {
		t.Fatal("prepared graph authorized changed bytes")
	}
	legacy := fixtureState()
	empty := stateValidationRules{pin: legacy.Rules}
	runtime, err := validationRuntime(legacy, &empty, false)
	if err != nil || runtime != nil || empty.loaded {
		t.Fatal("legacy absent definitions became selected")
	}
	want, wantErr := rules.CompileRuntime(legacy.Rules.Definitions, legacy.Rules.ContentHash)
	got, gotErr := validationRuntime(legacy, &empty, true)
	if (wantErr == nil) != (gotErr == nil) || wantErr != nil && wantErr.Error() != gotErr.Error() || wantErr == nil && !reflect.DeepEqual(*got, want) {
		t.Fatal("strict missing definitions no longer use original admission", wantErr, gotErr)
	}
}
