# Owned matching history reads

- [x] Profile the third round and current restored PG97 actor. The third round (`plain-matching-rounds/profiles/round-3.pprof`) sampled 4.51 CPU-s in matching history; 1.26 reopening schedules and 1.13 replaying completions. Another 2.11 CPU-s in Explore row validation is distinct. PG97 has 262 complete scheduler scans. Slot 7 alone has a closed paired founding/move followed by five completions; unlike the six ordinary founding chains it never reuses its validated prefix.
- [x] Test the exact closed chain, including post-restore mutations, frontier regressions and actor/unit liveness.
- [x] Preserve cold restore and every pending/body decision. Measure before/after on the same PG actor and check subsequent canonical state.
- [x] Private matching cycle writer/codec bind successive registries to separate idle-slot containers. Unknown copiers still require admission, not element-by-element equality across foreign players. The selected slot, transport header and current FIFO-dependent work remain independent.
- [x] Remove the second pure Explore replay in squad processing after same-world slot admission. Mixed Hut/Explore rows and borrowed polls still use the ordinary reader.
- [x] Red control for the selected/FIFO scanner: the capture matched no row run, because only the full scanner supplied the catalog operand table. Use the same bounded, scan-local table in the partial reader. Every consumed row still checks its exact variant, evaluation callback, strategy and coordinates/priority; no new global observation or actor cache.

## Scope and validation boundaries

`Scheduler::Process_Squad_Changes` (`scheduler.cpp:364`) still removes dead agents from the current squads; `Scheduler::Match_Resources` (`:701`) still tests committed vs total agents before committing. No CTP2 task, roster writer, movement check, exploration producer, or policy factory changed. The new archive shape starts only with both founding orders and the complete four-step paired move. The entire prefix, including command IDs, mutable checkpoint bytes, and deaths must match. Recheck current revision/sequence, both physical serial/generation bounds, cursor, policy, and absence of the founder. A pending pair or changed suffix takes its original path. No archive receipt authorizes a live body.

Each matching run still admits its first writer and codec images; they need not normalize identically. Only registries actually produced by that run can identify a later installation of the same foreign slot container. Selected goal data, live work, header, and FIFO-sensitive slots remain separate checks. No such writer identity survives a run or restore.

## Isolated PG16 counts, not a whole-round speedup claim

Restored `huge-seven/established-ai/world.dump` at revision 97 on each side. Base `e53cd593`; count only between `SCAN_START` and `SCAN_END` in the locked four-command `Drive`. Probe, overlay generator, complete results and profiles are in the common Git directory under `verification/huge-seven/container-history-1795745743/` (`scalars.py`, `compare.sh`, `old-1795746499.log`, `last-1795746900.log`). No counters in production.

| Work actually executed | Base | Lane |
|---|---:|---:|
| Full scheduler sweeps / slot visits | 262 / 8,423 | 262 / 8,423 |
| Archived matching pass loop iterations (all owners) | 3,758 | 1,952 |
| Of those, owners with a paired-founder history | 1,924 | 118 |
| Explore decisions entering the full decision validator | 20,878 | 2,919 |
| Of those, redundant squad-change replays | 2,738 | 0 |
| Cross-registry foreign row equality walks in matching admission | 6 | 0 |
| Equivalent writer-container transfers | 0 | 6 |

48% fewer archived pass iterations; 86% fewer full Explore decision calls (unchanged per-row guards on non-owned/cold reads). The other profile owners/costs remain. Both drives submitted `set-social-policy` twice, `move-unit`, `pass` and reached revision 101, canonical `41d0d85a3cf9269386b05953ada2398315b6e6baa63f139a891304b7541bf0e7`. Instrumented command elapsed 21.25 s vs 13.53 s amid concurrent builds; do not project the wall-time difference onto a round. The restored actor comparison is not the latency release gate.

- [x] Red/green controls: paired-prefix reuse was 0 rather than 6, writer-image access absent, shared squad decision path absent, partial-slot Explore window unpopulated. 26 focused installed engine tests passed, including cold-vs-warm foreign mutation diagnostics, separate matching trials, nonconverging codecs, mutable runtime/callback boundaries, mixed Hut priority, late Explore corruption and active/pending pairs.

- [x] Focused race pass on the final code (including selected-slot Explore, cold mutation failures and rollback). The empty FIFO path allocates no operand table when no slot is visited.
