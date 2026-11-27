# Locked FIFO slot admission

- [x] Audit the root-admission change and inspect PG97 stacks after Map: 95 closed-dispatch sweeps (31 references, 27 completions, 25 frame/ordinal, 12 entry).
- [x] Exercise foreign physical, hidden history, stale origin and partial slot refusal against full validation.
- [x] Reuse slot-work checks only inside admitted, detached FIFO handlers. Keep external checks, callbacks and publication order.
- [x] Count remaining slot calls and compare both actor submissions and four ordered SQL histories.

The admitted image belongs to a single locked actor writer. Detached reads recheck ownership at use; root/writer replacement or escape disables the scope. Unlisted FIFO events retain exact frontier comparison. Dirty work runs against the actual state, not its comparison projection. The cold scheduler still establishes ordering of shared envelope, births, per-slot work and goal joins. No game mechanics, public callbacks or persistence changes.

Controls: same-revision hidden history, private retained rows, foreign army membership, changed participant/foreign combat dependencies, dispatch rebind and unknown FIFO event. Red/green logs and PG artifacts live under the common git directory, `verification/huge-seven/held-fifo-writer/`.

PG16, independent restores of the established 9,800-cell rev97 fixture:

| Actor | Total slot calls, before → after | Remaining cold + closed + writer slots | Archived matching-pass visits, before → after |
|---|---:|---:|---:|
| account-13 | 3,954 → 3,479 | 91×32 + 56×9 + 63 | 1,435 → 1,129 |
| account-14 | 3,921 → 3,446 | 90×32 + 56×9 + 62 | 1,619 → 1,270 |

First actor's remaining closed sweeps: 12 reference, 13 completion, 21 frame/ordinal, 10 FIFO entry. Historical Sort replay counts stayed 3/2 respectively. Both actors submitted two social policies, a move and a pass. All eight submission hashes, canonical readbacks at 101/105, SQL statement counts (31/30), and ordered full-row digests matched the saved `e1069bbc` control. Late revision-99 suffix rejection recovered just one policy at revision 98; its 98 receipts, 99 events, 99 outbox entries and 13 exploration rows matched the independent rejection control. No elapsed-time claim.

Reproduce from the checkout with `D=$(git rev-parse --path-format=absolute --git-common-dir)/verification/huge-seven/held-fifo-writer` and `S=$(git rev-parse --short HEAD)`:

- `bash "$D/run.sh" "accepted-$S" && python3 "$D/compare-actors.py" "$D/baseline" "$D/accepted-$S"`
- `CTP_AI97_FIXTURE="$D/../established-ai" REFUSAL_BASE="$D/../actor-tile-scope-fix/after/pg97-reject" bash "$D/refusal-parity.sh" "$D/refused-$S" prefix reject` (same rejection injector and SQL checks as `tools/verification/native-source-prefix.sh`, without that older lane's prefix-trace assertions).

Root-admission audit (`7d2fc09e`): no new defect found. The earlier sorted-army membership counterexample is covered by `TestPublishedBatchSnapshotRejectsNormalizedArmyMembership`; an unequal normalized image does not inherit the input's admission. No root-admission changes in this lane.

Review `8841d226`:

- [x] Bound the foreign combat cursor dependency scan without changing ordered errors.
- [x] Certify a valid foreign casualty, change only the attacker's cursor, and compare warm refusal with cold validation.

The classifier skips slots already dirty from changed actors, Work, clock, or a missing certificate. It marks a remaining over-limit history for ordered replay instead of walking it or reporting an error early. `TestCombatCursorSlotsDefersOversizedDeathsInOrder` exercises the exact limit, one over it, and a distinct earlier slot error. The casualty fixture retains a dead new squad before actual removal, matching `Scheduler::Process_Squad_Changes` (retail `scheduler.cpp:364`). Its attacker and owner remain independently valid after the attacker's round changes.

Evidence: `$D/review-8841d226/{red,foreign-red,green}.log`. Before the bound the oversized slot was omitted (`0x1`); with foreign propagation removed the warm reader returned nil while the cold reader refused. Final focused run: `CTP_ESTABLISHED_MOVE_CAPTURE="$D/../established-ai/state97.json" go test -p 3 ./internal/gameplay/engine -run '^Test(CombatCursorSlots|SlotCertificate|FIFOTrialSlots|SlotClock)' -count=1 -v` passed, including the capture-backed control. Export the shared `verification/go-quota/bin` first on `PATH` for every Go invocation.

Economic policy ingress:

- [x] Attribute actual cold sweeps in both saved `accepted-ab0dd6e3` windows to the immediate validation family and caller.
- [x] Consume the raw, locked dispatcher read at readiness and slider policy entry only, before any policy factory.
- [x] Exercise valid, borrowed-poll, changed foreign Work, and post-factory reads; compare measured slot visits and published SQL on both actors.

`CurrentNativeSourceCallbackReference` accounted for 39 of 91 and 40 of 90 cold sweeps in the saved PG97 actor windows. Raw turn validation (26/26) and whole-state validation (17/15) were the next largest families. The ten economic reference opens per actor split into five inside `runInlineAtPrefix` (four slider, one readiness), two ordinary body advances, two continuation checks and one post-body slider probe. Only the first five are owned pre-factory dispatch reads. No admission is installed on the economic handler session; it checks its ordinary diplomatic/participant prerequisites before calling policy. The public reference API, callbacks after a factory, and actor savepoints are unchanged.

PG16 independent restore, comparing `accepted-ab0dd6e3` with `economic-policy-entry/counted`:

| Actor | Cold sweeps | Current reference cold sweeps | Total slot work calls | Archived pass visits |
|---|---:|---:|---:|---:|
| account-13 | 91 → 86 | 39 → 34 | 3,479 → 3,346 | 1,129 → 1,115 |
| account-14 | 90 → 85 | 40 → 35 | 3,446 → 3,313 | 1,270 → 1,254 |

Per actor, five full sweeps disappeared; three additional 9-slot closed scans leave a net reduction of 133 slot work calls. The five post-body/public reads stayed cold. Historical Sort replay stayed at 3/2. All eight submitted body hashes and both readback SHA-256s matched (rev101 `41d0d85a3cf9269386b05953ada2398315b6e6baa63f139a891304b7541bf0e7`; rev105 `7d1d21dfe1f34d68b33a83940701f3555a23a3d560bd5520158d6842bf737179`). SQL counts stayed 31/30. The ordered digests matched byte-for-byte for 105 receipts, 106 events, 106 outbox entries and 15 exploration rows. These are call counts, not an elapsed-time claim.

Reproduce with the quota wrapper on PATH: `bash "$D/run.sh" economic-policy-entry/counted && python3 "$D/compare-actors.py" "$D/accepted-ab0dd6e3" "$D/economic-policy-entry/counted"`. See `$D/economic-policy-entry/{red,green,compare}.log` and `origins.txt`, plus the saved baseline attribution at `$D/review-8841d226/cold-reference-inventory.txt`. The red control found the unconsumed input at all three factory entries. The green capture controls require exact callback parity, same-revision foreign Work refusal after factory escape, and a mutating borrowed poll switching back to background.

Focused race evidence (`$D/economic-policy-entry/race.log`): both combat P2 controls and the economic policy factory/poll controls passed with `CTP_ECONOMIC_FRAME_CAPTURES="$D/../slider-frames-ai97" go test -p 3 -race ./internal/gameplay/engine -run '^Test(CapturedEconomicPolicy|SlotCertificatesFollowForeignCombatCursor|CombatCursorSlots)' -count=1 -v`.
