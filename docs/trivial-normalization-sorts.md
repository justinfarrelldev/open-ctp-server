# Trivial normalization sort preparation

Canonical normalization used `sort.Slice` for every collection, including singleton lists. Go boxes their slice headers and prepares reflective swappers even though no ordering comparison occurs. `sortNontrivialStateSlice` skips that preparation **only at lengths0/1**. Every longer list still uses the identical `sort.Slice` implementation and comparator. String/effect normalization, native-rule errors, source army/roster order, validation, ownership and mandatory post-verifier admission are unchanged. No world/actor/source/work/factory authority is cached.

Runtime allocation RED19→GREEN0 for a normalization-only singleton fixture. Frozen original function matches the prior HEAD normalizer byte-for-byte (renamed test helper). Mixed/tied/nil/empty/nested/source-army-order comparisons, sparse/dense9800 four-mode structural representation comparisons and16,862 differential fuzz executions pass. These structural fixtures test normalization, not valid-world/full-turn admission.

Normal singleton measurements:711–723ns/456B/19alloc →91–113ns/0B/0alloc. Race:4.20–4.76µs →1.84–2.01µs. Nontrivial9800 shape allocation savings also measured; noisy dense CPU ranges overlap, so no universal CPU/whole-request/turn/SQL speedup is claimed.

The unchanged2050-negotiation race acceptance still hits45 seconds; this optimization does **not** close that gate. Sparse+dense whole-request/four-mode terminal/full-game and all broader AI parity requirements remain open. This is a bounded nonbreaking component, not a substitute for those requirements. No original-source bug is alleged: this redundant preparation was Go replacement overhead.
