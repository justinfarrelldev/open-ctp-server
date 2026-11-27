# Freeze changed country and city rows for scheduler slot validation

- [x] Count actual country and city records sent to the field copier on the PG97→105 pair. 38 refreshes in each arm: country rows **180→36**, city rows **98→38**. This saves codec work, not validation of the live input.
- [x] Red on the actual Huge capture: changing one treasury and city ledger recopied both unrelated account histories. Green: each unchanged pointer belongs only to the prior validation image; the changed collection owns its header. Reconstructed values and missing-slot mask equal a cold freeze.
- [x] Keep nil/empty and length changes on the full-collection path. Compare complete row values in position, not account IDs. Sparse input still uses the ordinary field codec. An invalid later account leaves the old certificate and mask unchanged. A mutant that recognized changes in row zero only failed that assertion.
- [x] Eight command body hashes, rev101/105 state hashes, SQL 31/30 and four ordered row sets matched. Injected rev99 refusal left exactly rev98, 32 SQL calls and all four expected histories. Focused actual-capture race passed. Evidence: `.git/verification/huge-seven/validation-account-records/`.
- [x] Independent review `cd7f1415`: no findings, including the goal-proof invalidation seam.
