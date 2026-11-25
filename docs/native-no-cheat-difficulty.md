# Selected native no-cheat difficulty

New games explicitly started with `OPEN_CTP_RULES_MODE=retail` and
`OPEN_CTP_NATIVE_PROFILE=source-v1` pin `native_difficulty_policy.version =
ctp2-native-no-cheat-difficulty-v1`. This is a mechanics policy, not evidence
that the entire retail AI is implemented or cheat-free. The pin, not a process
environment variable, controls the ongoing rules. Existing classic and older
native pins remain unmodified. A requested native profile cannot select the
synthetic default when retail mode is absent.

## Audit and execution boundary

Source paths below are relative to `ctp2/ctp2_source_code/ctp2_code`.

| Source | Selected behavior |
| --- | --- |
| `gs/gameobj/Player.cpp:421,461–466,502–550` and `gs/utility/gameinit.cpp:400–435`: neutral exploration, robot starter counts, gold/materials and advance caps/chances | The existing controller-neutral birth remains mandatory: common pinned DiffDB starting gold, zero public works, shared human-baseline starting-advance chances/caps and real RNG, no neutral exploration grant. The startup pin must match the ordinary land-settler record's physical stats; no separate starter movement, sight, fuel, health or combat bonus is admitted. |
| `gs/utility/gameinit.cpp:422`, `gs/world/wldgen.cpp:1671–1737`, `gs/world/WrlEnv.cpp:117–139`, `gs/database/ConstDB.cpp:1547`: weak-location score threshold, same-terrain cap, river/goods exceptions and Land bit | Keep compensation for every controller at a score **strictly below** the pinned threshold when the server start count is one. Keep explicit starter counts and the established minimum of one. Pin `Const.txt`'s actual `MAX_SAME_TILES`, use the raw Land bit (not the movement domain that also contains Mountain), and reject incomplete required score facts, not zero-score grants. The neighborhood is the server rectangular radius-two topology, with four corners excluded. The score is checked in signed 32-bit range. This is not original skew geometry, source continent-ranking reconstruction or legacy network-launch parity. |
| `gs/gameobj/Advances.cpp:800–822`, `bldque.cpp:966–1015`, `Player.cpp:2013–2026`, `gs/database/DiffDB.cpp:796–918`: AI rank-dependent science, production and gross-income economics; human-only science cost adjustment | Required controller-neutral costs keep base plus the ordinary per-discovery science handicap, exact ordinary production costs and actual net income for both controllers. Do not read foreign rank for these adjustments. Keep the source coefficients in the pin as data; do not apply them. `RELATIVE_AI_*_CHEAT_COEF` only had getters in the supplied source search, not another audited operative price adjustment. |
| `gs/gameobj/Diffcly.cpp:76–80`, `Happy.cpp:267–304`: separate human and AI capital-distance offsets | Neither controller gets its type-specific offset. The maintained actual path, government floor/cap/scaling, capital/first-city/no-capital cases and applicable wonder effect still apply. Missing path history remains unavailable. Previous native pins still use their captured human-baseline offset. |
| `gs/gameobj/CityData.cpp:4571–4612`: human food bonus adjusts `TurnsToNextPop`; actual `CalculateGrowthRate` at `1531–1580` does not read it | Do not turn a controller-specific projection expression into a free yield or stamp it into the shared growth authority. |
| `gs/gameobj/PlayHap.cpp:111–139`, `bldque.cpp:427–434,1554–1560`, `UnitData.cpp:1771–1790` | Do not transplant exempt robot military discontent, waived settler population/food, or any robot settle-movement waiver. The source settle profile switch actually returns failure in **all** insufficient-move branches; it changes notification, not success. Keep the ordinary shared government/settler/movement rules. |
| `gs/gameobj/UnitData.cpp:326–335,1967–1982,2105–2119` and source unit/turn records | The apparent robot vision bonuses are inside `#if 0`; do not activate them. Admission requires the existing source movement, health, vision, readiness and reset profiles, a complete unit cohort, and the existing bounded combat-script modifier-absence proof. This is not generic SLIC interpretation or a claim about every script. |

Shared riot, contentment, population, pollution, score/calendar/victory and
world-risk inputs are not neutralized. The separately versioned barbarian
spawn search and ordinary physical authorities are unchanged. No diplomacy,
Gaia, gateway, controller decision, or RNG algorithm is changed here.

## Source defects deliberately not reproduced

- `gameinit.cpp:369–375` dereferences `player_start_list[humanStart]` before
  testing `humanStart >= 0`. A search past all invalid entries can therefore
  read index `-1`. The selected server uses actual account-addressed spawns
  and validates the position; it does not emulate the single-human slot search.
- `gameinit.cpp:384–396` sends the displaced player's index to **1**, not
  the vacated index **0**. For example with valid `humanStart=2`, players 2
  and 3 both resolve to slot 1 while player 1 uses slot 2. The server does not
  apply a controller-specific permutation to its generated spawn roster.
- `DiffDB.cpp:821–831,862–872,903–913` has the same reversed named endpoint
  behavior in each ahead curve: at `MinAhead` the formula selects `MaxAhead`
  and at `MaxAhead` it heads toward `MinAhead`; the neighboring branches use
  `MinAhead` and `MaxAhead`, respectively. The resulting jumps are observable
  in the formula when the endpoint values differ, regardless of original
  intent. Selected native economics do not evaluate these curves; classic
  source pins keep their previously captured calculation.

These are static source findings, not original-binary reproductions. The
intentional controller-specific resource, price and awareness privileges in
AI-059 are policy exclusions, not all source defects.

## Evidence and limits

Focused tests cover profile selection/no fallback, canonical selector and
source admission (zero vs missing/ambiguous), cached ownership, classic rule
preservation, starter-override rejection, scored location compensation across
controller labels and a Mountain-only tile, and actual path/government bounds
without either capital-distance offset. No AI integration, gameplay E2E, live
activation, original-binary or vendor-certification checks are asserted.
