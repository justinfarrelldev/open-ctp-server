# Private event transition validation

- [x] Count full scheduler scans by caller before edits (established revision 97 PG batch; stack overlay in `.git/verification/huge-seven/private-transition-sweeps`). Frame ingress 95, frame candidate 50, finish 60, entry candidate 14. Ingress after a body or caller poll is not a reusable result.
- [x] Check generation-only candidates on real BeginTurn frames against full validation.
- [ ] Remove redundant unchanged scheduler reads on owned transitions; retain full validation after unclassified writes, callback polls and cursor exceptions.
- [ ] Run focused differential/cost tests, repeat the PG counter capture and review.

The real readiness candidate dropped from 14,004 allocations (13,995 full) to 144 (14,018 full). The exact generation-only contract preserves the full input validation and both sides of the scheduler diagnostic order. PlayerBegin, proposal work and equality-sensitive matching still fall back. No change to callback execution or publication.
