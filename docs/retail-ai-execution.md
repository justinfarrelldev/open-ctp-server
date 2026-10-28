# Resumable retail scheduler execution

`ai/retail.Schedule` adds an immutable execution **coordinator** for the released scheduler's Match_Resources loop. It shares preparation/commitment/satisfaction/rollback/demand operations with the allocation-only path. It yields a task before considering later plans, rather than allocating the whole pass up front.

This is **not the full running retail AI**. A task request is not an authoritative command. CTPGoal's complete rally/pathfinding/action bodies, target generation/reconciliation and governor/diplomacy orchestration remain to be integrated. A generic [command-coupled private-work boundary](retail-ai-durable-work.md) now exists, but no complete controller producer connects this scheduler to it. Existing live games and their heuristic driver are unchanged.

## Source-defined transitions

Reference root: `ctp2/ctp2_source_code/ctp2_code/`.

- `ai/strategy/scheduler/scheduler.cpp:Match_Resources`: commit current plan, execute if its goal has any agents, then handle result. Check total committed count at the next loop's top, not before the task that just recruited the last army.
- IN_PROGRESS and ALREADY_MOVED advance without releasing commitments.
- FAILED records current missing strength if its raw priority exceeds prior recorded demand, releases all matches' commitments for that goal and advances. Those armies can serve a later goal in the same pass.
- COMPLETE skips the consecutive current-goal block. Removal deletes all goal references without recording new force demand; nonremoval uses ordinary rollback/demand. Deleting old prefix entries preserves the next other goal's identity rather than trusting its old numeric index.
- NEEDS_TRANSPORT applies revised needed strength, recomputes existing transport bids, sorts only the unvisited tail and recruits new transport-class squads even if they do not satisfy the normal goal class mask. Existing references count as found even with BAD current bids; missing sparse transport bids are BAD, not stale prior values. No found transport follows failure rollback.
- `Add_New_Match_For_Goal_And_Squad`: new transport insertions precede equal values at the insertion cursor; this is distinct from stable sorting of existing matches. Source transport-result accumulation and pre-sort-tail cursor defects are explicitly mitigated in AI-011.
- Pass end releases exactly one highest raw-priority nonincremental undercommit, after its execution boundary. Incremental partial commitments remain.

Requests contain all committed goal armies in commitment order, not just the current squad's newly recruited army. They expose needed/current strength and executable/satisfaction flags for the task body, without a canonical world handle. Task bodies must still use authorized viewer facts and the ordinary command gateway; structural result validation cannot prove a future producer respects visibility.

## Checkpoint contract

Schema: `ctp2-2003-ai-scheduler-v1`. An explicit identity binds game, actor, turn, rules version/hash and original-AI catalog hash. Unknown versions/identities fail closed; no old save is silently migrated or opted into a new policy.

`Next` and `Resolve` return independently owned states; pending task IDs are stable across retries/restart. Exact repeated latest receipts are no-ops; conflicting/stale outcomes fail without changing prior state. Independent resumes can be used concurrently. No RNG, wall clock or IO is consumed by these transitions.

`EncodeSchedule`/`DecodeSchedule` use canonical bounded JSON (8 MiB), exact byte digests, strict unknown/trailing/noncanonical rejection and graph validation: budgets/closure, source priority bounds, ordinary-versus-transport classes, complete agent rosters, plan means, unique membership, cursor/terminal/pending-task consistency and receipt shape. Digests identify bytes, **not authenticity or permission**. Expected identity must be supplied by trusted game context. This component does not by itself make command execution and memory persistence atomic, establish original data provenance or validate a complete controller's restart/RNG protocol.

## TDD and review

Source-justified status/chronology, completion/remove, rollback/reassignment, transport, immutable ownership, repeated receipt, cancellation and checkpoint tests preceded the API (compile-time RED: `/tmp/ctp-retail-ai-execution-red.log`). Review caught accepted malformed strategy budgets, class incompatibility and out-of-source-range priority; each was demonstrated by a failing runtime case before correction (`/tmp/ctp-retail-ai-checkpoint-admission-red.log`). Additional review cases exercise dynamic insertion/removal reconstruction, existing BAD references, sorted-tail head movement and equal transport insertions.

These are direct source-derived kernel cases and restart invariants, not independently executed retail-game traces or complete policy acceptance. Review also corrected the earlier blanket pointer-tie claim: `scheduler_types.h` supplies a priority-only global operator<; interaction with std pair/greater on old compilers needs a binary trace. AI-009 now states the uncertainty and the explicit portable ordering rule rather than asserting all retail binaries used pointer order.
