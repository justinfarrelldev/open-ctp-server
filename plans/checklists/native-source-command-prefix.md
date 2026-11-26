# Native planner → locked command: deterministic prefix only

- [x] Red on the real cold PG16 four-command game-771 rev97 batch: prior execution repeated `begin-all-cities`. Red engine test: missing prefix implementation.
- [x] Read planner retains exact, detached before/after states of a closed sequence of FIFO handlers. Stop **before event entry** for anything not classified. No chooser, locked factory, external source, post-body execution or policy admission in that sequence. No change to original handlers or source queue order (`PlayerEvent.cpp:770–782`). A pending private scheduler writer is not serializable; decline that boundary.
- [x] Service consumes the hint with the original single-use submission read. After service visibility update, original Apply validation, evidence/old-work CAS, canonical clone and dispatcher ingress, compare complete world (including fog, RNG, revision, event sequence), runtime and command/work. Both contexts must be the immutable Background. Replay all misses normally. The locked factory and all suffix work run in both paths; the transaction/persistence/rollback code is untouched.
- [x] Regression controls: stale/foreign/consumed read, differing fog, signed-zero world value, RNG, rules, command, actor, work and context. Actual rev97 changed-fog upgrade and deliberately rejecting **nonidentical** locked policy factory see the same first callback/world/error as cold Apply. Stale work CAS rejects before that factory. No testing error is converted to acceptance.
- [x] Differential PG16: fresh restore per run, fixed-clock probe, 9,800 cells, expected `set-social-policy`, `set-social-policy`, `move-unit`, `pass`; identical rev101 canonical SHA-256 `41d0d85a3cf9269386b05953ada2398315b6e6baa63f139a891304b7541bf0e7`. Ordered row digests matched for receipts, events, outbox and exploration. Cold and prefix runs; **57 → 36 execution callback-loop entries** (read-plan counts unchanged). At rev97 the first two entries through Strengths are not replayed; at rev99 the 19 through BeginGovernment are not replayed. Rev98 and rev100 run normally.
- [x] Injected a rejection into the third **locked** factory only, after two speculative successes. Both cold and continuation roll back the batch and readmit exactly one original social-policy command; rev98 hash `bcca6082065ba8320fb4439d148c9c6459bba797180231d6c65ea4c7fa015949` and all four ordered SQL evidence sets agree.
- [x] Refactor/self-review: no world pointer or hash grants permission; no nested/resumed source session may inherit this optimization. Optional copy/representational differences are misses, not new first errors. No source or final policy decision is cached across a transaction. Reviewer gate remains external.

## Reproduce

Set `CTP_AI97_FIXTURE` to `.git/verification/huge-seven/established-ai` (the retained dump and standalone Go probe), and `CTPCLIENT` to the installed game. Run the following in the worktree:

```
bash tools/verification/native-source-prefix.sh /tmp/ai97-cold cold
bash tools/verification/native-source-prefix.sh /tmp/ai97-prefix prefix
for f in /tmp/ai97-cold/*.rows; do cmp "$f" "/tmp/ai97-prefix/${f##*/}"; done
CTP_NATIVE_BATCH_CAPTURE="$CTP_AI97_FIXTURE/state97.json" go test ./internal/gameplay/{engine,service} -run 'Test(NativeCommandPrefix|CapturedCommandPrefix|BatchSubmissionTakesOriginalOnce|CapturedNativeBatchSubmissionRead)' -count=1
```

A final `reject` argument runs the late factory control instead. Artifacts: `.git/verification/huge-seven/command-prefix/{final-cold,final-prefix,late-cold,late-prefix}`. The final cold/continuation Drive wall times were **19.95 / 22.34 s** on a shared host; sampled cumulative Apply CPU **5.69 / 4.85 s**, prepare CPU **3.85 / 4.28 s**. Earlier alternating runs (before signed-zero hardening) varied from 17.43 to 37.14 s. This does **not** establish a whole-batch wall speedup, much less an order of magnitude. The 21 fewer execution callback entries are reproducible. The count is of outer dispatcher iterations, not individual inner GEVs or SQL operations. Full-state ownership and exact comparisons, both policy sides, suffix work, projection and DB publication remain substantial.
