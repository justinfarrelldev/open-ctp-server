package engine

import (
	"context"
	"errors"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
)

var errEconomyPhysicalWrite = errors.New("readiness requires full physical ownership")

// The writer lives on the stack for one contiguous run. Commit each body
// before entering the next FIFO event; a late failure discards only that
// body's savepoint, not its entry or a preceding successful callback.
type economyCallbackWriter struct{ fixed bool }

func (s *nativeSourceResolutionSession) runEconomyCallbacks(kind NativeSourceCallbackKind, read callbackInputRead) error {
	var writer economyCallbackWriter
	for {
		if err := s.runEconomyCallback(kind, read, &writer); err != nil {
			return err
		}
		if !writer.fixed || !s.canContinueCallbackRun() {
			return nil
		}
		f := s.state.NativeSourceTurn.Events
		if f.Current != nil || len(f.Queue) == 0 {
			return nil
		}
		switch f.Queue[0].Kind {
		case NativeSourceEventCityPreProduction, NativeSourceEventBeginProduction, NativeSourceEventBeginAllCities:
		default:
			return nil
		}
		if err := s.beginAdmittedFIFOEvent(cloneNativeSourceTurn); err != nil {
			return err
		}
		kind = s.state.NativeSourceTurn.Events.Current.Callback
		read = s.callbackReaderAfterTurnAdmission(true)
	}
}

// Complete mutable graph for the city first pass, non-destructive federal
// production and the all-cities reset. A readiness death leaves this region.
type economySavepoint struct {
	Turn    *NativeSourceTurnState `json:"native_source_turn,omitempty"`
	Cities  []City                 `json:"cities"`
	Nations []Nation               `json:"nations"`
	RNG     *ctp2rng.State         `json:"retail_rng,omitempty"`
}

func exchangeEconomySavepoint(s *State, p economySavepoint) economySavepoint {
	s.NativeSourceTurn, p.Turn = p.Turn, s.NativeSourceTurn
	s.Cities, p.Cities = p.Cities, s.Cities
	s.Nations, p.Nations = p.Nations, s.Nations
	s.RetailRNG, p.RNG = p.RNG, s.RetailRNG
	return p
}

func fixedEconomyRemainder(a, b State) bool {
	exchangeEconomySavepoint(&a, economySavepoint{})
	exchangeEconomySavepoint(&b, economySavepoint{})
	return sameCodecWorld(a, b)
}

func economyTrialState(s State) (State, error) {
	branches := exchangeEconomySavepoint(&s, economySavepoint{})
	next, err := copyJSONValue(reflect.ValueOf(branches))
	if err != nil {
		return State{}, err
	}
	exchangeEconomySavepoint(&s, next.Interface().(economySavepoint))
	return s, nil
}

func (s *nativeSourceResolutionSession) runEconomyCallback(kind NativeSourceCallbackKind, read callbackInputRead, writer *economyCallbackWriter) error {
	if s == nil || s.state == nil || s.runtime == nil {
		return ErrNativeSourceFrameUnavailable
	}
	private := writer != nil && s.ctx == context.Background() && s.processing && s.state.AIObservationTrace == nil && s.state.NativePhysicalOrderError == nil && s.checkRoots() == nil
	scoped := private && writer.fixed
	if writer != nil {
		writer.fixed = false
	}
	var baseline guardedWorld
	var traceBefore, owned State
	var err error
	if scoped {
		owned, err = economyTrialState(*s.state)
		if err != nil {
			scoped = false
		}
	}
	// These entries need no preceding economy fixed-point proof. Own city
	// capital distances, country counters, and all potential franchise payees.
	// The production scope escalates before a physical readiness departure.
	var entry *nativeSourceResolutionSession
	if !scoped && writer != nil && s.ctx == context.Background() && (kind == NativeSourceCallbackBeginProduction || kind == NativeSourceCallbackBeginAllCities) && s.canUseActorSavepoint() && !s.sources.actorWriter.tiles.escaped {
		entry = s.localRecordTrial(actorCities|actorNations, nil)
		if entry != nil {
			owned, scoped = *entry.state, true
		}
	}
	if !scoped {
		baseline, err = captureGuardedWorld(*s.state, s.runtime)
		if err != nil {
			return err
		}
		if s.state.AIObservationTrace != nil && s.state.AIObservationTrace.nuclearExecution != nil {
			return ErrNativeSourceFrameUnavailable
		}
		copyAIObservationTrace(&traceBefore, *s.state)
		if kind == NativeSourceCallbackBeginProduction {
			owned, err = copyOwnedStateFields(*s.state)
		} else {
			owned, err = s.copyTileReadFields(*s.state)
		}
		if err != nil {
			return err
		}
		copyAIObservationTrace(&owned, *s.state)
	}
	actual, err := runtimeRulesForState(owned)
	if err != nil {
		return err
	}
	if actual == nil || !reflect.DeepEqual(*actual, *s.runtime) {
		return ErrNativeSourceFrameUnavailable
	}
	trial := *s
	if entry != nil {
		trial = *entry // the record writer receives no external hooks
	}
	trial.state, trial.runtime = &owned, actual
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing || s.actor != trial.actor || s.state.NativePhysicalOrderError != nil {
		if kind == NativeSourceCallbackBeginAllCities && s.state.NativePhysicalOrderError != nil {
			return s.state.NativePhysicalOrderError
		}
		return ErrNativeSourceFrameUnavailable
	}
	// The first full trial detaches ingress. Test its read-only complement
	// against the actual codec, once, before any handler changes its output.
	fixed := scoped && entry == nil || private && kind != NativeSourceCallbackBeginProduction && fixedEconomyRemainder(*s.state, owned)
	switch kind {
	case NativeSourceCallbackBeginAllCities:
		err = s.allCitiesInTrial(&trial, read)
	case NativeSourceCallbackCityPreProduction:
		err = s.cityPreProductionInTrial(&trial, read)
	case NativeSourceCallbackBeginProduction:
		scope := productionOwnsWorld
		if scoped {
			scope = productionOwnsEconomy
		}
		err = s.productionInTrial(&trial, read, scope)
	default:
		return ErrNativeSourceFrameUnavailable
	}
	if err == errEconomyPhysicalWrite && scoped {
		return s.runEconomyCallback(kind, read, nil)
	}
	if err != nil {
		return err
	}
	if err := s.pollContext(); err != nil {
		return err
	}
	if err := s.checkRoots(); err != nil {
		return err
	}
	if !scoped {
		same, err := baseline.matches(*s.state, s.runtime)
		if err != nil {
			return err
		}
		if !same || s.actor != trial.actor || !reflect.DeepEqual(*actual, *s.runtime) || !reflect.DeepEqual(traceBefore.AIObservationTrace, s.state.AIObservationTrace) || s.state.NativePhysicalOrderError != nil {
			return ErrNativeSourceFrameUnavailable
		}
	}
	*s.state = owned
	// A full production trial could have killed units. Do not transport its
	// pre-body fixed-point proof over such an unrestricted writer.
	if fixed {
		writer.fixed = true
	}
	return nil
}
