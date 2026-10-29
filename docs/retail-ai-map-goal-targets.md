# Source map-goal target queue generation

`retail.GenerateMapGoalTargets` ports `CtpAi::{AddSettleTargets,AddExploreTargets,AddMiscMapTargets}` in their actual Settle -> Explore -> Misc call order. It emits new-goal **seeds**, not persistent goal IDs, admitted whole-controller memory, current goal validity or commands. City/army/random/event goal producers remain separate.

Inputs are pinned cell geometry/goal descriptors and active strategy GoalElements, complete own LIVE goal counts, complete monotonic OWN explored-cell knowledge, already source-selected settlement targets and sparse authorized positive misc observations. No canonical hidden cell, target pool, foreign own-goal census or controller type is available. A false misc flag is no contribution, not certification that no hidden live object exists. Memory-based sites/huts retain that label.

## Preserved native decisions

- Active strategy array order is retained within each family. Newly queued seeds do not change the supplied live counts before the later source prioritization phase.
- Settlement room is **raw MaxEval minus existing live type count, then truncation to signed32**, not scheduler per-city/floor/sint16 Limits arithmetic. Preserve negative/fractional in-range outcomes; nonfinite/out-of-range casts fail. Each settle type scans the same ordered target list, keeps only its land/water domains and stops at that raw room.
- Explore creates x-outer/y-inner public cell coordinates every5 cells, skipping own explored cells. Existing live goals of that type suppress regeneration; MaxEval is not an exploration-creation gate (later scheduler pruning is separate).
- Known own civilization0 suppresses explore/misc, not settle. This is an explicit own civilization fact, not hidden foreign AI/human-controller targeting.
- Misc uses sparse positive observed facts in the same x/y order rather than traversing hidden map area. Existing type goals suppress regeneration. With both target bits/facts, source choke then hut branches remain separate seeds.
- **AI-031:** a hut is added only to a GoodyHut-enabled goal, never an unrelated choke-only goal. No unseen global huts are consulted.

Geometry, source names/types/counts, active closure/duplicates, finite rooms/scores and positions are validated. Output and decision work are bounded; cancellation is checked during admission and generation, including selected-site traversal and nonmatching active entries. Sparse sorting/outputs own their values and do not mutate caller arrays.

## Evidence

Missing-API RED `/tmp/ctp-retail-ai-map-goal-targets-red.log`; genuine mid-admission cancellation RED `...-cancel-red.log`; GREEN/review `...-green.log`, `...-review.log`. Literal cases: land MaxEval2.9/live1 -> one land seed despite PerCity; sea1.9 -> one sea seed, each preserving native target/type order.11x6 explore geometry emits(0,5),(5,0),(10,0),(10,5) after own(0,0)/(5,5) exploration. Misc choke/hut filtering preserves the actual family's sparse x/y order and memory labels. Mixed type emits settle, explore, choke, hut without pending seeds changing live counts. One-million-cell geometry with2 known huts uses exactly7 declared decision-work steps, independent of hidden map-cell traversal; this is component scaling, not whole-turn acceptance.

Authoritative actor-bound fact production (including available/unavailable choke knowledge and source civilization identity), city/army/random/history goals, complete actor-event target lifecycle (map creation sequence/IDs/settlement duplicate merge now have a [private component](retail-ai-goal-memory.md)), source priority/bid/strength/rally, ordinary task commands/transport/air/special/space, whole-controller cadence/activation and whole-game/huge-map/restart acceptance remain unfinished. No independent original-binary verification is claimed.
