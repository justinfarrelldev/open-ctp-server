# Native transit JSON admission safety

Fix SERVER-JSON-001 independently from performance work. A malformed Unit array
must not be inspected as an object or panic during canonical state admission.
Keep complete typed decoding/invariants and every actual transit optional-field
check; malformed values remain unavailable, not repaired into native units.

Use red-green-refactor, public admission negative shapes, native/legacy restart
and raw-guard regressions, source review, freeze/vet/build and unchanged-hook
atomic publication. Record Go-only findings separately from original CTP2 flaws.
Track implementation in `checklists/native-transit-json-admission.md`.
