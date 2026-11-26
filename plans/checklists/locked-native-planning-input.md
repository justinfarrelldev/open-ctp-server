# Locked native turn: planning vs. submission

- [x] Attribute read-plan and live-submit stacks separately.
- [x] Test whether a locked CAS identity suffices to reuse an observer projection.
- [x] Check original work, cancellation, privacy, source body rejection and SQL rollback.
- [x] Keep the live submission and its pre-command sight, work CAS, source policy, RNG and receipt path unchanged.

## r27 evidence

`go tool pprof -top -cum -focus=PrepareNativeParticipantSource` and the same command with `-focus=ApplyContext` on `/tmp/ctp470-run.9hMpSE/cpu.pprof-after-r27` (95.91 CPU seconds). Inclusive samples, not additive costs or predicted savings:

| Frame | Under prepare | Under apply |
| --- | ---: | ---: |
| native source dispatcher `runInline` | 24.61s | 38.22s |
| `participantInputFromSnapshot` | 1.80s | 2.24s |
| `ProjectContextWithControllerRules` | 1.23s | 1.65s |
| `retail.DecodeSchedule` | 1.47s | 2.78s |

`pprof -list 'ControllerInput$'` places another 1.04s in projecting the stopped speculative snapshot **after** prepare and 1.86s in `readAIState` **before** prepare. In the unfiltered profile `aiCommandBatch.readOwned` costs 3.60s for *all* readers together. The ordinary actor work decoder `controllerWorkRoot` has no sampled frames here. Do not attribute the scheduler checkpoint decode cost to gateway AI work JSON.

## Decisions

* **Do not cache planning projections for submission.** `executeControllerCommand` runs `visibility.Update` on the live old state before source execution. `ControllerInput` does not. `TestNativePlanningAndExecutionVisibilityAtSameFrontier` models identical sight movement on both trials with initially empty memory. The same identity, revision, sequence, work and final scout position project one tile on the planning side and two (including the remembered forest) on the execution side. This is a projector counterexample, not a claim about how often r27 encounters missing memory.
* **Do not lend `batch.next` to private readers.** `CloneCanonicalState` guards denied trials, validates, copies and normalizes. `PrepareNativeParticipantSource` also needs a separate owned trial while its factory checks the original work. A borrowed snapshot is not interchangeable with either owned graph. A future planner-specific owned-root API could remove redundant copying only with independently bound original CAS roots and proof of canonicalization, rollback and denied-trial parity.
* **Measure exact checkpoint recurrence in the scheduler lane.** `nativeSourceMatchingSchedule` validates the reference and decodes bytes plus digest and expected identity. `DecodeSchedule` already clones cached checkpoints for eligible background calls; live contexts run cancellable validation. The profile establishes cost in both paths, not byte equality or a hit rate. Instrument repeated **exact** checkpoint inputs before adding any typed reuse; never cache the advanced matching state, command or RNG. The original `Scheduler::Match_Resources` (`ctp2_code/ai/strategy/scheduler/scheduler.cpp`) commits agents and can execute tasks: matching itself is not a pure observer.
* **No speedup claimed.** These findings rule out a revision-keyed gateway cache; no production code was changed. The 1.04s final projection is a smaller read-only opportunity if the engine can explicitly attest that the last observer snapshot is the exact returned stop (including quiescent/no-admission handling).

## Validation

The equality hypothesis failed with `1 planning tiles, 2 execution tiles`. The retained regression checks the actual remembered terrain instead. The existing actor-private work, canceled input, batch ownership and foreign snapshot tests passed. `TestNativeParticipantProgressActualTEMPPostgresCASRollbackRestartAndReceipt` ran (not skipped) with a disposable PostgreSQL 16 database and original retail data: substituted body rejected, late outbox failure left all artifacts and canonical state unchanged, original CAS replay/restart remained exact.
