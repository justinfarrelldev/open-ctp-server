package engine

import "errors"

var errNativeWonderEffectUnavailable = errors.New("source owned-wonder effect unavailable")

// wonderutil_IsObsolete361 checks every EXISTING player's actual advances,
// including inactive retained player objects. This is ordinary mechanics, not
// intelligence; callers expose only the resulting owned wonder effect.
func nativeSourceWonderObsolete(state State, advances []string) (bool, error) {
	if len(advances) == 0 {
		return false, nil
	}
	for _, player := range state.Players {
		nationID := nationForPlayer(state, player.ID)
		found := false
		for _, nation := range state.Nations {
			if nation.ID != nationID {
				continue
			}
			found = true
			for _, known := range nation.Advances {
				for _, obsolete := range advances {
					if known == obsolete {
						return true, nil
					}
				}
			}
			break
		}
		if !found {
			return false, errNativeWonderEffectUnavailable
		}
	}
	return false, nil
}
