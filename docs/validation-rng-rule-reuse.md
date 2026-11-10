# RNG policy reuse inside one state validation

`ValidateState` already owns an exact-pin `stateValidationRules` preparation for its read-only child validators. Its final shared-RNG check previously unmarshaled the complete rule declaration again merely to read `random_policy`.

The new private `validateRetailRandomStatePrepared` reuses that graph only if it was successfully loaded in this invocation and the exact rules version/hash/bytes and compiled content hash still match. It never compiles earlier, changes first-error ordering, stores a decision or survives a validation boundary. Nil, unloaded, failed or mismatched preparations take the original standalone JSON decoder. There are no borrowed callbacks inside this pure validation invocation; inputs remain immutable for its duration, as for the existing prepared validators.

`validateRetailRandomState` keeps the original standalone behavior. Its optional internal rules argument only supplies the already-admitted policy string. Missing selected generators, barbarian requirements and the entire retained generator's version/buffer/index checks are unchanged. It does not draw RNG, repair state, grant source/body/work-CAS/factory permission or remove Apply's mandatory second post-verifier validation.

## Tests

Allocation RED9>1 becomes GREEN1 with the same budget. The synthetic declared source-RNG model is compiled from actual canonical rule definitions; it is not a preceding native year/Driver history. Exact frozen standalone results/errors cover valid/missing/invalid generators, legacy/malformed/null/folded/duplicate JSON policies, failed/unloaded/mismatched preparations and no generator mutation. An actual AI evidence verifier corrupts the borrowed RNG after the first validation; the real Apply call still rejects at fresh second admission with no body/events/work prefix.

Same-invocation component benchmark normal: original full JSON15.45–17.59µs/368B/9alloc versus81.9–84.1ns/16B/1alloc. Race: original184.7–193.9µs/9alloc versus674.7–823.5ns/1alloc. These are component measurements, not general whole-request/turn/full-game speedups.

The exact565-production-file candidate passes45 focused engine/114 named races,551 AI normal tests,222 visibility/788 named races,49 service history/receipt/replay/actualSQL/99 named races, source RNG core races, full real standard vet/build and both published/working freeze checks. Source-reading tests use exact Git-blob source, not mixed working files. Both original and RNG-specific hostile verifier races pass on the candidate.

The UNCHANGED2,050-negotiation race case passes in three separate fresh candidate runs:44.29s,43.51s,43.94s under the original45s internal/55s wall limits. Prior candidate timeouts remain retained; margins are still limited and these passes are not whole9,800-cell/turn/default/full-game acceptance. An initial incorrect binary path is retained as an uncredited setup failure, not a test result. Source authority, histories and assertions were not weakened.

Evidence: `.git/verification/validation-rng-rule-reuse/`. Atomic normal-hook publication `debb58cdaba90893dacb66bcd67b571f5840e49a` succeeded: nine scoped paths,3,184 unrelated staged entries/3,815 working hashes preserved, all other staged engine changes reverse-verified exact. Published/index/working production scopes remain565/573/733; no native cohort or whole-AI publication is claimed. Complete AI parity, native/default/AI Driver/full-game and9,800-cell whole-request/turn gates remain separate. No original CTP2 bug count changes, deadline increases, shortened journals, skipped admission or weaker assertions are allowed.
