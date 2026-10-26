package rules

import (
	"fmt"
	"strings"
)

const MaxLeaderNameRunes = 128

// An empty name means use the civilization default on NEW game creation. It is
// never inferred from account identity or game title, nor backfilled into saves.
func NormalizeLeaderName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name != "" && !validCityDisplayName(name) {
		return "", fmt.Errorf("leader_name must be a single-line UTF-8 name of at most %d characters", MaxLeaderNameRunes)
	}
	return name, nil
}
