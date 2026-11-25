package rules

// CachedBattleStatsVersion selects DB FillFrom values, not dynamic pair/SLIC
// modifiers. Old omitted pins and unverified retail startup remain unselected.
const CachedBattleStatsVersion = "ctp2-db-cached-battle-stats-v1"

const PairBattleStatsVersion = "ctp2-source-pair-battle-stats-v1"
