# Production owned rally-pass work

## What is implemented

The source-pure `RallyPass` now has a production owner-only wrapper, `OwnedRallyPass`, rather than requiring the earlier fixture-only opaque envelope.

`BeginOwnedRallyPass` binds the parent task, game/player/rule/catalog identity, original commitment order and exact own unit references. `NextOwnedRallyPassCommand` supplies current own observations, source permission/expense decisions and physical body outcomes. The existing ordinary goal-movement/garrison guard and reverse grouping body supply commands; the wrapper has no move, army, fuel, treasury or RNG authority.

Logical source slots are stable while physical armies change. A standalone target acquires an army only through the ordinary deterministic create-army command; reverse leave/join transfers physically merge the source. Only actual complete body membership proves that handoff. Saved merge receipts derive the new target alias/unit set and absorbed source slot from the immutable original bindings. Missing physical aliases are dead slots, not permission to guess a new alias from units which happen to survive elsewhere.

Movement progress records the actual affordable prefix endpoint and bound members. On resumption, each member must still belong to the bound physical mover, be owned/noncargo/on-world and actually occupy that endpoint. A runtime RED used genuine intervening ordinary disbanding to demonstrate that matching positions alone incorrectly proved success; membership validation fixes that. Rejected/queued/closed work cannot claim arrival. Already-moved bodies may finish a source attempt without claiming physical arrival; an exhausted incomplete pass remains IN_PROGRESS, not goal-ready.

## Persistence and resource graph

`rally_pass` is now a typed versioned canonical base64 component in the private controller root. It includes nested group/movement work; no separate nested `rally_group` reservation is needed or double-counted. The root's resource graph reserves all original member IDs and source/current/new-target aliases against independent transport/refuel/group/pass bodies, including partial grouping detachments. Completed source work can be cleared on the next real ordinary command/pass; active bodies cannot disappear.

`PrepareOwnedRallyPassCheckpoint` replays changed drafts through the SAME production observed coordinator, validating current births, immutable originals/policy/parent identity, exact child requests and proved merge transitions. Raw work-batch drafts use that domain contract AND compare the generated component header. A runtime RED caught nil-mission generation forgery which a valid opaque digest otherwise laundered. Tombstones retain generation; a later pass cannot resurrect old native action IDs even if the parent task name repeats. Original saved tasks are validated before any draft turn advance. All private work still uses the existing single accepted-command CAS; no bookkeeping command or independent save is added.

Each coordinator call reuses its current owned roster, rally geography planner and lazy goal movement planner across pure source steps. Neither aliased slot updates nor no-MP attempts rebuild map analysis per pair. Kernels continue to preserve source historical partner ties/list iteration; no canonical foreign intelligence or whole-map target search enters this wrapper.

## Source review correction

Rereading `CTPGoal::Execute_Task:825` exposed a bug in the preceding Go component: it treated a true expense gate as a successful no-rally skip. Native expense is checked BEFORE permission and fails even for an already-complete rally. New runtime RED fixtures prove failure and earlier-unknown gating; the component now follows that order. This was a Go port bug, not a defect attributed to the original CTP2 implementation. AI-040/041 safety exclusions remain unchanged.

## Verification

Two actual production cases use no fixture-only protocol key:

- Two existing armies: one ordinary two-cell move, then four reverse leave/join commands; no stale reciprocal undoes co-location.
- Standalone target: ordinary create-army plus four reverse leave/join commands, with a stable original logical slot and actual derived physical alias.

Every command reloads canonical state, rejects bad mechanics without work progress, rejects stale CAS, and resumes the production component. A real terminal pass persists source completion. Tombstone clear/generation advancement, raw rebinding/corrupt alias history/generation rejection, original-member reservation overlap, immutable outputs, cancellation and no-RNG mechanics are covered. Existing real garrison departure/transport/fuel/group tests remain required alongside these cases.

## Remaining full-controller requirements

This is NOT activation of the retail controller. Whole scheduler/goal/squad reconciliation, production active strategy/needed-strength/garrison-cache/event cadence and phase orchestration remain unchecked. Transport/space task bodies, retained movement-order ownership/abort policy, global squad/reset/recruitment cadence and all end-to-end task variants still need completion. [Versioned inherited per-pass execution flags](retail-ai-rally-execution-flags.md) now derive disabled slots from source attempts/group callbacks without resetting from MP or migrating old missing history. [Capacity-safe reverse prefixes](retail-ai-rally-capacity.md) now preserve actual source remainders and both live slot aliases, excluding the newly audited original AI-046 failed-insertion corruption; these are no longer discarded as unsupported full-cohort groups. Other known unsupported grouping bodies still terminate safely rather than falsely reporting completion. The full task work item stays open. Independent original-binary verification remains deferred.
