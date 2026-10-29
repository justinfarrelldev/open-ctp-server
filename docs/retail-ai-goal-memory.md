# Actor-bound source goal queues, merge and ordinary work checkpoints

`GoalMemory` provides versioned game/actor/rules/catalog-bound **map-goal component** memory: immutable target references, portable creation IDs/sequences, native per-type live lists and a distinct pending new-goal callback queue. It does not reconstruct pre-activation goal history or implement a complete controller/target lifecycle.

## Source creation and merge

Read `Scheduler::Prioritize_Goals` initial new-goal loop and `CTPGoal::operator==`. `NewGoalMemory` establishes an explicit same-input source-boundary baseline. `QueueMapGoals` validates pinned definition/family/current geometry and assigns monotonically increasing `retail-goal-N` IDs without RNG/global-ID authority. Pending additions do not change live counts. Arrays are owned; rejected transitions consume nothing.

`MergePendingGoals` appends source new objects to per-type lists and preserves existing within-type order. Only definitions with settlement bits remove equality duplicates, including against existing live targets; other families retain distinct callback objects. Settlement equality uses definition/actor/reference/position, not seed origin or memory labels. IDs consumed by discarded new objects are not reused. Stable native type ordering plus explicit sequences replace unsafe/compiler-dependent pointer ties (AI-009); no erased iterator/deallocation is ported (AI-028).

Current v1 target-reference admission supports the implemented map families and requires known in-bounds public positions; city/army target APIs/current fact refresh/removal/prioritization remain unfinished. Unknown legacy positions/references are not coerced into a valid map origin. Source counts/priority stages and canonical ordinary legality remain separate.

## Codecs and progress

Bounded canonical SHA256 codecs validate schema/identity/policies, pinned geometry, source definition/type order, exact ID/sequence correspondence, uniqueness, pending creation order, per-type live order and no live duplicate settlement targets. Unknown/trailing/noncanonical/corrupt/oversized/foreign state fails. No digest is authentication or proof of authorized fact derivation.

Common `ControllerIdentity` preserves the existing SettlementIdentity wire layout via an alias; existing snapshot/event memory schema/bytes and behavior remain unchanged. Shared strict component JSON/root work helpers preserve unrelated fields and exact large-number lexemes. Independently owned component bytes/digest are embedded as base64 under actor-only `goal_roster`, beside existing settlement history rather than a second store.

`GoalMemoryFromWork` reads only this actor's admitted component. `PrepareGoalMemoryCheckpoint` returns the ordinary expected-sequence/hash work transition. Goal source counters/revision/turn cannot rewind; existing map goal IDs cannot change definition/target or return from live to pending; removed/discarded IDs cannot resurrect under an already-consumed sequence. Loaded component facts cannot postdate the ordinary work envelope's saved turn; the shared guard also protects settlement history. Current source valid removals can discard references without reclaiming IDs. Complete whole-controller graph/phase/fact validation remains separate.

The transition commits only with an accepted ordinary authoritative command. A real engine.Apply test rejects invalid mechanics/stale CAS, accepts a standard noop fixture with no RNG use, canonicalizes/reloads the aggregate and restores the exact pending goal queue. The noop is an authority-boundary test, not the production source action loop: pure planning transitions should batch into the next real source action/pass rather than create endless bookkeeping events.

## Evidence and limits

Missing-API REDs `/tmp/ctp-retail-ai-goal-memory-red.log`, `...-goal-checkpoint-red.log`; genuine live settlement-duplicate graph admission RED `...-goal-memory-live-dedup-red.log` and saved-work/component-turn admission RED `...-goal-checkpoint-turn-red.log`. GREEN/review `/tmp/ctp-retail-ai-{goal-memory-green,goal-memory-review,goal-checkpoint-green,goal-checkpoint-command,goal-memory-ai-review}.log`.

Literal source fixture game44/actor own/turn12/revision1 and pinned goal/order catalog, map12x12. Queue settle1/explore2/equal-settle3/equal-explore4, checkpoint before merge, then retain live IDs1,2,4 while LastSequence remains4; mixed input explore1/settle2/explore3 becomes native live type-list order2,1,3 without reordering within a type. Foreign identity/substituted pins/geometry/stale frontiers are rejected. Tests verify target family checks, counter exhaustion, canonical source order, private root large-integer preservation, monotone checkpoints, no target rebinding/resurrected discarded IDs and ordinary-command retry/restart authority. Settlement component regression suites remain green after the shared codec/root refactor.

Full authorized actor event history/producers, city/army/random goal memory, source current invalidity/completion/removal/prioritization and resource/bid/task lifecycle, whole-controller typed phases, strategic/diplomatic/governor cadence, command execution/activation and whole-game/huge-map acceptance remain required. This is component integration, not completed retail parity or independent executable verification.
