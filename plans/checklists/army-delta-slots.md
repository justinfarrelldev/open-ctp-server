# Army changes at scheduler certificate admission

- [x] Capture both actor windows from the rev97 PG16 restore (`27c1bfe4`). At each Army miss, compare the actual last private image with the actual input, not the active actor or revision.
- [x] Check the live joins and keep the entire ordered closed-slot scan on a different Army input. Only renewal of its private comparison image is cheaper.
- [x] Exercise single-row ownership on the captured EntrenchOrder, same-revision missing-normalized Work, multiple ordered failures, and unknown/compound writers. A mutant borrowing the changed Army instead of freezing it fails on its nested child.
- [x] Compare final selected calls, sweep/refresh work, PG hashes and ordered histories; run the focused race and late suffix refusal.

Both actors changed **one of nine Armies** at each of six frontiers. For account-13: `4013` resets `ExecutedThisTurn`; `4057` sets it and removes `NativeOrders`; `4062` restores known-empty orders; `4077` replaces the entrench producer/serial and clears the consumed order and child list; `4079` consumes the new order and records its child; `4082` consumes that child. Account-14 repeats those changes at `4179, 4223, 4228, 4243, 4245, 4248`. No change to Army ID, owner, member order or unit IDs in these 12 pairs. Other branches can change concurrently (including the scheduler and participant data). Retail `Orders.txt:86` names EntrenchOrder. These changes match the execution bit writes in `ArmyData.cpp:1059,4780` and the per-member AfterCurrent child in `ArmyData::Entrench`.

**Why no owner-only mask:** `validateArmyAgents` joins live armies/units and births; a casualty reads both its own and the foreign combat callback actor's participant cursor. A pending paired move checks the founder army's empty orders, sole live member, exact FIFO, revision/sequence and work hash. Suspended batch offers check unit locations, generation and the work head; waiting human Sort checks the ProcessMatches witness. Entrench provenance binds order and child serials/consumption to the actual FIFO; an executed flag alone proves none of that. Full validation and unknown/escaped paths remain in place. Only independently frozen values are reused, after equality at the same index; the ordinary codec/missing-slot comparison still checks changed inputs. Changed membership, unknown orders, orbital state or multiple changed armies use the generic freeze.

Evidence: `D=$(git rev-parse --path-format=absolute --git-common-dir)/verification/huge-seven/army-delta-slots`. The capture is off-tree (`capture/4079-{before,next}.json`). Export `PATH=/home/justi/Projects/open-ctp-server/.git/verification/go-quota/bin:$PATH` before running any Go command or script. `red.log`, `red-unknown.log`, `mutant2.log` show the failed ownership, unknown-writer and borrowed-child controls respectively.

PG16 `count-control` vs `final`, from each actor frontier through batch completion:

| Work per actor | account-13 | account-14 |
|---|---:|---:|
| All `validateSchedulerSlotWork` calls (unchanged) | 2,853 | 2,820 |
| Cold / closed sweeps (unchanged) | 74 / 44 | 73 / 44 |
| Certificate hits / actual selected slot calls (unchanged) | 62 / 23 | 62 / 23 |
| Certificate refreshes (unchanged) | 19 | 19 |
| Army rows passed to the owned codec | 63 → 15 | 63 → 15 |
| Tile cells supplied to slot comparison + refresh equality checks | 1,058,400 → 940,800 | 1,058,400 → 940,800 |

Each changed Army still gets a full sweep, not a series of later occupied-slot replays. The initial acquisition copies nine rows; the six known transitions copy one each instead of nine. Those six transitions avoid twelve 9,800-cell comparisons per actor: one on detecting the miss and one on checking the frozen image. All twelve captured pairs had unchanged tile grids. The per-field refresh equality walk still occurs; this is not an elapsed-time claim. `comparison.log` checks the actual selected calls in native index order, all eight submitted body hashes, 31/30 SQL calls, canonical hashes at rev101 (`41d0d85a3cf9269386b05953ada2398315b6e6baa63f139a891304b7541bf0e7`) and rev105 (`7d1d21dfe1f34d68b33a83940701f3555a23a3d560bd5520158d6842bf737179`), and all 105 receipts / 106 events / 106 outbox rows / 15 exploration rows against the control. The control rows also match the supplied `remaining-slot-refresh` artifact.

Focused race: `CTP_SLOT_ARMY_CAPTURES="$D/capture" CTP_ESTABLISHED_MOVE_CAPTURE="$D/../established-ai/state97.json" go test -race -p 3 -timeout=20m -count=1 ./internal/gameplay/engine -run '^Test(CapturedArmyCertificate|ChangedCertificateArmy|CombatCursorSlots|FIFOTrialSlots|SlotCertificat|SlotRefresh|SlotClock|RetiredPairedHistoryLiveJoins)' -v` (`race.log`). Replay the acceptance comparison with `python3 "$D/compare.py" "$D"/count-control/pg97.*/ "$D"/final/pg97.*/`.

Late suffix refusal (`refusal.log`): the injected revision-99 rejection left only the first policy, rev98 `bcca6082065ba8320fb4439d148c9c6459bba797180231d6c65ea4c7fa015949`. The 98 receipts, 99 events, 99 outbox and 13 exploration rows matched `actor-tile-scope-fix/after/pg97-reject` byte-for-byte. No full-round gate was run.
