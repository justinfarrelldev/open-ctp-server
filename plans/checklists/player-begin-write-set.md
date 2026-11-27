# Player.Begin scheduler write set

- [x] Measure on top of the integrated command prefix, not against the older 465-sweep result.
- [x] Red: the rev97 detached Begin writer allocated 102,827 times versus 102,833 for cold execution. A control on the scoped read itself also caught falling back for a *completed* founding receipt (6,896 versus 6,903 allocations).
- [x] Admit the detached flag writer fully. On uninterrupted Begin resets, recheck the selected slot, any FIFO-sensitive matching slots, the selected participant cursor and its actual identity/invocation/round, and the non-scheduler turn checks. Transfer only the already writer-normalized private scheduler during tail insertion. Check the same live dependencies after Strengths and after the post-factory country cursor write; still fully admit the live factory output before touching the cursor. No receipt is stored on the session or state.
- [x] Compare entire PlayerStrengths frontier on two independently decoded rev97 worlds (public cold path selected by a borrowed context). Check invalidated LastBegin, army reset, country pending body, selected/foreign sensitive slot errors before FIFO, public setter cancellation and stale inactive data. Keep the public readers, full ingress, unchecked runtimes and restore paths.
- [x] Review actual source `PlayerTurn.cpp:46–223` (flags, global tail, Gold::ClearStats, Strengths::Calculate). Callback order, counters, RNG, event construction, and rules are unchanged.
- [x] PG16 real `BatchedAIDriver.Drive`, `0c2610ee` versus lane: restore same `established-ai/world.dump` and run account-13 rev97. Evidence in `$GIT_COMMON_DIR/verification/huge-seven/player-begin-scoped/{before,after}-slots.log`, with `run.sh`, `probe.go`, `work.go` overlays. Count actual entries to both scanner and slot validator between SCAN_START/SCAN_END, including partial reads. Both runs produced `set-social-policy`, `set-social-policy`, `move-unit`, `pass`, and rev101 `41d0d85a3cf9269386b05953ada2398315b6e6baa63f139a891304b7541bf0e7`.

| Checks | rev97 before → after | rev98/99/100/101 (unchanged) | Four commands total |
| --- | --- | --- | --- |
| Complete sweeps | 141 → 126 | 34 / 199 / 39 / 4 | 417 → 402 |
| Slot-work validations | 4,512 → 4,047 | 1,088 / 6,368 / 1,248 / 128 | 13,344 → 12,879 |

**465 inactive-slot validations eliminated.** Each of 31 unaffected slots went from 141 to 126 validations at rev97. The active slot (7) still ran all 141 times. Six sweeps were removed inside PlayerBegin, one after Strengths and eight after the country cursor write. This is not an end-to-end latency claim; both the initial detached writer and generation-sensitive frame entry remain independently admitted.
