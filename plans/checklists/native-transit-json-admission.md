# Native transit JSON admission safety

- [x] Find actual parser panic in a full previous-decoder differential fuzz seed.
- [x] Public DecodeCanonicalStateJSON actual parent panic RED for `[1,2]` unit.
- [x] Only inspect object unit fields; keep unchanged typed decoding/invariants
  rejecting nonobjects. Native transit object/alias/null/duplicate/history guards
  unchanged; no accepted malformed unit or saved repair introduced.
- [x] Full1149top/2071named engine normal,37named relevant races,893consumer and
  complete207named service(actualTEMP SQL) races pass/noSKIP. Five-second fuzz
  18791 executions/52new interesting cases pass, ten malformed unit matrix cases.
  Source self-review, freeze554/vet/build and unchanged normal hook pass.
- [x] SERVER-JSON-001 documented Go-only, separate from CTP2 flaws. Current mixed
  native transit races1.19s/freeze670 pass. Atomic guarded publication reverse-
  audits mixed source and preserves unrelated staged/working/performance work.
