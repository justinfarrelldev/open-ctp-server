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
