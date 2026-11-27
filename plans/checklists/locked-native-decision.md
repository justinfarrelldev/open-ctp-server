# Decide and apply in the native actor transaction

- [x] Red on PG16 revision 97. Four submissions via the prior batch path reached the correct revision 101, but sealed two input and two output worlds, then entered the locked dispatcher 29 times (57 without prefix reuse). The owned-path assertion failed. A separate service test first failed to compile without the private-policy gate.
- [x] The synchronous built-in loop now submits the ordinary proposed ID/body/work from the actor-projected source chooser. It does not reconstruct a controller-wide final input or ask the outer driver to pick the same order again. No authoritative world, engine admission or resume handle is handed to AI.
- [x] Only the command service can mint the ownership capability. Its single-use read slot pairs the decision with this transaction's exact frontier object. No ownership via game ID/revision equality. Ineligible input, proposal recipient windows, injected factories/evidence and borrowed contexts stay on the ordinary driver. Quiescence with no engine proposal also falls back rather than inventing a pass.
- [x] The engine retains an owned trial, not a read admission, at three audited positive boundaries: a slider decision within the same BeginTurn event (no BeginSales/drain crossing), the existing private FIFO path to positive matching, and PlayerEnd on the same EndTurn event. Retain original CAS, evidence verification, authority, fog update, complete command and pin checks. Changed pre-command fog falls back. The first implementation still called the projected slider chooser after CAS; the PG97 slider test was red (1 instead of 0). Now only the detached read tuple and ordinary command are retained; at the one matched execution request, the engine binds the body to a **new execution origin**. Ordinary callback/work, end/slider, matching/task and physical mutation checks still run. No read admission is promoted.
- [x] Review against `ctp2_source_code/ctp2_code/ai/ctpai.cpp:796,867` (FIFO tail insertion of ProcessMatches). No physical handler, callback order, retail rule, storage layout or rollback boundary changed.
- [x] Green: ran `tools/verification/locked-native-decision.sh` with `CTP_AI97_FIXTURE` set to the established-ai directory and `CTPCLIENT` set. Compare independent restores, ordered SQL rows and the matched move's late callback-work rejection. No whole-round latency claim.

PG16 fresh restore, first AI at revision 97 (9,800 cells):

| Before | Planning entries | Locked entries cold / previous / owned | Locked built-in chooser calls cold / owned |
|---|---:|---:|---:|
| 97 | 20 | 20 / 18 / 1 | 7 / 0 |
| 98 | 1 | 1 / 1 / 1 | 1 / 0 |
| 99 | 26 | 35 / 9 / 9 | 1 / 0 |
| 100 | 1 | 1 / 1 / 1 | 1 / 0 |

Remaining locked entries are actual body checks (one each on slider reset, slider search and pass) and nine post-move dispatcher entries, not repeated country preparation. The 11 planning chooser invocations are unchanged. Prefix-specific whole-world input/output seals: **4 → 0**; also gone are the corresponding two whole-input replay comparisons. This does **not** count unrelated scheduler/history checks, state validation or fork copies as removed. Command admission still compares the submitted order and the actor's request tuple. Fog memory is the only branch the service replaces before apply and is compared separately when resuming.

Four orders (social policy, social policy, move, pass), rev101 `41d0d85a3cf9269386b05953ada2398315b6e6baa63f139a891304b7541bf0e7`. Identical ordered SQL (101 receipts / 102 events / 102 outbox / 14 exploration). Fixed-source instrumented drive 18.46 s cold / 12.57 s owned, single samples; not a playable handoff measurement. Evidence directory: `$GIT_COMMON_DIR/verification/huge-seven/checked-native-decision/`.

Late rejection at revision 99: deliberately mutate the current callback inside the ordinary callback/work check and return an error. Both paths rolled back the actor transaction, then the ordinary driver readmitted only the first social policy to durable rev98 `bcca6082065ba8320fb4439d148c9c6459bba797180231d6c65ea4c7fa015949`. Ordered 98 receipts, 99 events, 99 outbox rows and 13 exploration rows matched cold. Re-entry by the recovery driver is intentionally cold.
