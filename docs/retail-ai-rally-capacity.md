# Capacity-safe native grouping: AI-046

## Source finding and excluded behavior

`CTPAgent::Group_With:656` schedules every second-army unit in reverse order. `ArmyGroupUnitOrderEvent:193` -> `ArmyData::AddOrders:4585` -> `ExecuteOrders:4751` -> `GroupUnit:812` does not capacity-qualify these requests. `UnitData::ChangeArmy:5316` removes old membership, assigns the new army, and ignores `ArmyData::Insert:446` returning FALSE once12 members exist. A past-capacity request can therefore assert/orphan the reference rather than producing a safe remaining source. This call-chain finding is conditional on that overflowing request; it is not an independently executed original trace or a claim that every ordinary retail movement creates overflowing cells.

The chosen exclusion is recorded in `RETAIL_CTP2_AI_FLAWS.md` as AI-046. Never reproduce the remove-before-failed-insertion corruption.

## Corrected body contract

The immutable body records only the **fitting reverse prefix** as transfers. Source members beyond that prefix are retained in `SourceRemainder`, in original source order. Those units must remain attached to their original source army/standalone identity, at the original tile, owned, alive and noncargo/on-world throughout the body. Every reference is checked before emitting the next ordinary leave or join. They are reserved against unrelated task bodies too. A full target fits no transfers and emits no bookkeeping command.

This adds no AI-only stack capacity, free movement, resources or private army authority. Shared ordinary mechanics still apply/reject every command. Capacity changes or invalidated members fail the body safely; accepted earlier physical transfers are real and are never rolled back by AI memory.

The source-pure pass now proves target count `A+min(12-A,B)` AND either actual source death when no members remain or an actual live source of size `B-min(12-A,B)` at the same position. Source absence is not guessed. The owned pass's merge history derives both resulting logical slots; a surviving remainder is not marked absorbed. Historical next-primary iteration is retained, so that remaining source can have its own later source turn. An exhausted incomplete pass stays IN_PROGRESS, never goal-ready.

A review runtime RED found that a failed partial body revalidated the original target as if accepted earlier joins had not happened. Terminal pass receipts now short-circuit that obsolete physical expectation and remain readable/clearable. This was a Go wrapper bug, not attributed to original CTP2. Unfinished bodies still require full current physical checks.

## Source-backed acceptance

- All144 target/source counts1..12 pin exact reverse-prefix order and retained-source order.
- Real11+3 grouping transfers only `b-02` via ordinary leave/join. Target12/source2 membership survives each command's canonical restart; bad mechanics and stale CAS advance neither work nor resources.
- A full12-unit target issues no detach/join/noop and preserves both source units.
- Production pass11+3 executes22 ordinary commands, and12+2 executes20: the initial full target performs a pure zero-transfer source attempt, then the historical second primary safely takes its own fitting reverse prefix. Both finish with actual A2/B12, all14 unique units referenced, two live logical slots, no fabricated completion and a terminal ordinary pass carrying saved IN_PROGRESS work.
- A real intervening ordinary departure invalidates a protected remainder AFTER one selected unit joined the target. The task fails without undoing accepted mechanics, survives domain validation/restart and can release its original reservations.
- Existing no-RNG sources, member/position proofs, root-domain/raw-draft/header/generation tests, garrison guards and ordinary authority regressions remain active. Empty remainder is omitted, preserving prior non-overflow task bytes and old pin semantics.

Scope: this closes the audited capacity body/remainder correction, not the entire goal/squad/scheduler/controller lifecycle. [Inherited per-pass execution state](retail-ai-rally-execution-flags.md) is now implemented; full source squad/reset/recruitment/order ownership cadence, space/transport variants and activated policy remain under their unchecked broad requirements. Independent original-binary verification remains deferred.
