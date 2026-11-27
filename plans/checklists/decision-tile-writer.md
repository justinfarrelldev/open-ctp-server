# Local successor decision tile ownership

- [x] Trace the raw read → planning fork → dispatcher → gateway handoff and the packed tile journal. Its private codec baseline is detached even from the live callback map.
- [x] Red: exercise a one-shot handoff of that independently allocated slab, stale nested rows, sibling/cold isolation, codec refusal and scope/escape controls.
- [x] Green: use the immutable local successor as the journal's comparison image and give only write-owned records to a fresh decision. Preserve all raw frontier, policy, validation and command handling.
- [x] Refactor/review; run focused normal/race tests and accepted/refused PG97 pair, compare command/state hashes, ordered SQL rows and measured copies/bytes.

## Scope and ownership

At PG97, the first two orders for each actor set social policy, then a move and a pass follow. Only at the read **after the move** does the actor journal own a detached packed-map baseline. Swap that baseline for the immutable tiles of this writer's locally prepared successor. A comparison of actual records, including nested inventory shape, determines which runs need a fresh packed clone in the transferred writer. This is not a validation or execution receipt. A copied journal cannot move the same slab twice.

`ReadOwned` is unchanged for public snapshots and restored frontiers. Game/sequence checks, the planning fork's codec and validation, the gateway, factory escape handling, and quiescent/rollback paths still use their existing contracts. Both planning and ordinary fallback may freely mutate the resulting read, including tiles. Review covered FIFO ordering (`ctp2_released_game/.../civapp.cpp`, `ctp2_source_code/.../ai/ctpai.cpp::BeginTurn`); there is no change to scheduling, choice, dispatch, actor visibility or mechanics.

## Accepted seven-AI PG16 pair (baseline `6f6f5984`)

Fresh 9,800-row **decision map** copies: **8 → 6**. Copies across the entire probe, including setup and all other callers of the packed tile cloner: **47 → 45**. The two donors were already allocated for real callback comparisons; zero rows needed refreshing on these specific successors. All eight decisions still have full write access; other State fields retain their ordinary ownership costs.

| Decision input revisions | Fresh map copies, before → after | Sampled read bytes, before → after |
|---|---:|---:|
| 97, 101 (first) | 2 → 2 | 28,674,256 → 27,751,712 |
| 98, 102 | 2 → 2 | 23,819,768 → 22,868,808 |
| 99, 103 | 2 → 2 | 23,574,280 → 22,872,928 |
| 100, 104 (after move) | 2 → 0 | 23,504,528 → 15,918,488 |

Bytes are process `TotalAlloc` samples around actual reads, not attribution of noise in unaffected cohorts or an end-to-end speed claim. Both accepted runs produced all eight ordered submission hashes identically, 31/30 SQL calls, and canonical SHA-256 `41d0d85a3cf9269386b05953ada2398315b6e6baa63f139a891304b7541bf0e7` at 101 and `7d1d21dfe1f34d68b33a83940701f3555a23a3d560bd5520158d6842bf737179` at 105. Ordered SQL row fingerprints matched exactly for receipts/events/outbox/exploration history (105/106/106/15).

Regression evidence: the first red test lacked the transferable writer; a second red test proved that a different snapshot at the same revision left a stale handoff live. Focused tests (also with `-race`) cover record replacement, spare capacity, escape, codec errors, one-shot handoff, and writing through the transferred planning trial while the immutable snapshot remains unchanged. Captured gateway controls separately exercise changed hidden fog, stale work, late runtime mismatch, rejecting verifier, compatibility reads, and retained factory writes.

## Refusal and mutation controls

- Rev99 established suffix rejection (dirty callback ordinal): 3 → 3 fresh decision maps, 23 → 23 whole-probe packed copies, 32 SQL calls on both sides. The candidate was not eligible yet.
- Rev100 rejection **after transfer**: dirty the trial's nested `Tiles[0].NativeEnvironment.TileID` and callback ordinal before refusing work. Fresh decision maps 4 → 3; whole-probe packed copies 29 → 28; donor read allocation 11,295,568 → 8,203,960 bytes; 38 SQL calls on both sides. In both refusal pairs the transaction rolled back the speculative suffix and re-admitted exactly one social policy command, canonical rev98 `bcca6082065ba8320fb4439d148c9c6459bba797180231d6c65ea4c7fa015949`. Each pair matched all ordered SQL streams (98/99/99/13).
- A test-only mutant skipping record refresh and ignoring journal escape failed both the nested stale-record check and the escaped-branch control.

Evidence in this worktree: `.sisyphus/decision-map-pair/{red,stale-red,reviewed,race,unsafe-donation,comparison}.log`, per-run `probe.log` and ordered `*.rows`. The PG harness adapts `$GIT_COMMON_DIR/verification/huge-seven/locked-read-forks/pg.sh` with the same established dump and observer. `replay-before.sh` overlays the base files from `6f6f5984`, `after.sh` instruments the candidate; `before-late-driver.sh` and `after-late-driver.sh` add the later refusal. Run from repository root with the required quota PATH; `compare.py` checks the command/aggregate hashes, SQL counts and row files as well as full packed-map counts. No whole gate or latency claim.
