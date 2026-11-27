# Locked FIFO slot admission

- [x] Audit the root-admission change and inspect PG97 stacks after Map: 95 closed-dispatch sweeps (31 references, 27 completions, 25 frame/ordinal, 12 entry).
- [x] Exercise foreign physical, hidden history, stale origin and partial slot refusal against full validation.
- [x] Reuse slot-work checks only inside admitted, detached FIFO handlers. Keep external checks, callbacks and publication order.
- [ ] Count remaining slot calls and compare both actor submissions and four ordered SQL histories.

The admitted image belongs to a single locked actor writer. Detached reads recheck ownership at use; root/writer replacement or escape disables the scope. Unlisted FIFO events retain exact frontier comparison. Dirty work runs against the actual state, not its comparison projection. The cold scheduler still establishes ordering of shared envelope, births, per-slot work and goal joins. No game mechanics, public callbacks or persistence changes.

Controls: same-revision hidden history, private retained rows, foreign army membership, changed participant/foreign combat dependencies, dispatch rebind and unknown FIFO event. Red/green logs and PG artifacts live under the common git directory, `verification/huge-seven/held-fifo-writer/`.
