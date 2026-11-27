- [x] Measure the PG97 command and matching-only sweeps against `08f0caaf`.
- [x] Reuse completed human Sort edges and completed singleton move/Sort transitions, not active order or factory admissions. Preserve the live cursor, clock, current goal writer, order and removal joins.
- [x] Compare disabled/enabled diagnostics, signed zero in canonical bytes versus numeric witnesses, queue/actor/projection mutations, and concurrent window replacement.

Restored PG97 on PostgreSQL 16, GOMAXPROCS=2: matching validation 1.93 → 1.59 sampled CPU-s. One command wall sample was 23.61 → 24.40 s; no end-to-end latency win established. Both emitted two social policies, move, pass and the same rev101 canonical SHA-256 `41d0d85a3cf9269386b05953ada2398315b6e6baa63f139a891304b7541bf0e7`. Matching-only PG97 allocations/sweep: baseline 5765, post-change windows disabled 5544, enabled 4858. Logs, probe and profiles: `.git/verification/huge-seven/closed-current-matching/`.
