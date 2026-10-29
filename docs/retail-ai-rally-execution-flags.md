# Native per-pass rally execution flags

## Source contract

`Agent::Set_Can_Be_Executed`, `CTPGoal::FollowPathToTask:1656/1740`, `GotoGoalTaskSolution:2004/2189` and `CTPAgent::Group_With:656/673` distinguish source executability from actual remaining movement points. A successful Goto body disables its actor; Group_With disables the SECOND logical actor, not the target. Group selection/grouping itself does not test that flag. No physical MP refresh or canonical regrouping implicitly enables the logical source slot inside the same scheduler pass.

`BeginOwnedRallyPassWithExecution` now requires an exact own commitment-to-executable map; missing/foreign entries error rather than defaulting ready. The existing convenience constructor is explicitly a RESET-execution boundary, never a within-pass reset API. Full scheduler orchestration must supply inherited source facts through the explicit API.

New tasks opt into `ctp2-source-rally-execution-v1`. Original inherited flags, actual successful move-body attempts, and completed grouping receipts DERIVE current disabled slots. They are not independent mutable flags or gameplay resources. Actor movement is suppressed even with MP left; a still-executable reciprocal actor can act. Suppressed/zero-budget attempts are source control-flow outcomes, never false physical arrival. Issued actual moves disable only after their canonical member/position proof; pending work reserves the actor until resolution. Group targets retain their previous flag, and the second slot is disabled even when capacity-safe grouping leaves it alive.

The existing ordinary route/fuel/garrison checks remain active. Source `FollowPathToTask` also writes the proposed garrison remainder before checking executability. That no-command debit is excluded under AI-042: suppressing the proposed move clears its cache update. A relevant own-city regression uses the actual guarded2/74 proposal, complete current land classification and a disabled actor; it emits no command or garrison deduction.

## Durability and compatibility

Changed work uses the same production source-replay/domain/CAS contract. Slot flags cannot be reset or invented through an opaque digest. Attempt identity, bounded serial/order, original source IDs, source-pair references and revision/geometry bounds are validated. Validation builds source-pair indexes once, rather than scanning the complete history for each attempt.

An actual affordable prefix can satisfy corrected RallyComplete before grouping. The pure protocol then discards its temporary current pair. A runtime RED caught the new decoder forgetting that terminal attempt binding; the final resolved source attempt now retains the terminal pair for prior primary/counter attempts. The accepted physical prefix, known filled intermediate cell, terminal completion and saved-work preparation are checked. The first test fixture incorrectly targeted an unenterable already-full cell; that fixture error was replaced with ten noncommitted OWN intermediate occupants and an enterable partial destination, not a production path permission change.

Legacy active tasks with omitted execution metadata keep it omitted and follow their prior untracked behavior until terminal clear. They are not certified as native execution-history evidence or automatically upgraded. Unknown versions and mid-task version rebinding error. New generations use the explicit feature version; no old canonical unit action histories, MP budgets, army references or rules pins are migrated.

## Verification and remaining scope

Missing-API RED -> GREEN covers inherited disabled-primary/ready-counter behavior and exact fact admission. Runtime RED -> GREEN covers source pair loss at real completed prefixes. Existing actual five-command move/create + reverse-group cases now assert the persisted actor/secondary/unchanged-target flags after every-command canonical reload. Source1..12 capacity histories and partial-failure cleanup remain covered. Ownership, cancellation, raw-flag forgery, unsupported versions, legacy omission/progress and active-version immutability stay checked.

This is per-pass task execution state, not full native scheduler/strategy/goal integration. Persistent global squads, reset/recruitment cadence, retained native destination/order ownership, transport/space bodies, full controller phase graph and activation remain under unchecked broad requirements. No independent retail binary trace is claimed; that verification remains deferred.
