package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

// InitializeStatics includes wonder bindings on EVERY endgame record. A wonder
// belongs to the mask once, even when several records refer to the same type.
func recordNativeGaiaWonderChange(s *State, owner, id string, delta int32, r *rules.RuntimeRules) error {
	if !nativeGaiaProfileEnabled(r) {
		return nil
	}
	if s == nil || delta != 1 && delta != -1 {
		return ErrNativeSourceFrameUnavailable
	}
	bound := false
	for _, row := range r.NativeWorldUnion.Objects {
		if row.Gaia == nil {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		bound = bound || row.Gaia.WonderID == id
	}
	if !bound {
		return nil
	}
	n := nationForID(s, nationForPlayer(*s, owner))
	if n == nil || n.NativeEconomy == nil || n.NativeEconomy.Gaia == nil || n.NativeEconomy.RulesHash != s.Rules.ContentHash {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	next := cloneNativeNationEconomy(n.NativeEconomy)
	next.Gaia.Wonders += delta
	if err := validateNativeGaiaControllerState(next.Gaia); err != nil {
		return err
	}
	if delta < 0 {
		trial := *s
		trial.Nations = append([]Nation(nil), s.Nations...)
		nationForID(&trial, n.ID).NativeEconomy = next
		ready, err := nativeGaiaCanStartCountdown(trial, owner, r)
		if err != nil {
			return err
		}
		if !ready {
			next.Gaia.CompletedTurn = -1
		}
	}
	n.NativeEconomy = next
	return nil
}

func transferNativeGaiaWonder(s *State, wonder Wonder, incoming string, r *rules.RuntimeRules) error {
	if !nativeGaiaProfileEnabled(r) || wonder.OwnerID == incoming || wonder.Destroyed {
		return nil
	}
	trial := *s
	trial.Nations = append([]Nation(nil), s.Nations...)
	if err := recordNativeGaiaWonderChange(&trial, incoming, wonder.ID, 1, r); err != nil {
		return err
	}
	if err := recordNativeGaiaWonderChange(&trial, wonder.OwnerID, wonder.ID, -1, r); err != nil {
		return err
	}
	for i := range s.Nations {
		s.Nations[i].NativeEconomy = trial.Nations[i].NativeEconomy
	}
	return nil
}

// A single shared destruction boundary prevents double decrements when city
// preparation destroys wonders before removing the physical city itself.
func destroyWonderAt(s *State, index int, r *rules.RuntimeRules) error {
	if s == nil || index < 0 || index >= len(s.Wonders) {
		return ErrNativeSourceFrameUnavailable
	}
	wonder := s.Wonders[index]
	if wonder.Destroyed {
		return nil
	}
	if err := recordNativeGaiaWonderChange(s, wonder.OwnerID, wonder.ID, -1, r); err != nil {
		return err
	}
	s.Wonders[index].Destroyed = true
	return refreshLostWonderEffects(s, wonder, r)
}

func refreshLostWonderEffects(s *State, wonder Wonder, r *rules.RuntimeRules) error {
	if err := refreshWonderReadiness(s, wonder, r); err != nil {
		return err
	}
	if hasEffect(wonder.Effects, EffectIncreaseHP) {
		for _, p := range s.Players {
			if wonder.Scope == "global" || p.ID == wonder.OwnerID {
				if err := refreshNativeUnitHealthMaximums(s, p.ID, r); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// Reprice existing forces when a support wonder changes. The current cost is
// for all supported physical units, including embarked passengers.
func refreshWonderReadiness(s *State, w Wonder, r *rules.RuntimeRules) error {
	if !nativeMaterialEnabled(r) || !hasEffect(w.Effects, EffectReduceReadinessCost) {
		return nil
	}
	for _, p := range s.Players {
		if p.ID != w.OwnerID && w.Scope != "global" {
			continue
		}
		ledger, ready, _, err := nativeMaterialForActor(*s, p.ID)
		if err != nil {
			return err
		}
		ids, err := SourceActorUnitRoster(*s, p.ID)
		if err != nil {
			return err
		}
		total := 0.0
		for _, id := range ids {
			u, ok := unitByID(*s, id)
			if !ok {
				return ErrNativeEconomyUnavailable
			}
			cost, err := nativeSupportCost(*s, *u, ready.Level, r)
			if err != nil {
				return err
			}
			total += cost
		}
		if !finiteNativeMaterial(total) || total < 0 {
			return ErrNativeEconomyUnavailable
		}
		ledger.Cost = total
	}
	return nil
}
