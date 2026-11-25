package engine

import (
	"fmt"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const nativeSourceInitialSquadBirthVersion = "ctp2-initial-squad-births-v1"

// Initial constructor observations survive replacement of current Work. They
// neither restore scheduler knowledge nor authorize matching/callback execution.
// Nil is legacy UNKNOWN; the genuine scheduler constructor owns an empty list.
type NativeSourceInitialSquadBirthArchive struct {
	Version string                   `json:"version"`
	Births  []NativeSourceSquadBirth `json:"births"`
}

func (p *NativeSourceInitialSquadBirthArchive) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceInitialSquadBirthArchive
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	if next.Version != nativeSourceInitialSquadBirthVersion || next.Births == nil || len(next.Births) > 4096 {
		return fmt.Errorf("invalid initial squad archive")
	}
	for _, birth := range next.Births {
		if birth.Callback != nil {
			return fmt.Errorf("live callback in initial squad archive")
		}
		if err := validateNativeSourceSquadBirth(birth); err != nil {
			return err
		}
	}
	*p = NativeSourceInitialSquadBirthArchive(next)
	return nil
}

func newNativeSourceInitialSquadBirthArchive() *NativeSourceInitialSquadBirthArchive {
	return &NativeSourceInitialSquadBirthArchive{Version: nativeSourceInitialSquadBirthVersion, Births: []NativeSourceSquadBirth{}}
}

func cloneNativeSourceInitialSquadBirthArchive(p *NativeSourceInitialSquadBirthArchive) *NativeSourceInitialSquadBirthArchive {
	if p == nil {
		return nil
	}
	next := *p
	if p.Births != nil {
		next.Births = make([]NativeSourceSquadBirth, len(p.Births))
		copy(next.Births, p.Births)
		for i := range next.Births {
			next.Births[i].Callback = copyMapValue(p.Births[i].Callback)
		}
	}
	return &next
}

// Current work may lose its entire history at an unjoined physical transition.
// When known, however, it must agree with the independent initial constructors.
func validateNativeInitialBirthWork(archive *NativeSourceInitialSquadBirthArchive, work *NativeSourceSchedulerWork) error {
	if work == nil {
		return nil
	}
	initial := make(map[string]NativeSourceSquadBirth)
	for _, birth := range work.SquadBirths {
		if birth.Callback != nil {
			continue
		}
		if _, exists := initial[birth.ArmyID]; exists {
			return fmt.Errorf("duplicate initial squad in current work")
		}
		initial[birth.ArmyID] = birth
	}
	for _, death := range work.AgentDeaths {
		birth := death.Birth
		if birth.Callback != nil {
			continue
		}
		// Until actual dead-squad removal, both records legitimately retain
		// the same birth. Only an identical record can overlap the two lists.
		if prior, exists := initial[birth.ArmyID]; exists && !reflect.DeepEqual(prior, birth) {
			return fmt.Errorf("initial retirement birth disagrees with current work")
		}
		initial[birth.ArmyID] = birth
	}
	if len(initial) != len(archive.Births) {
		return fmt.Errorf("current work lost initial constructor coverage")
	}
	for _, birth := range archive.Births {
		if prior, exists := initial[birth.ArmyID]; !exists || !reflect.DeepEqual(prior, birth) {
			return fmt.Errorf("current work initial constructor rebound")
		}
	}
	return nil
}

func validateNativeSourceInitialSquadBirths(state State, runtime *rules.RuntimeRules) error {
	seen := make(map[string]bool)
	for index, slot := range state.NativeSourceTurn.Scheduler.Slots {
		archive := slot.InitialSquadBirths
		if archive == nil {
			continue // Never hydrate historical UNKNOWN from available Work.
		}
		if archive.Version != nativeSourceInitialSquadBirthVersion || archive.Births == nil || len(archive.Births) > 4096 {
			return fmt.Errorf("invalid initial squad archive")
		}
		if len(archive.Births) != 0 {
			actor := ""
			for _, player := range state.Players {
				if player.NativeIndex != nil && *player.NativeIndex == index {
					actor = player.ID
					break
				}
			}
			genesis, err := nativeDiplomaticGenesisFor(state, actor, runtime)
			if err != nil || genesis == nil || genesis.BirthTurn != 1 || genesis.BirthRevision != 0 || genesis.BirthSequence != 0 {
				return fmt.Errorf("initial squad archive lost actual participant birth")
			}
			for _, birth := range archive.Births {
				if birth.Callback != nil || birth.NativeIdentityHash != genesis.NativeIdentityHash || seen[birth.ArmyID] {
					return fmt.Errorf("initial squad archive owner or uniqueness rebound")
				}
				if err := validateNativeSourceSquadBirth(birth); err != nil {
					return err
				}
				seen[birth.ArmyID] = true
			}
		}
		if err := validateNativeInitialBirthWork(archive, slot.Work); err != nil {
			return err
		}
	}
	return nil
}
