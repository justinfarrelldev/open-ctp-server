# Exact native-rules normalization memo

Repeated execution clones need not repeatedly decode and compile the same already
admitted immutable rule declaration. The normalizer now checks a bounded owned memo
using BOTH exact raw bytes and hash. A miss executes the **former first-admission
selector and closed compilation unchanged**. Only the already-selected native
participant lifecycle profile normalizes its embedded bytes; legacy profiles keep
the original representation. New resource-route selector work is not included.

The FIFO retains at most four entries and8MiB raw+normalized+hash payload (fixed
small metadata additional). Keys and values are privately owned; callers receive
fresh normalized buffers. Duplicate inserts/hits do not reorder FIFO. Evicted roots
are cleared. Errors are never cached, oversized inputs retain ordinary admission,
and nil/empty/unselected legacy definitions remain exactly as received. Exact
hash-only/raw-only matches cannot bypass changed declarations or foreign pins.

This memo is rules-derived data only, never state validation, controller/work/body
CAS, source history, RNG, private viewer or actual execution authority. Final and
untrusted-boundary validation still run; Apply's borrowed verifier guard is not
removed. No native/default controller activation or new mechanic is introduced.

Five tests cover genuine committed lifecycle fixture allocation RED110→GREEN1,
owned caller buffers, concurrent readers, exact changed raw/hash failures, legacy
nil/empty bytes, failed admission, four-entry FIFO and aggregate byte eviction.
Isolated1090 engine tests/1811 named normal PASS,63 relevant engine tests/111 named
actual races,685 consumer/freeze normal/663 consumer races and9 actual TEMP-SQL
CAS/rollback/restart/receipt/foreign-canary/army-order races PASS/no SKIP. Vet/build
and source/ownership review pass. One new production helper explicitly grows
freeze538→539; no root/allowlist relaxation. No original CTP2 defect, complete AI
parity, terminal-game or whole9800 AI-turn performance acceptance is claimed.
