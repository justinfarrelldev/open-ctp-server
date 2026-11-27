package engine

import (
	"bytes"
	"fmt"
	"math"
	"reflect"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// slic.y153 registers HandleEvent from a literal NAME; slic.l has no identifier
// escape/macro expansion. Reuse the bounded declared script/include closure,
// not its modifier-absence claim, to prove this ONE event name absent. Even a
// comment/string occurrence is uncertain and keeps the body unavailable. This
// does not prove an empty VictoryEnslavement trigger list or interpret SLIC.
func nativeMakePopScriptClosureAvailable(runtime *rules.RuntimeRules) bool {
	return nativeCityEventScriptClosureAvailable(runtime, NativeSourceEventMakePop)
}

func nativeCityEventScriptClosureAvailable(runtime *rules.RuntimeRules, kind NativeSourceEventKind) bool {
	var literal string
	switch kind {
	case NativeSourceEventMakePop:
		literal = "makepop"
	case NativeSourceEventCityInfluenceChanged:
		literal = "cityinfluencechanged"
	default:
		return false
	}
	if runtime == nil || runtime.CombatModifierAbsence == nil || rules.ValidateCombatModifierAbsence(runtime.CombatModifierAbsence) != nil {
		return false
	}
	for _, file := range runtime.CombatModifierAbsence.Files {
		if strings.Contains(strings.ToLower(file.Source), literal) {
			return false
		}
	}
	return true
}

// CityEvent.cpp242: ChangePopulation(1), then optional AddSlaveBit and
// ChangeSpecialists(POP_SLAVE,1). Only the currently draining private session
// executes it. City existence/ownership are checked at execution, not enqueue.
//
// Size-index0/changes require retained size/vision history. Missing old history
// stays unavailable; known constructor data uses actual single-city physics,
// resource recollection and one or two globally queued influence callbacks.
func (s *nativeSourceResolutionSession) runMakePopEvent() error {
	if s == nil || s.state == nil || s.runtime == nil {
		return ErrNativeSourceFrameUnavailable
	}
	baseline, err := nativeWorldRuntimeSnapshot(*s.state, s.runtime)
	if err != nil {
		return err
	}
	// Own rule dependencies before borrowed cancellation callbacks. Snapshot
	// equality alone cannot detect a transient mutate/restore during the body.
	preparedRuntime := rules.CloneRuntimeRules(*s.runtime)
	// An in-flight native nuclear execution is a private capability, not
	// observer data to clone/normalize into this independent event body.
	if s.state.AIObservationTrace != nil && s.state.AIObservationTrace.nuclearExecution != nil {
		return ErrNativeSourceFrameUnavailable
	}
	var traceBefore State
	copyAIObservationTrace(&traceBefore, *s.state)
	if err := s.check(); err != nil {
		return err
	}
	if s.state.NativePhysicalOrderError != nil {
		return s.state.NativePhysicalOrderError
	}
	// check's Err() is borrowed: it may have replaced/removed these roots.
	if !s.processing || s.state.NativeSourceTurn == nil || s.state.NativeSourceTurn.Events == nil {
		return ErrNativeSourceFrameUnavailable
	}
	current := s.state.NativeSourceTurn.Events.Current
	if current == nil || current.Kind != NativeSourceEventMakePop || current.Actor != s.actor || s.state.NativeSourceTurn.Events.SelectedActor != s.actor || s.state.NativeSourceTurn.Events.Pause != "" {
		return ErrNativeSourceFrameUnavailable
	}
	ref, err := CurrentNativeSourceCallbackReference(*s.state, s.actor, NativeSourceCallbackMakePop)
	if err != nil {
		return err
	}
	if current.PlayerRound != ref.PlayerRound || s.state.NativeSourceTurn.Generation == math.MaxUint64 || s.state.NativeSourceTurn.Events.Consumed == math.MaxUint64 {
		return ErrNativeSourceFrameUnavailable
	}
	if !nativeMakePopScriptClosureAvailable(&preparedRuntime) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	event := *current
	trial, err := s.cloneTrial()
	if err != nil {
		return err
	}
	trial.runtime = &preparedRuntime
	city, exists := cityByID(*trial.state, event.SubjectID)
	if exists {
		if err := validateNativeCityEconomyIdentity(*trial.state, *city, trial.runtime); err != nil {
			return err
		}
		if trial.runtime.NativeEconomy == nil || len(trial.runtime.NativeEconomy.Sizes) == 0 || trial.runtime.NativeGoods == nil {
			return ErrNativeEconomyUnavailable
		}
		if city.Population < 0 || city.Population >= math.MaxInt32 {
			return ErrNativeEconomyUnavailable
		}
		// All stored source specialist slots are signed16, not only slaves.
		for _, count := range city.Specialists {
			if count < 0 || count > math.MaxInt16 {
				return ErrNativeEconomyUnavailable
			}
		}
		workers := 0
		if city.Population == 0 {
			// CityData constructor0 is a real transient source state, not a
			// valid published legacy population or an inferred empty history.
			if city.NativeEconomy.Size == nil {
				return ErrNativeEconomyUnavailable
			}
			for kind, count := range city.Specialists {
				if !supportedSpecialist(kind) || count != 0 {
					return ErrNativeEconomyUnavailable
				}
			}
		} else {
			workers, err = conservedPopulation(*city, city.Specialists)
			if err != nil {
				return err
			}
		}
		// conservedPopulation includes reserved slaves; raw POP_WORKER does not.
		workers -= city.Specialists["POP_SLAVE"]
		if workers < 0 || workers >= math.MaxInt16 {
			return ErrNativeEconomyUnavailable
		}
		oldSize := nativeSizeIndex(trial.runtime.NativeEconomy, city.Population)
		newSize := nativeSizeIndex(trial.runtime.NativeEconomy, city.Population+1)
		if (oldSize == 0 || newSize != oldSize || city.Population == 0) && city.NativeEconomy.Size == nil {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		if err := validateNativeCitySize(*city, trial.runtime); err != nil {
			return err
		}
		if event.PopulationOriginRef > 0 {
			if city.Specialists["POP_SLAVE"] >= math.MaxInt16 || city.NativeEconomy.Slavery == nil {
				return ErrNativeEconomyUnavailable
			}
		}
		if err := validateNativeCitySlavery(*city); err != nil {
			return err
		}
		oldPopulation := city.Population
		city.NativeEconomy = cloneNativeCityEconomy(city.NativeEconomy)
		city.Population++
		if err := trial.adjustOrCollectMakePopCity(city.ID, oldPopulation); err != nil {
			return fmt.Errorf("MakePop population size/resources: %w", err)
		}
		if event.PopulationOriginRef > 0 {
			city.Specialists = cloneIntMap(city.Specialists)
			if city.Specialists == nil {
				city.Specialists = map[string]int{}
			}
			city.NativeEconomy.Slavery.Origins |= uint32(1) << uint(event.PopulationOriginRef-1)
			city.Specialists["POP_SLAVE"]++
			// ChangeSpecialists performs the second size/resource adjustment even
			// though the physical size index and radius remain unchanged here.
			if err := trial.adjustOrCollectMakePopCity(city.ID, city.Population); err != nil {
				return err
			}
		}
		recordAICityObserverData(trial.state, AICityPopulationChanged, *city, oldPopulation)
	}
	if err := trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err := s.pollContext(); err != nil {
		return err
	}
	// Last borrowed callback has returned. Recheck the original world/runtime
	// and private observation trace; publish the OWNED trial without another
	// callback or writing through a potentially obsolete city slice.
	after, err := nativeWorldRuntimeSnapshot(*s.state, s.runtime)
	if err != nil {
		return err
	}
	if s.state.NativePhysicalOrderError != nil {
		return s.state.NativePhysicalOrderError
	}
	if s.state.AIObservationTrace != nil && s.state.AIObservationTrace.nuclearExecution != nil {
		return ErrNativeSourceFrameUnavailable
	}
	var traceAfter State
	copyAIObservationTrace(&traceAfter, *s.state)
	// Compare observer copies on BOTH sides: the existing copier deliberately
	// normalizes empty private slices, which is not a changed dependency.
	if !bytes.Equal(baseline, after) || s.state.NativeSourcePreflight || !reflect.DeepEqual(traceBefore.AIObservationTrace, traceAfter.AIObservationTrace) {
		return ErrNativeSourceFrameUnavailable
	}
	*s.state = *trial.state
	return nil
}
