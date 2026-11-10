# Validation-local RNG policy reuse

- [x] RED: prepared RNG validation must not reparse the complete already-admitted rule declaration; keep the existing≤1-allocation budget and all generator checks.
- [x] GREEN: reuse only the same invocation's owned, successfully compiled, exact version/hash/bytes pin; absent/stale/unloaded/error preparations take the original standalone path.
- [x] Compare exact original errors/results, no mutation/draws, exact-pin mismatches, malformed/legacy/selected-source/missing/invalid generators, and actual hostile verifier RNG mutation rejected at fresh second admission.
- [x] Exact565-production candidate closure:45engine/114named races,551AI normal,222visibility/788named races,49service/99named races including actualSQL, sourceRNG core/full real standard vet/build/freeze. Unchanged2,050-negotiation candidate races PASS44.29/43.51/43.94s at original45s/55s; retained prior failures and narrow scope, not full9800/default/full-game acceptance.
- [x] Thorough review and atomic normal-hook publication `debb58cdaba90893dacb66bcd67b571f5840e49a`;3,184 unrelated staged entries and3,815 working hashes preserved, with all other staged engine changes reverse-verified exact. Production scopes565/573/733 unchanged.

Static rule reuse is not actor/world/source/original-work-CAS/factory authority. Do not cache a validation decision, omit checks, increase deadlines, truncate history or remove Apply's mandatory post-verifier validation.
