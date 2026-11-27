# Bring the private command run to its matching policy boundary

- [x] Red on the established PG16 rev97 four-command replay: the old prefix repeated `finish-begin`, `ai-finish-begin-turn` and `consider-nuclear-war` on locked submission 99. The extended replay assertion failed even though the final hash matched.
- [x] Carry the original private FIFO through closed negotiation, governor, deferred Director dispatch, BeginScheduler and its actual ProcessMatches runs. Seal a detached world **before** calling the positive matching policy, after the clear-only path has declined. Only a continuation position crosses submission, not a task, factory, session, or write permission. `ctpai.cpp:796,867` queues ProcessMatches at the tail; handlers and insertion order are unchanged. Non-positive scheduler paths and the positive negotiation route stop recording.
- [x] Reuse the existing single-use service submission slot, visibility upgrade, original CAS and complete command/world/pin comparison. The actual projected chooser runs, and its result still traverses the original matching checks. Ordinary unrestricted choosers cannot opt in through `Sources`. Refactor shared result binding while retaining the original borrowed-session vs dispatcher input semantics.
- [x] Test the exact MatchResources world on wrong locked proposal, callback mutation and retry with the same hint, changed fog, borrowed and canceled contexts. Existing input/CAS and unrestricted callback controls remain. PG late mutation/rejection at the **third** locked chooser rolls back two earlier successes, then the driver readmits only the first social policy.

| Starting revision | Read iterations | Locked cold | Prior prefix | This prefix |
| --- | ---: | ---: | ---: | ---: |
| 97 (country/sliders) | 20 | 20 | 18 | 18 |
| 98 (slider search) | 1 | 1 | 1 | 1 |
| 99 (matched move) | 26 | 35 | 16 | 9 |
| 100 (pass) | 1 | 1 | 1 | 1 |

Two hits (97, 99), two ineligible submissions (98, 100). **57 → 36 → 29** locked outer iterations. Rev99 has no remaining duplicate pre-offer dispatcher entries: all nine locked entries are post-body. Rev97 still duplicates 18 entries starting at the first country chooser; 98 and 100 each duplicate one. These counts exclude work inside an outer iteration, such as the Director/Scheduler/ProcessMatches chain and factory projections; no scheduler validator or storage codec was changed.

Fresh restores with fixed clocks: social policy, social policy, move, pass; rev101 `41d0d85a3cf9269386b05953ada2398315b6e6baa63f139a891304b7541bf0e7`, identical ordered receipt/event/outbox/exploration rows. Late rejection: rev98 `bcca6082065ba8320fb4439d148c9c6459bba797180231d6c65ea4c7fa015949` and identical ordered rows. Cold/prior/new Drive elapsed **22.17/13.20/13.81 s**; sampled cumulative Apply CPU **5.11/2.90/2.67 s**, prepare CPU **3.09/2.64/3.04 s**. Single replay per measurement on a shared machine; fewer duplicate processes do **not** establish a speedup over the prior prefix. Copies and the remaining chooser-led runs matter.

Reproduce with `CTP_AI97_FIXTURE=$GIT_COMMON_DIR/verification/huge-seven/established-ai` and `CTPCLIENT` set to the installation. Run `bash tools/verification/native-source-prefix.sh <fresh-output-dir> <cold|prefix> <accept|reject>`, compare all four `*.rows` per outcome, and run `CTP_NATIVE_BATCH_CAPTURE="$CTP_AI97_FIXTURE/state97.json" go test ./internal/gameplay/{engine,service} -run 'Test(NativeCommandPrefix|CapturedCommandPrefix|BatchSubmissionTakesOriginalOnce|CapturedNativeBatchSubmissionRead)' -count=1`. Raw logs, row digests and profiles: `$GIT_COMMON_DIR/verification/huge-seven/command-matching-frontier/`.
